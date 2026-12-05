package mbcore

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"ModbusExplorer/internal/modbusmap"
)

// entry builds a map entry for planner tests. co and di entries take an
// empty Type.
func entry(name string, k modbusmap.Kind, addr uint16, t modbusmap.Type) modbusmap.Entry {
	return modbusmap.Entry{Name: name, Kind: k, Address: addr, Type: t}
}

// hr is a shorthand for a holding-register entry.
func hr(name string, addr uint16, t modbusmap.Type) modbusmap.Entry {
	return entry(name, modbusmap.KindHR, addr, t)
}

// contiguousU16 returns n U16 holding registers from start, named r<addr>.
func contiguousU16(start uint16, n int) []modbusmap.Entry {
	out := make([]modbusmap.Entry, n)
	for i := range out {
		addr := start + uint16(i)
		out[i] = hr(fmt.Sprintf("r%d", addr), addr, modbusmap.TypeU16)
	}
	return out
}

// contiguousBits returns n entries of bit kind k from start, named b<addr>.
func contiguousBits(k modbusmap.Kind, start uint16, n int) []modbusmap.Entry {
	out := make([]modbusmap.Entry, n)
	for i := range out {
		addr := start + uint16(i)
		out[i] = entry(fmt.Sprintf("b%d", addr), k, addr, "")
	}
	return out
}

// shape is the part of a Read a test asserts on: kind, start, quantity and
// the names of the entries it serves.
type shape struct {
	Kind     Kind
	Start    uint16
	Quantity int
	Names    []string
}

// shapes reduces reads to their shapes. Names are left nil when a test
// only cares about the addressing.
func shapes(reads []Read, withNames bool) []shape {
	out := make([]shape, len(reads))
	for i, r := range reads {
		out[i] = shape{Kind: r.Kind, Start: r.Start, Quantity: r.Quantity}
		if withNames {
			for _, e := range r.Entries {
				out[i].Names = append(out[i].Names, e.Name)
			}
		}
	}
	return out
}

