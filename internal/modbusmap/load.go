package modbusmap

import (
	"fmt"
	"math"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

// Load reads path as a schema-1 register map and validates it. Diagnostics
// carry the file, the offending line, a level and a message; err is set
// (naming the diagnostic count) whenever any diagnostic is LevelError.
// Load still returns as much of the Document as it could build, so a
// caller such as `modbustui map check` can report every problem in one
// pass rather than stopping at the first one.
//
// Load walks the yaml.v3 node tree rather than unmarshalling straight into
// Document, because only the node tree carries the line each value came
// from.
// maxReadRegisters is the largest register count a single Modbus read can
// fetch, per the protocol's read-response byte-count field (2 bytes per
// register, one byte length prefix). A STRING entry longer than this cannot
// be read in one request, so Load rejects it.
const maxReadRegisters = 125

func Load(path string) (Document, []Diagnostic, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Document{}, nil, err
	}
	l := &loader{path: path}
	doc := l.parse(data)
	if l.errors == 0 {
		return doc, l.diags, nil
	}
	return doc, l.diags, fmt.Errorf("%s: %d error(s), %d warning(s)", path, l.errors, len(l.diags)-l.errors)
}

// loader accumulates diagnostics while walking one map file's node tree.
type loader struct {
	path   string
	diags  []Diagnostic
	errors int
}

func (l *loader) fatal(line int, format string, args ...any) {
	l.diags = append(l.diags, Diagnostic{File: l.path, Line: line, Level: LevelError, Message: fmt.Sprintf(format, args...)})
	l.errors++
}

func (l *loader) warn(line int, format string, args ...any) {
	l.diags = append(l.diags, Diagnostic{File: l.path, Line: line, Level: LevelWarning, Message: fmt.Sprintf(format, args...)})
}

// definitions holds the map's top-level enums and bitfields, plus the
// bitfield label sources (with their line numbers) needed to check a bit
// index against a referencing entry's type width.
type definitions struct {
	enums       map[string]*EnumDef
	bitfields   map[string]*BitfieldDef
	bitfieldRaw map[string][]labelEntry
}

func (l *loader) parse(data []byte) Document {
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		l.fatal(1, "invalid YAML: %s", err)
		return Document{}
	}
	if len(root.Content) == 0 {
		l.fatal(1, "empty map file")
		return Document{}
	}
	top := root.Content[0]
	if top.Kind != yaml.MappingNode {
		l.fatal(top.Line, "map file must be a YAML mapping")
		return Document{}
	}

	l.checkSchema(top)
	device := decodeString(mapField(top, "device"))
	resolved := l.parseDefaults(top)
	metadata, unmapped := l.parseMetadata(top)
	enums := l.parseEnums(top)
	bitfields, bitfieldRaw := l.parseBitfields(top)
	defs := &definitions{enums: enums, bitfields: bitfields, bitfieldRaw: bitfieldRaw}

	var entries []Entry
	if regs := mapField(top, "registers"); regs != nil {
		for _, item := range regs.Content {
			entries = append(entries, l.parseEntry(item, defs, resolved))
		}
	}

	l.checkNames(entries)
	l.checkScaleRegisters(entries)
	byAddr := l.buildIndex(entries)

	return Document{
		Device:    device,
		Defaults:  resolved,
		Metadata:  metadata,
		Unmapped:  unmapped,
		Enums:     enums,
		Bitfields: bitfields,
		Registers: entries,
		byAddr:    byAddr,
	}
}

// checkSchema requires a top-level "schema: 1"; anything else is fatal at
// the schema value's line, or the map's own line when the key is missing.
func (l *loader) checkSchema(top *yaml.Node) {
	node := mapField(top, "schema")
	if node == nil {
		l.fatal(top.Line, "missing schema (want schema: 1)")
		return
	}
	var v int
	if err := node.Decode(&v); err != nil || v != 1 {
		l.fatal(node.Line, "invalid schema %q (want schema: 1)", node.Value)
	}
}

