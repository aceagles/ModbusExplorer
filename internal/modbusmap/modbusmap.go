// Package modbusmap defines the schema-1 register map model for one Modbus
// device, a loader that turns YAML into a validated Document with
// file:line diagnostics, and name/path resolution for locating a map file.
//
// A map has one scaling formula (value = typed_raw * multiplier + offset, or
// typed_raw * 10^SF + offset when an entry names a scale_register) and
// stores 0-based protocol addresses; see modbustui/docs/adr 0001 and 0003.
// This package has no tview or Modbus client dependency, so it can be
// imported by cmd/modbustui and by the sites-repo CSV importer alike.
package modbusmap

import "fmt"

// Kind is the Modbus register kind a register entry belongs to.
type Kind string

// The four Modbus register kinds a map entry can name.
const (
	KindHR Kind = "hr" // holding register
	KindIR Kind = "ir" // input register
	KindCO Kind = "co" // coil
	KindDI Kind = "di" // discrete input
)

// Type is a register entry's data type. co and di entries carry no Type.
type Type string

// The data types a hr or ir entry can declare.
const (
	TypeBIN    Type = "BIN"
	TypeU16    Type = "U16"
	TypeI16    Type = "I16"
	TypeU32    Type = "U32"
	TypeI32    Type = "I32"
	TypeF32    Type = "F32"
	TypeU64    Type = "U64"
	TypeI64    Type = "I64"
	TypeF64    Type = "F64"
	TypeSTRING Type = "STRING" // needs Entry.Length registers
)

// Width reports the type's width in bits, used to bound a bitfield's bit
// index. STRING and the zero value have no fixed width and report 0.
func (t Type) Width() int {
	switch t {
	case TypeBIN, TypeU16, TypeI16:
		return 16
	case TypeU32, TypeI32, TypeF32:
		return 32
	case TypeU64, TypeI64, TypeF64:
		return 64
	default:
		return 0
	}
}

// Words reports how many 16-bit registers the type occupies. STRING's
// length is data-driven, so Words reports 0 for it; callers use
// Entry.Words instead.
func (t Type) Words() int {
	return t.Width() / 16
}

func (t Type) valid() bool {
	switch t {
	case TypeBIN, TypeU16, TypeI16, TypeU32, TypeI32, TypeF32, TypeU64, TypeI64, TypeF64, TypeSTRING:
		return true
	default:
		return false
	}
}

// WordOrder is how a multi-register value is split across registers.
type WordOrder string

// The two word orders a map's defaults or an entry can declare.
const (
	HighFirst WordOrder = "high_first"
	LowFirst  WordOrder = "low_first"
)

// Access is the read/write permission a register entry declares.
type Access string

// The three access levels a register entry can declare. AccessR is the
// default when an entry omits access.
const (
	AccessR  Access = "r"
	AccessRW Access = "rw"
	AccessW  Access = "w"
)

// Poll is one of the fixed polling rates a map's defaults can name.
type Poll string

// The polling rates default_poll accepts.
const (
	PollNone Poll = "none"
	Poll1s   Poll = "1s"
	Poll2s   Poll = "2s"
	Poll5s   Poll = "5s"
	Poll10s  Poll = "10s"
	Poll30s  Poll = "30s"
)

// Defaults holds the map-wide values an entry falls back to when it does
// not override them.
type Defaults struct {
	WordOrder   WordOrder
	ByteSwap    bool
	DefaultPoll Poll
	MaxGap      int // 0..124; bridges an unmapped gap of this many registers or fewer
}

// EnumDef maps an entry's raw value to a display label. Name is empty for
// an enum defined inline on one entry rather than under the map's
// top-level enums.
type EnumDef struct {
	Name   string
	Labels map[uint64]string
}

// Label returns the display label for v, and whether one is defined.
func (e *EnumDef) Label(v uint64) (string, bool) {
	l, ok := e.Labels[v]
	return l, ok
}