func TestPlan(t *testing.T) {
	tests := []struct {
		name      string
		entries   []modbusmap.Entry
		opts      PlanOpts
		withNames bool
		want      []shape
	}{
		{
			name:    "no entries plans no reads",
			entries: nil,
			want:    []shape{},
		},
		{
			name:      "contiguous entries share one read",
			entries:   []modbusmap.Entry{hr("a", 100, modbusmap.TypeU16), hr("b", 101, modbusmap.TypeU32), hr("c", 103, modbusmap.TypeI16)},
			withNames: true,
			want:      []shape{{KindHolding, 100, 4, []string{"a", "b", "c"}}},
		},
		{
			name:    "one-register gap with max_gap 0 is two reads",
			entries: []modbusmap.Entry{hr("a", 0, modbusmap.TypeU16), hr("b", 2, modbusmap.TypeU16)},
			want:    []shape{{KindHolding, 0, 1, nil}, {KindHolding, 2, 1, nil}},
		},
		{
			name:    "one-register gap with max_gap 1 is one read",
			entries: []modbusmap.Entry{hr("a", 0, modbusmap.TypeU16), hr("b", 2, modbusmap.TypeU16)},
			opts:    PlanOpts{MaxGap: 1},
			want:    []shape{{KindHolding, 0, 3, nil}},
		},
		{
			name:    "gap wider than max_gap is not bridged",
			entries: []modbusmap.Entry{hr("a", 0, modbusmap.TypeU16), hr("b", 3, modbusmap.TypeU16)},
			opts:    PlanOpts{MaxGap: 1},
			want:    []shape{{KindHolding, 0, 1, nil}, {KindHolding, 3, 1, nil}},
		},
		{
			name:    "130 contiguous U16 are reads of 125 and 5",
			entries: contiguousU16(0, 130),
			want:    []shape{{KindHolding, 0, 125, nil}, {KindHolding, 125, 5, nil}},
		},
		{
			name:    "U32 at 124-125 is not split across reads",
			entries: append(contiguousU16(0, 124), hr("wide", 124, modbusmap.TypeU32)),
			want:    []shape{{KindHolding, 0, 124, nil}, {KindHolding, 124, 2, nil}},
		},
		{
			name:    "bridged gap counts towards the 125 cap",
			entries: []modbusmap.Entry{hr("a", 0, modbusmap.TypeU16), hr("b", 124, modbusmap.TypeU16), hr("c", 125, modbusmap.TypeU16)},
			opts:    PlanOpts{MaxGap: 124},
			want:    []shape{{KindHolding, 0, 125, nil}, {KindHolding, 125, 1, nil}},
		},
		{
			name: "hr and ir never merge",
			entries: []modbusmap.Entry{
				entry("i", modbusmap.KindIR, 1, modbusmap.TypeU16),
				hr("h", 0, modbusmap.TypeU16),
			},
			withNames: true,
			want: []shape{
				{KindHolding, 0, 1, []string{"h"}},
				{KindInput, 1, 1, []string{"i"}},
			},
		},
		{
			name:    "2000-bit coil cap",
			entries: contiguousBits(modbusmap.KindCO, 0, 2001),
			want:    []shape{{KindCoil, 0, 2000, nil}, {KindCoil, 2000, 1, nil}},
		},
		{
			name:    "discrete inputs share the 2000-bit cap",
			entries: contiguousBits(modbusmap.KindDI, 10, 2000),
			want:    []shape{{KindDiscrete, 10, 2000, nil}},
		},
		{
			name: "coil gap obeys max_gap",
			entries: []modbusmap.Entry{
				entry("c0", modbusmap.KindCO, 0, ""),
				entry("c3", modbusmap.KindCO, 3, ""),
			},
			opts: PlanOpts{MaxGap: 2},
			want: []shape{{KindCoil, 0, 4, nil}},
		},
		{
			name: "overlapping entries share a read",
			entries: []modbusmap.Entry{
				hr("word", 11, modbusmap.TypeU16),
				hr("dword", 10, modbusmap.TypeU32),
				hr("next", 12, modbusmap.TypeU16),
			},
			withNames: true,
			want:      []shape{{KindHolding, 10, 3, []string{"dword", "word", "next"}}},
		},
		{
			name: "entry inside a wider one does not shrink the read",
			entries: []modbusmap.Entry{
				hr("low", 20, modbusmap.TypeU16),
				hr("quad", 20, modbusmap.TypeU64),
			},
			withNames: true,
			want:      []shape{{KindHolding, 20, 4, []string{"quad", "low"}}},
		},
		{
			name: "split entries are read alone",
			entries: []modbusmap.Entry{
				hr("a", 0, modbusmap.TypeU16),
				hr("b", 1, modbusmap.TypeU32),
				hr("c", 3, modbusmap.TypeU16),
			},
			opts:      PlanOpts{Split: map[string]bool{"b": true}},
			withNames: true,
			want: []shape{
				{KindHolding, 0, 1, []string{"a"}},
				{KindHolding, 1, 2, []string{"b"}},
				{KindHolding, 3, 1, []string{"c"}},
			},
		},
		{
			name: "max_gap does not bridge over a split entry",
			entries: []modbusmap.Entry{
				hr("a", 0, modbusmap.TypeU16),
				hr("b", 1, modbusmap.TypeU16),
				hr("c", 2, modbusmap.TypeU16),
			},
			opts: PlanOpts{MaxGap: 5, Split: map[string]bool{"b": true}},
			want: []shape{{KindHolding, 0, 1, nil}, {KindHolding, 1, 1, nil}, {KindHolding, 2, 1, nil}},
		},
		{
			name: "max_gap does not bridge over an avoided entry",
			entries: []modbusmap.Entry{
				hr("a", 0, modbusmap.TypeU16),
				hr("c", 2, modbusmap.TypeU16),
			},
			opts: PlanOpts{MaxGap: 5, Avoid: []modbusmap.Entry{hr("w", 1, modbusmap.TypeU16)}},
			want: []shape{{KindHolding, 0, 1, nil}, {KindHolding, 2, 1, nil}},
		},
		{
			name: "split set only affects named entries",
			entries: []modbusmap.Entry{
				hr("a", 0, modbusmap.TypeU16),
				hr("b", 1, modbusmap.TypeU16),
				hr("c", 5, modbusmap.TypeU16),
			},
			opts: PlanOpts{Split: map[string]bool{"c": true, "not-due": true}},
			want: []shape{{KindHolding, 0, 2, nil}, {KindHolding, 5, 1, nil}},
		},
		{
			name:      "an entry named twice is read once",
			entries:   []modbusmap.Entry{hr("a", 0, modbusmap.TypeU16), hr("a", 0, modbusmap.TypeU16)},
			withNames: true,
			want:      []shape{{KindHolding, 0, 1, []string{"a"}}},
		},
		{
			name: "reads order by kind then address",
			entries: []modbusmap.Entry{
				entry("d", modbusmap.KindDI, 0, ""),
				entry("c", modbusmap.KindCO, 0, ""),
				entry("i", modbusmap.KindIR, 0, modbusmap.TypeU16),
				hr("h2", 50, modbusmap.TypeU16),
				hr("h1", 5, modbusmap.TypeU16),
			},
			withNames: true,
			want: []shape{
				{KindHolding, 5, 1, []string{"h1"}},
				{KindHolding, 50, 1, []string{"h2"}},
				{KindInput, 0, 1, []string{"i"}},
				{KindCoil, 0, 1, []string{"c"}},
				{KindDiscrete, 0, 1, []string{"d"}},
			},
		},
		{
			name:    "entry ending at the top of the address space",
			entries: []modbusmap.Entry{hr("top", 65534, modbusmap.TypeU32)},
			want:    []shape{{KindHolding, 65534, 2, nil}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := shapes(Plan(tt.entries, tt.opts), tt.withNames)
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestPlanString covers STRING entries, whose width comes from Length:
// one that fits merges, one wider than the cap is read alone rather than
// split.
func TestPlanString(t *testing.T) {
	text := hr("text", 10, modbusmap.TypeSTRING)
	text.Length = 8
	huge := hr("huge", 200, modbusmap.TypeSTRING)
	huge.Length = 130

	got := shapes(Plan([]modbusmap.Entry{
		text,
		hr("after", 18, modbusmap.TypeU16),
		hr("before", 199, modbusmap.TypeU16),
		huge,
	}, PlanOpts{}), true)

	assert.Equal(t, []shape{
		{KindHolding, 10, 9, []string{"text", "after"}},
		{KindHolding, 199, 1, []string{"before"}},
		{KindHolding, 200, 130, []string{"huge"}},
	}, got)
}

// TestPlanDeterministic shuffles a mixed map many times and requires the
// same plan every time, since the scheduler diffs plans to log changes.
func TestPlanDeterministic(t *testing.T) {
	entries := contiguousU16(0, 130)
	entries = append(entries,
		hr("dword", 300, modbusmap.TypeU32),
		hr("inner", 301, modbusmap.TypeU16),
		hr("gapped", 303, modbusmap.TypeU16),
		entry("i0", modbusmap.KindIR, 0, modbusmap.TypeF32),
		entry("i1", modbusmap.KindIR, 2, modbusmap.TypeU16),
	)
	entries = append(entries, contiguousBits(modbusmap.KindCO, 0, 40)...)
	opts := PlanOpts{MaxGap: 1, Split: map[string]bool{"r64": true, "i1": true}}

	want := Plan(entries, opts)
	require.NotEmpty(t, want)

	rng := rand.New(rand.NewPCG(1, 2))
	for range 50 {
		shuffled := append([]modbusmap.Entry(nil), entries...)
		rng.Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })
		require.Equal(t, want, Plan(shuffled, opts))
	}
}

// TestPlanDoesNotMutateInput guards the caller's slice: the scheduler
// hands Plan its due set and keeps using it.
func TestPlanDoesNotMutateInput(t *testing.T) {
	entries := []modbusmap.Entry{hr("b", 5, modbusmap.TypeU16), hr("a", 0, modbusmap.TypeU16), hr("a", 0, modbusmap.TypeU16)}
	before := append([]modbusmap.Entry(nil), entries...)

	Plan(entries, PlanOpts{})

	assert.Equal(t, before, entries)
}