// parseDefaults resolves the map's defaults section, falling back to
// high_first/no byte swap/no polling/no gap-bridging for anything absent.
// Each invalid value is its own fatal diagnostic at that value's line.
func (l *loader) parseDefaults(top *yaml.Node) Defaults {
	d := Defaults{WordOrder: HighFirst, ByteSwap: false, DefaultPoll: PollNone, MaxGap: 0}
	node := mapField(top, "defaults")
	if node == nil {
		return d
	}
	if wo := mapField(node, "word_order"); wo != nil {
		if v := WordOrder(wo.Value); v == HighFirst || v == LowFirst {
			d.WordOrder = v
		} else {
			l.fatal(wo.Line, "invalid defaults value: word_order %q", wo.Value)
		}
	}
	if bs := mapField(node, "byte_swap"); bs != nil {
		var v bool
		if err := bs.Decode(&v); err != nil {
			l.fatal(bs.Line, "invalid defaults value: byte_swap %q", bs.Value)
		} else {
			d.ByteSwap = v
		}
	}
	if dp := mapField(node, "default_poll"); dp != nil {
		switch v := Poll(dp.Value); v {
		case PollNone, Poll1s, Poll2s, Poll5s, Poll10s, Poll30s:
			d.DefaultPoll = v
		default:
			l.fatal(dp.Line, "invalid defaults value: default_poll %q", dp.Value)
		}
	}
	if mg := mapField(node, "max_gap"); mg != nil {
		var v int
		if err := mg.Decode(&v); err != nil || v < 0 || v > 124 {
			l.fatal(mg.Line, "invalid defaults value: max_gap %q", mg.Value)
		} else {
			d.MaxGap = v
		}
	}
	return d
}

// parseEnums builds the map's top-level named enums, one duplicate-label
// check per enum.
func (l *loader) parseEnums(top *yaml.Node) map[string]*EnumDef {
	out := map[string]*EnumDef{}
	node := mapField(top, "enums")
	if node == nil {
		return out
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		nameNode, valNode := node.Content[i], node.Content[i+1]
		entries, err := parseLabelEntries(valNode)
		if err != nil {
			l.fatal(valNode.Line, "enum %q: %s", nameNode.Value, err)
			continue
		}
		l.checkDuplicateLabels(entries, "enum", nameNode.Value)
		labels := make(map[uint64]string, len(entries))
		for _, e := range entries {
			labels[uint64(e.key)] = e.label
		}
		out[nameNode.Value] = &EnumDef{Name: nameNode.Value, Labels: labels}
	}
	return out
}

// parseBitfields builds the map's top-level named bitfields. It also
// returns each bitfield's raw label entries (with their lines) so entries
// referencing them later can be checked against their own type's width.
func (l *loader) parseBitfields(top *yaml.Node) (map[string]*BitfieldDef, map[string][]labelEntry) {
	defs := map[string]*BitfieldDef{}
	raw := map[string][]labelEntry{}
	node := mapField(top, "bitfields")
	if node == nil {
		return defs, raw
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		nameNode, valNode := node.Content[i], node.Content[i+1]
		entries, err := parseLabelEntries(valNode)
		if err != nil {
			l.fatal(valNode.Line, "bitfield %q: %s", nameNode.Value, err)
			continue
		}
		l.checkDuplicateLabels(entries, "bitfield", nameNode.Value)
		labels := make(map[int]string, len(entries))
		for _, e := range entries {
			labels[int(e.key)] = e.label
		}
		defs[nameNode.Value] = &BitfieldDef{Name: nameNode.Value, Labels: labels}
		raw[nameNode.Value] = entries
	}
	return defs, raw
}