// BitfieldDef maps an entry's bit indices to display labels. Name is empty
// for a bitfield defined inline on one entry rather than under the map's
// top-level bitfields.
type BitfieldDef struct {
	Name   string
	Labels map[int]string
}

// Label returns the display label for bit, and whether one is defined.
func (b *BitfieldDef) Label(bit int) (string, bool) {
	l, ok := b.Labels[bit]
	return l, ok
}

// Entry is one named register in a Document, with defaults already
// resolved: WordOrder, ByteSwap, Multiplier and Offset always carry a
// concrete value, never a "use the map default" placeholder.
type Entry struct {
	Name          string
	Address       uint16 // 0-based protocol address; see ADR 0003
	Kind          Kind
	Type          Type // zero value for a co/di entry
	Length        int  // registers consumed by a STRING entry; 0 otherwise
	WordOrder     WordOrder
	ByteSwap      bool
	Multiplier    float64 // resolved; 1 unless overridden
	Offset        float64 // resolved; 0 unless overridden
	ScaleRegister string  // name of the entry holding this entry's SF; empty when unused
	Unit          string
	Range         *[2]float64 // expected [min, max] in engineering units (after multiplier/offset); nil when absent
	Access        Access
	Enum          *EnumDef
	Bitfield      *BitfieldDef
	Description   string
	DocAddress    string // vendor's own numbering; informational, never used to address the device
	Line          int    // yaml line the entry started on

	// nameLine and scaleRegLine pin later diagnostics (duplicate name,
	// case-only clash, missing scale_register) to the field that caused
	// them rather than the entry's first line.
	nameLine     int
	scaleRegLine int
}

// Words reports how many 16-bit registers this entry occupies on the wire.
func (e Entry) Words() int {
	switch {
	case e.Type == TypeSTRING:
		return e.Length
	case e.Kind == KindCO || e.Kind == KindDI:
		return 1
	default:
		return e.Type.Words()
	}
}

// addrKey identifies one register on the wire, independent of which entry
// (if any) covers it.
type addrKey struct {
	kind Kind
	addr uint16
}

// UnmappedRow records a source row an importer could not turn into an
// Entry. It lives under the top-level `metadata.unmapped` list so a human
// can see what the import left out; modbustui never reads it to address a
// device. Row is the 1-based line in the source file, Cells the raw cells
// keyed by column name, and Reason why the row was not placed.
type UnmappedRow struct {
	Row    int
	Cells  map[string]string
	Reason string
}

// Document is one fully loaded and validated register map for one device.
type Document struct {
	Device    string
	Defaults  Defaults
	Metadata  map[string]string // informational only; never used to address a device
	Unmapped  []UnmappedRow     // metadata.unmapped: source rows an importer left out
	Enums     map[string]*EnumDef
	Bitfields map[string]*BitfieldDef
	Registers []Entry

	byAddr map[addrKey][]*Entry
}

// EntriesAt returns every entry whose address range covers address on
// kind, in the order they appear in Registers. More than one entry
// covering the same address is a loader warning (overlap), not an error,
// so the result can have more than one element.
func (d Document) EntriesAt(kind Kind, address uint16) []*Entry {
	return d.byAddr[addrKey{kind, address}]
}

// Level is a Diagnostic's severity.
type Level int

// The two diagnostic severities Load reports.
const (
	LevelError Level = iota
	LevelWarning
)

// String renders the level the way a diagnostic line does: "error" or
// "warning".
func (l Level) String() string {
	if l == LevelWarning {
		return "warning"
	}
	return "error"
}

// Diagnostic is one loader finding, positioned at the line in File that
// caused it.
type Diagnostic struct {
	File    string
	Line    int
	Level   Level
	Message string
}

// String renders the diagnostic as "file:line: level: message", the form
// `modbustui map check` prints on stderr.
func (d Diagnostic) String() string {
	return fmt.Sprintf("%s:%d: %s: %s", d.File, d.Line, d.Level, d.Message)
}
