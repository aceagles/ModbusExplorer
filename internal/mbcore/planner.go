package mbcore

// The read planner: a pure function from map entries to Modbus reads.
// Nothing in this file imports tview or the Modbus client, following
// decode.go, so the scheduler and the tests drive it directly.
//
// Views never manage their own reads (ADR 0002). The planner coalesces the
// due entries into the fewest safe reads, where "safe" means it reads no
// register the map does not name unless the map's max_gap allows it. The
// alternatives were one read per entry (60 requests for a 60-register view)
// and free merging across unmapped addresses, which fails the whole request
// on devices that answer an unmapped address with exception 2.
//
// Addresses are 0-based protocol addresses (ADR 0003) and are used as-is.

import (
	"cmp"
	"slices"

	"ModbusExplorer/internal/modbusmap"
)

// Read is one planned request: Quantity registers or bits of Kind from
// Start, serving Entries in address order. Quantity exceeds Kind.MaxQty
// only for a single entry that is itself wider than the protocol cap; the
// planner never splits an entry, so that read is left for the device to
// reject.
type Read struct {
	Kind     Kind
	Start    uint16
	Quantity int
	Entries  []modbusmap.Entry
}

// PlanOpts tunes a Plan. MaxGap is the widest run of unmapped addresses a
// read may bridge (the map's defaults.max_gap, 0..124). Split holds the
// names of entries that must be read alone; the scheduler adds a read's
// entries to it after the device rejects that read with exception 2. A nil
// Split means no entry is split. Avoid lists entries that are never read,
// such as access: w entries; no read bridges a gap across their addresses.
type PlanOpts struct {
	MaxGap int
	Split  map[string]bool
	Avoid  []modbusmap.Entry
}

// Plan turns entries into the fewest reads that obey the planner's rules:
// reads never mix kinds, never split one entry, merge entries that touch
// or overlap, bridge an unmapped gap only when it is at most opts.MaxGap
// addresses, and stop at 125 registers or 2000 bits. Entries named in
// opts.Split get a read each, and no merged read bridges a gap across
// their addresses or those of opts.Avoid. Entries repeated by name are
// read once.
//
// The result is ordered by kind (hr, ir, co, di), then start address, and
// does not depend on the order of entries. Plan returns nil for no entries.
func Plan(entries []modbusmap.Entry, opts PlanOpts) []Read {
	sorted := uniqueSorted(entries)

	var reads []Read
	split := make([]span, 0, len(opts.Avoid))
	for _, e := range opts.Avoid {
		split = append(split, spanOf(e))
	}
	var pending []modbusmap.Entry
	for _, e := range sorted {
		if opts.Split[e.Name] {
			split = append(split, spanOf(e))
			reads = append(reads, readOf(e))
		} else {
			pending = append(pending, e)
		}
	}

	var cur *Read
	for _, e := range pending {
		s := spanOf(e)
		if cur != nil && canExtend(*cur, s, opts.MaxGap, split) {
			cur.Quantity = max(cur.Quantity, s.end-int(cur.Start))
			cur.Entries = append(cur.Entries, e)
			continue
		}
		if cur != nil {
			reads = append(reads, *cur)
		}
		r := readOf(e)
		cur = &r
	}
	if cur != nil {
		reads = append(reads, *cur)
	}

	slices.SortStableFunc(reads, func(a, b Read) int {
		return cmp.Or(
			cmp.Compare(a.Kind, b.Kind),
			cmp.Compare(a.Start, b.Start),
			cmp.Compare(a.Quantity, b.Quantity),
		)
	})
	return reads
}

// span is the half-open address range [start, end) an entry occupies on
// one kind. end is an int because an entry can end at 65536.
type span struct {
	kind       Kind
	start, end int
}

// spanOf returns the addresses e occupies. A co or di entry is one bit.
func spanOf(e modbusmap.Entry) span {
	start := int(e.Address)
	return span{kind: planKind(e.Kind), start: start, end: start + e.Words()}
}

// readOf returns a read serving e alone.
func readOf(e modbusmap.Entry) Read {
	s := spanOf(e)
	return Read{Kind: s.kind, Start: e.Address, Quantity: s.end - s.start, Entries: []modbusmap.Entry{e}}
}

// canExtend reports whether r can grow to cover s. s must not start before
// r (entries arrive sorted). r and s must share a kind, the unmapped gap
// between them must be at most maxGap, the grown read must fit the kind's
// cap, and the gap must not cross a split or avoided entry's addresses: a
// split entry is there because a read over its registers failed, so
// bridging over it would repeat the failure, and an avoided entry is one
// the tool must not read at all.
func canExtend(r Read, s span, maxGap int, split []span) bool {
	end := int(r.Start) + r.Quantity
	gap := s.start - end
	switch {
	case s.kind != r.Kind:
		return false
	case gap > maxGap:
		return false
	case max(end, s.end)-int(r.Start) > r.Kind.MaxQty():
		return false
	case gap > 0 && crossesSplit(s.kind, end, s.start, split):
		return false
	}
	return true
}

// crossesSplit reports whether any split span of kind k intersects the
// half-open address range [lo, hi).
func crossesSplit(k Kind, lo, hi int, split []span) bool {
	for _, s := range split {
		if s.kind == k && s.start < hi && lo < s.end {
			return true
		}
	}
	return false
}

// uniqueSorted returns entries ordered by kind, address, widest first,
// then name, keeping the first of any entries that share a name. The total
// order is what makes Plan's output independent of input order; widest
// first lets a merged read's end grow monotonically.
func uniqueSorted(entries []modbusmap.Entry) []modbusmap.Entry {
	sorted := slices.Clone(entries)
	slices.SortStableFunc(sorted, func(a, b modbusmap.Entry) int {
		return cmp.Or(
			cmp.Compare(planKind(a.Kind), planKind(b.Kind)),
			cmp.Compare(a.Address, b.Address),
			cmp.Compare(b.Words(), a.Words()),
			cmp.Compare(a.Name, b.Name),
		)
	})
	seen := make(map[string]bool, len(sorted))
	return slices.DeleteFunc(sorted, func(e modbusmap.Entry) bool {
		if seen[e.Name] {
			return true
		}
		seen[e.Name] = true
		return false
	})
}

// planKind maps a map entry's kind onto the transport's Kind. The loader
// rejects any other kind, so the default branch is unreachable for a
// loaded map.
func planKind(k modbusmap.Kind) Kind {
	switch k {
	case modbusmap.KindIR:
		return KindInput
	case modbusmap.KindCO:
		return KindCoil
	case modbusmap.KindDI:
		return KindDiscrete
	default:
		return KindHolding
	}
}