// parseEntry decodes one registers[] element and validates it. It always
// returns an Entry (using zero/defaulted values for any field that failed
// validation), so the caller keeps accumulating entries and diagnostics
// rather than aborting the load.
func (l *loader) parseEntry(node *yaml.Node, defs *definitions, resolved Defaults) Entry {
	line := node.Line
	var raw rawEntry
	if err := node.Decode(&raw); err != nil {
		l.fatal(line, "register entry: %s", err)
		return Entry{Line: line}
	}

	e := Entry{
		Name:        raw.Name,
		Line:        line,
		Unit:        raw.Unit,
		Description: raw.Description,
		DocAddress:  raw.DocAddress,
	}
	e.nameLine = fieldLine(node, "name", line)
	if raw.Name == "" {
		l.fatal(e.nameLine, "register entry needs a name")
	}

	kindLine := fieldLine(node, "kind", line)
	switch kind := Kind(raw.Kind); kind {
	case KindHR, KindIR, KindCO, KindDI:
		e.Kind = kind
	default:
		l.fatal(kindLine, "unknown kind %q", raw.Kind)
	}

	typeLine := fieldLine(node, "type", line)
	switch e.Kind {
	case KindCO, KindDI:
		if raw.Type != "" {
			l.fatal(typeLine, "type is not valid for kind %q", raw.Kind)
		}
	case KindHR, KindIR:
		switch t := Type(raw.Type); {
		case raw.Type == "":
			l.fatal(typeLine, "kind %q needs a type", raw.Kind)
		case !t.valid():
			l.fatal(typeLine, "unknown type %q", raw.Type)
		default:
			e.Type = t
		}
	}

	lengthLine := fieldLine(node, "length", line)
	switch {
	case e.Type == TypeSTRING && raw.Length <= 0:
		l.fatal(lengthLine, "STRING entry needs length")
	case e.Type == TypeSTRING && raw.Length > maxReadRegisters:
		l.fatal(lengthLine, "STRING entry length %d exceeds max read of %d registers", raw.Length, maxReadRegisters)
	case e.Type == TypeSTRING:
		e.Length = raw.Length
	case raw.Length != 0:
		l.fatal(lengthLine, "length is only valid for STRING entries")
	}

	addrLine := fieldLine(node, "address", line)
	if raw.Address < 0 || raw.Address > 0xFFFF {
		l.fatal(addrLine, "address %d out of range 0..65535", raw.Address)
	} else {
		e.Address = uint16(raw.Address)
	}
	if e.Kind != "" {
		if words := e.Words(); words > 0 && int(e.Address)+words-1 > 0xFFFF {
			l.fatal(addrLine, "entry %q overruns address range at %d", e.Name, int(e.Address)+words-1)
		}
	}

	e.WordOrder = resolved.WordOrder
	if raw.WordOrder != "" {
		if wo := WordOrder(raw.WordOrder); wo == HighFirst || wo == LowFirst {
			e.WordOrder = wo
		} else {
			l.fatal(fieldLine(node, "word_order", line), "invalid word_order value %q", raw.WordOrder)
		}
	}
	e.ByteSwap = resolved.ByteSwap
	if raw.ByteSwap != nil {
		e.ByteSwap = *raw.ByteSwap
	}

	e.Multiplier = 1
	if raw.Multiplier != nil {
		e.Multiplier = *raw.Multiplier
	}
	e.Offset = 0
	if raw.Offset != nil {
		e.Offset = *raw.Offset
	}
	e.ScaleRegister = raw.ScaleRegister
	e.scaleRegLine = fieldLine(node, "scale_register", line)
	if raw.ScaleRegister != "" && raw.Multiplier != nil {
		l.fatal(fieldLine(node, "multiplier", line), "multiplier and scale_register are mutually exclusive")
	}
	if raw.Multiplier != nil && *raw.Multiplier == 0 {
		l.fatal(fieldLine(node, "multiplier", line), "multiplier cannot be 0")
	}

	e.Access = AccessR
	if raw.Access != "" {
		if acc := Access(raw.Access); acc == AccessR || acc == AccessRW || acc == AccessW {
			e.Access = acc
		} else {
			l.fatal(fieldLine(node, "access", line), "unknown access %q", raw.Access)
		}
	}

	e.Range = l.parseRange(mapField(node, "range"))

	e.Enum = l.resolveEnum(mapField(node, "enum"), defs)
	e.Bitfield = l.resolveBitfield(mapField(node, "bitfield"), defs, e.Type)

	return e
}

// parseRange reads an entry's optional "range: [min, max]" in engineering
// units. A missing field gives nil. Anything other than a list of exactly two
// finite numbers, or a min that is not below the max, is fatal at the
// range value's line.
func (l *loader) parseRange(node *yaml.Node) *[2]float64 {
	if node == nil {
		return nil
	}
	if node.Kind != yaml.SequenceNode || len(node.Content) != 2 {
		l.fatal(node.Line, "range must be a list of two numbers [min, max]")
		return nil
	}
	var r [2]float64
	for i, item := range node.Content {
		if err := item.Decode(&r[i]); err != nil || math.IsNaN(r[i]) || math.IsInf(r[i], 0) {
			l.fatal(item.Line, "range must be a list of two numbers [min, max]")
			return nil
		}
	}
	if r[0] >= r[1] {
		l.fatal(node.Line, "range min %v must be less than max %v", r[0], r[1])
		return nil
	}
	return &r
}

// resolveEnum turns an entry's enum field into a shared top-level EnumDef
// (a scalar name) or a one-off EnumDef (an inline mapping). A name that
// matches no top-level enum is fatal.
func (l *loader) resolveEnum(node *yaml.Node, defs *definitions) *EnumDef {
	if node == nil {
		return nil
	}
	if node.Kind == yaml.ScalarNode {
		if node.Value == "" {
			return nil
		}
		d, ok := defs.enums[node.Value]
		if !ok {
			l.fatal(node.Line, "unknown enum %q", node.Value)
			return nil
		}
		return d
	}
	entries, err := parseLabelEntries(node)
	if err != nil {
		l.fatal(node.Line, "enum: %s", err)
		return nil
	}
	l.checkDuplicateLabels(entries, "enum", "<inline>")
	labels := make(map[uint64]string, len(entries))
	for _, e := range entries {
		labels[uint64(e.key)] = e.label
	}
	return &EnumDef{Labels: labels}
}

// resolveBitfield turns an entry's bitfield field into a shared top-level
// BitfieldDef (a scalar name) or a one-off BitfieldDef (an inline mapping),
// checking every bit index against t's width either way.
func (l *loader) resolveBitfield(node *yaml.Node, defs *definitions, t Type) *BitfieldDef {
	if node == nil {
		return nil
	}
	if node.Kind == yaml.ScalarNode {
		if node.Value == "" {
			return nil
		}
		d, ok := defs.bitfields[node.Value]
		if !ok {
			l.fatal(node.Line, "unknown bitfield %q", node.Value)
			return nil
		}
		l.checkBitWidth(defs.bitfieldRaw[node.Value], t)
		return d
	}
	entries, err := parseLabelEntries(node)
	if err != nil {
		l.fatal(node.Line, "bitfield: %s", err)
		return nil
	}
	l.checkDuplicateLabels(entries, "bitfield", "<inline>")
	l.checkBitWidth(entries, t)
	labels := make(map[int]string, len(entries))
	for _, e := range entries {
		labels[int(e.key)] = e.label
	}
	return &BitfieldDef{Labels: labels}
}

// checkBitWidth flags any label whose bit index does not fit in t. A blank
// Type (a co/di entry) has no declared width, so the check does not apply.
func (l *loader) checkBitWidth(entries []labelEntry, t Type) {
	width := t.Width()
	if width == 0 {
		return
	}
	for _, e := range entries {
		if e.key < 0 || e.key >= int64(width) {
			l.fatal(e.line, "bit index %d beyond width of type %s", e.key, t)
		}
	}
}

// checkDuplicateLabels flags every label text that appears more than once
// within one enum or bitfield definition, at the later occurrence's line.
func (l *loader) checkDuplicateLabels(entries []labelEntry, kind, name string) {
	seen := make(map[string]bool, len(entries))
	for _, e := range entries {
		if seen[e.label] {
			l.fatal(e.line, "duplicate label %q in %s %q", e.label, kind, name)
			continue
		}
		seen[e.label] = true
	}
}

// checkNames flags a duplicate register name as fatal, and a pair of names
// that differ only by case as a warning. Both scan entries in file order,
// so the diagnostic lands on the later, presumably-unintended entry.
func (l *loader) checkNames(entries []Entry) {
	firstLine := map[string]int{}
	firstCase := map[string]string{}
	for i := range entries {
		e := &entries[i]
		if e.Name == "" {
			continue
		}
		if line, ok := firstLine[e.Name]; ok {
			l.fatal(e.nameLine, "duplicate register name %q (first at line %d)", e.Name, line)
			continue
		}
		firstLine[e.Name] = e.nameLine

		lower := strings.ToLower(e.Name)
		if orig, ok := firstCase[lower]; ok {
			l.warn(e.nameLine, "register name %q differs from %q only by case", e.Name, orig)
		} else {
			firstCase[lower] = e.Name
		}
	}
}

// checkScaleRegisters flags a scale_register naming no entry as fatal, and
// one naming an entry that is not a single-register integer type as a
// warning. Forward references are allowed, so this runs after every entry
// has been parsed.
func (l *loader) checkScaleRegisters(entries []Entry) {
	byName := make(map[string]*Entry, len(entries))
	for i := range entries {
		if entries[i].Name != "" {
			byName[entries[i].Name] = &entries[i]
		}
	}
	for i := range entries {
		e := &entries[i]
		if e.ScaleRegister == "" {
			continue
		}
		ref, ok := byName[e.ScaleRegister]
		if !ok {
			l.fatal(e.scaleRegLine, "scale_register %q not found", e.ScaleRegister)
			continue
		}
		if ref.Type != TypeU16 && ref.Type != TypeI16 {
			l.warn(e.scaleRegLine, "scale_register %q is not a single-register integer type", e.ScaleRegister)
		}
	}
}

// buildIndex builds the (kind, address) index every consumer uses to find
// which entry, if any, covers a register, warning once per pair of
// entries whose ranges overlap.
func (l *loader) buildIndex(entries []Entry) map[addrKey][]*Entry {
	byAddr := map[addrKey][]*Entry{}
	warned := map[[2]string]bool{}
	for i := range entries {
		e := &entries[i]
		if e.Kind == "" {
			continue
		}
		words := e.Words()
		if words <= 0 {
			words = 1
		}
		end := int(e.Address) + words - 1
		if end > 0xFFFF {
			end = 0xFFFF
		}
		for a := int(e.Address); a <= end; a++ {
			key := addrKey{e.Kind, uint16(a)}
			for _, existing := range byAddr[key] {
				pk := pairKey(existing.Name, e.Name)
				if !warned[pk] {
					warned[pk] = true
					l.warn(e.Line, "entries %q and %q overlap at address %d", existing.Name, e.Name, a)
				}
			}
			byAddr[key] = append(byAddr[key], e)
		}
	}
	return byAddr
}

func pairKey(a, b string) [2]string {
	if a > b {
		a, b = b, a
	}
	return [2]string{a, b}
}

// rawEntry is the plain-value shape of one registers[] element. enum and
// bitfield are read separately via mapField, since either can be a scalar
// name or an inline mapping.
type rawEntry struct {
	Name          string   `yaml:"name"`
	Address       int      `yaml:"address"`
	Kind          string   `yaml:"kind"`
	Type          string   `yaml:"type"`
	Length        int      `yaml:"length"`
	WordOrder     string   `yaml:"word_order"`
	ByteSwap      *bool    `yaml:"byte_swap"`
	Multiplier    *float64 `yaml:"multiplier"`
	Offset        *float64 `yaml:"offset"`
	ScaleRegister string   `yaml:"scale_register"`
	Unit          string   `yaml:"unit"`
	Access        string   `yaml:"access"`
	Description   string   `yaml:"description"`
	DocAddress    string   `yaml:"doc_address"`
}

// labelEntry is one value/label pair from an enum or bitfield mapping,
// with the line its key sat on.
type labelEntry struct {
	key   int64
	label string
	line  int
}

// parseLabelEntries reads a "{value: label, ...}" mapping node into its
// pairs, preserving file order and each pair's line.
func parseLabelEntries(node *yaml.Node) ([]labelEntry, error) {
	if node.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("expected a mapping of value to label")
	}
	entries := make([]labelEntry, 0, len(node.Content)/2)
	for i := 0; i+1 < len(node.Content); i += 2 {
		keyNode, valNode := node.Content[i], node.Content[i+1]
		var key int64
		if err := keyNode.Decode(&key); err != nil {
			return nil, fmt.Errorf("label key %q is not an integer", keyNode.Value)
		}
		var label string
		if err := valNode.Decode(&label); err != nil {
			return nil, fmt.Errorf("label for %d is not a string", key)
		}
		entries = append(entries, labelEntry{key: key, label: label, line: keyNode.Line})
	}
	return entries, nil
}

// mapField returns the value node for key in mapping node n, or nil when n
// is not a mapping or has no such key.
func mapField(n *yaml.Node, key string) *yaml.Node {
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i+1]
		}
	}
	return nil
}

// fieldLine returns the line of key's value in mapping node n, or fallback
// when the key is absent.
func fieldLine(n *yaml.Node, key string, fallback int) int {
	if v := mapField(n, key); v != nil {
		return v.Line
	}
	return fallback
}

// decodeString reads node as a string, or "" when node is nil or not a
// scalar.
func decodeString(node *yaml.Node) string {
	if node == nil {
		return ""
	}
	var s string
	_ = node.Decode(&s)
	return s
}

// parseMetadata reads the map's metadata section into a map[string]string.
// metadata is informational only (ADR 0003), so a value that is not a plain
// scalar is never fatal: it is dropped, with a warning at the value's line
// naming the key, rather than silently discarding the whole section the way
// a single failed yaml.Node.Decode into map[string]string would. The one
// structured key, "unmapped", is a list of importer-skipped rows and is
// returned separately (see parseUnmapped).
func (l *loader) parseMetadata(top *yaml.Node) (map[string]string, []UnmappedRow) {
	node := mapField(top, "metadata")
	if node == nil || node.Kind != yaml.MappingNode {
		return nil, nil
	}
	m := make(map[string]string, len(node.Content)/2)
	var unmapped []UnmappedRow
	for i := 0; i+1 < len(node.Content); i += 2 {
		keyNode, valNode := node.Content[i], node.Content[i+1]
		if keyNode.Value == "unmapped" {
			unmapped = l.parseUnmapped(valNode)
			continue
		}
		if valNode.Kind != yaml.ScalarNode {
			l.warn(valNode.Line, "metadata %q is a %s; only string values are kept", keyNode.Value, yamlKindName(valNode))
			continue
		}
		var s string
		if err := valNode.Decode(&s); err != nil {
			l.warn(valNode.Line, "metadata %q could not be read as a string: %s", keyNode.Value, err)
			continue
		}
		m[keyNode.Value] = s
	}
	if len(m) == 0 {
		m = nil
	}
	return m, unmapped
}

// unmappedItem is the YAML shape of one metadata.unmapped element.
type unmappedItem struct {
	Row    int               `yaml:"row"`
	Cells  map[string]string `yaml:"cells"`
	Reason string            `yaml:"reason"`
}

// parseUnmapped reads metadata.unmapped. The list is informational, so a
// malformed list or item is a warning at its line and is skipped, never
// fatal.
func (l *loader) parseUnmapped(node *yaml.Node) []UnmappedRow {
	if node.Kind != yaml.SequenceNode {
		l.warn(node.Line, "metadata \"unmapped\" is a %s; want a list of rows", yamlKindName(node))
		return nil
	}
	rows := make([]UnmappedRow, 0, len(node.Content))
	for _, item := range node.Content {
		var raw unmappedItem
		if err := item.Decode(&raw); err != nil {
			l.warn(item.Line, "metadata unmapped item could not be read: %s", err)
			continue
		}
		rows = append(rows, UnmappedRow(raw))
	}
	return rows
}

// yamlKindName names node's kind the way a metadata diagnostic reports it.
func yamlKindName(node *yaml.Node) string {
	switch node.Kind {
	case yaml.SequenceNode:
		return "sequence"
	case yaml.MappingNode:
		return "mapping"
	case yaml.AliasNode:
		return "alias"
	default:
		return "value"
	}
}
