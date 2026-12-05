package mbcore

// Pure register decode and encode. Nothing in this file imports tview or the
// Modbus client: it turns []uint16 into typed rows and typed text back into
// []uint16, so it can be tested on its own and reused by a future map decoder.

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// DataType is how one row of a register group is interpreted.
type DataType int

const (
	TypeU16 DataType = iota
	TypeI16
	TypeU32
	TypeI32
	TypeF32
	TypeU64
	TypeI64
	TypeF64
	TypeBIN
)

// typeCycle is the order `t` walks through; `T` walks it backwards.
var typeCycle = []DataType{TypeU16, TypeI16, TypeU32, TypeI32, TypeF32, TypeU64, TypeI64, TypeF64, TypeBIN}

// writeTypes are the types a register write can be encoded from.
var writeTypes = []DataType{TypeU16, TypeI16, TypeU32, TypeI32, TypeF32, TypeU64, TypeI64, TypeF64}

func (t DataType) String() string {
	switch t {
	case TypeU16:
		return "U16"
	case TypeI16:
		return "I16"
	case TypeU32:
		return "U32"
	case TypeI32:
		return "I32"
	case TypeF32:
		return "F32"
	case TypeU64:
		return "U64"
	case TypeI64:
		return "I64"
	case TypeF64:
		return "F64"
	case TypeBIN:
		return "BIN"
	}
	return fmt.Sprintf("type(%d)", int(t))
}

// Words is the number of registers the type consumes.
func (t DataType) Words() int {
	switch t {
	case TypeU64, TypeI64, TypeF64:
		return 4
	case TypeU32, TypeI32, TypeF32:
		return 2
	}
	return 1
}

// nextType steps through typeCycle. remaining is the number of registers
// available from this row's offset to the end of the group (inclusive); a
// type wider than that is skipped, whether it is a 32-bit type on the last
// register or a 64-bit type within four registers of the end.
func nextType(cur DataType, step int, remaining int) DataType {
	idx := 0
	for i, t := range typeCycle {
		if t == cur {
			idx = i
		}
	}
	n := len(typeCycle)
	for range n {
		idx = ((idx+step)%n + n) % n
		if typeCycle[idx].Words() <= remaining {
			return typeCycle[idx]
		}
	}
	return cur
}

// WordOrder is how a 32-bit value is split across its two registers: word
// order (which register holds the more significant half) and byte swap
// (whether each register's own two bytes are exchanged), combined into one
// value. The two settings are independent (see CONTEXT.md's "Word order /
// byte swap" entry), so WordOrder packs them as two bits: bit 0 is word
// order, bit 1 is byte swap. That gives the four labelled orders — ABCD
// (high word, no swap), CDAB (low word, no swap), BADC (high word, swap) and
// DCBA (low word, swap) — while keeping HighFirst/LowFirst valid on their
// own wherever byte swap is irrelevant (single-register types) or not yet
// wired up (the write form's word-order dropdown).
type WordOrder int

const (
	// HighFirst puts the high word in the lower address (ABCD). The GUI's original order.
	HighFirst WordOrder = iota
	// LowFirst puts the low word in the lower address (CDAB).
	LowFirst
	// HighFirstSwap is HighFirst with each register's two bytes swapped (BADC).
	HighFirstSwap
	// LowFirstSwap is LowFirst with each register's two bytes swapped (DCBA).
	LowFirstSwap
)

// lowFirst reports whether o puts the low word in the lower address.
func (o WordOrder) lowFirst() bool { return o&LowFirst != 0 }

// swapped reports whether o exchanges each register's two bytes.
func (o WordOrder) swapped() bool { return o&HighFirstSwap != 0 }

func (o WordOrder) String() string {
	switch {
	case o.lowFirst() && o.swapped():
		return "DCBA"
	case o.lowFirst():
		return "CDAB"
	case o.swapped():
		return "BADC"
	default:
		return "ABCD"
	}
}

// swapBytes exchanges the high and low byte of one register. Relies on
// uint16's defined wraparound: w<<8 keeps only the low byte, shifted high.
func swapBytes(w uint16) uint16 { return w<<8 | w>>8 }

// combineWords reassembles any number of registers into a big-endian
// unsigned value. Byte swap is undone register-by-register first, then the
// whole register order is reversed when the order is low-word-first — so
// BADC/DCBA decode to the same value as ABCD/CDAB once their swap is
// reversed, and the same rule scales from one register (16-bit types, where
// the reversal step is a no-op — only the byte swap can act on a single
// register) through two (32-bit types) to four (64-bit types) with no
// per-width special case. combine and split below are the two- and
// four-register callers; numeric and FormatValue call it directly for
// one-register types.
func combineWords(words []uint16, order WordOrder) uint64 {
	ws := append([]uint16(nil), words...)
	if order.swapped() {
		for i, w := range ws {
			ws[i] = swapBytes(w)
		}
	}
	if order.lowFirst() {
		for i, j := 0, len(ws)-1; i < j; i, j = i+1, j-1 {
			ws[i], ws[j] = ws[j], ws[i]
		}
	}
	var v uint64
	for _, w := range ws {
		v = v<<16 | uint64(w)
	}
	return v
}

// splitWords is combineWords's inverse: place v's n registers most- to
// least-significant, then reverse register order and swap each register's
// bytes per order.
func splitWords(v uint64, n int, order WordOrder) []uint16 {
	ws := make([]uint16, n)
	for i := n - 1; i >= 0; i-- {
		ws[i] = uint16(v)
		v >>= 16
	}
	if order.lowFirst() {
		for i, j := 0, len(ws)-1; i < j; i, j = i+1, j-1 {
			ws[i], ws[j] = ws[j], ws[i]
		}
	}
	if order.swapped() {
		for i, w := range ws {
			ws[i] = swapBytes(w)
		}
	}
	return ws
}

// combine reassembles two registers into a 32-bit value; see combineWords.
func combine(w0, w1 uint16, order WordOrder) uint32 {
	return uint32(combineWords([]uint16{w0, w1}, order))
}

// split is combine's inverse; see splitWords.
func split(v uint32, order WordOrder) []uint16 {
	return splitWords(uint64(v), 2, order)
}

// Row is one decoded line of a register or bit group.
//
// Name, Multiplier and Offset are the seam for a future register-map decoder.
// Their zero values mean "unmapped": no name, and no scaled value is shown.
type Row struct {
	Index int      // index of the first register within the group
	Addr  uint16   // protocol address of the first register
	Type  DataType // meaningless for bit groups
	Words []uint16 // the raw registers this row consumed (bit groups: 0 or 1)
	Value string   // typed value as displayed
	Bit   bool     // row belongs to a coil/discrete group

	Name       string
	Multiplier float64
	Offset     float64 // additive offset applied after the multiplier
}

// Mapped reports whether a map has supplied a scale for this row.
func (r Row) Mapped() bool { return r.Multiplier != 0 || r.Offset != 0 }

// AddrLabel is "100" for a one-register row and "100-101" for a spanning one.
func (r Row) AddrLabel() string {
	if len(r.Words) == 2 {
		return fmt.Sprintf("%d-%d", r.Addr, r.Addr+1)
	}
	return strconv.Itoa(int(r.Addr))
}

// RawLabel renders the consumed registers in hex.
func (r Row) RawLabel() string {
	if r.Bit {
		return ""
	}
	parts := make([]string, len(r.Words))
	for i, w := range r.Words {
		parts[i] = fmt.Sprintf("0x%04X", w)
	}
	return strings.Join(parts, " ")
}

// Scaled renders value*Multiplier+Offset for a mapped row, "" otherwise.
func (r Row) Scaled(order WordOrder) string {
	if !r.Mapped() || r.Bit {
		return ""
	}
	v, ok := numeric(r.Type, r.Words, order)
	if !ok {
		return ""
	}
	m := r.Multiplier
	if m == 0 {
		m = 1
	}
	return formatScaledValue(v*m+r.Offset, r.Type.floatBits(), m, r.Offset)
}

// Layout walks the type map from offset 0 and returns each row's starting
// offset and type. A type at offset i consumes i..i+Words()-1; one that
// would run past the end of the group is shown as U16 but left in the map,
// so it comes back when the quantity grows again.
func Layout(types map[int]DataType, n int) []Row {
	var rows []Row
	for i := 0; i < n; {
		t, ok := types[i]
		if !ok {
			t = TypeU16
		}
		if i+t.Words() > n {
			t = TypeU16
		}
		rows = append(rows, Row{Index: i, Type: t})
		i += t.Words()
	}
	return rows
}

// SetType records type t for the row starting at offset i. Choosing a
// multi-register type swallows the registers after i up to its width, so
// any type recorded on one of them is dropped; choosing a 16-bit type
// re-exposes those registers as their own U16 rows. It refuses a type that
// would run past the end of the group.
func SetType(types map[int]DataType, n, i int, t DataType) error {
	if i+t.Words() > n {
		return fmt.Errorf("%s needs %d register(s); only %d are left", t, t.Words(), n-i)
	}
	if t == TypeU16 {
		delete(types, i)
	} else {
		types[i] = t
	}
	for k := i + 1; k < i+t.Words(); k++ {
		delete(types, k)
	}
	return nil
}

// DecodeRegisters produces the rows for a register group.
func DecodeRegisters(start uint16, words []uint16, types map[int]DataType, order WordOrder) []Row {
	rows := Layout(types, len(words))
	for k := range rows {
		r := &rows[k]
		r.Addr = start + uint16(r.Index)
		r.Words = words[r.Index : r.Index+r.Type.Words()]
		r.Value = FormatValue(r.Type, r.Words, order)
	}
	return rows
}

// DecodeBits produces one row per coil or discrete input.
func DecodeBits(start uint16, bits []uint16) []Row {
	rows := make([]Row, len(bits))
	for i, b := range bits {
		rows[i] = Row{Index: i, Addr: start + uint16(i), Words: []uint16{b}, Bit: true, Value: strconv.Itoa(int(b))}
	}
	return rows
}

// numeric returns the row's value as a float for scaling. BIN has none.
func numeric(t DataType, w []uint16, order WordOrder) (float64, bool) {
	switch t {
	case TypeU16:
		return float64(combineWords(w, order)), true
	case TypeI16:
		return float64(int16(combineWords(w, order))), true
	case TypeU32:
		return float64(combine(w[0], w[1], order)), true
	case TypeI32:
		return float64(int32(combine(w[0], w[1], order))), true
	case TypeF32:
		return float64(math.Float32frombits(combine(w[0], w[1], order))), true
	case TypeU64:
		return float64(combineWords(w, order)), true
	case TypeI64:
		return float64(int64(combineWords(w, order))), true
	case TypeF64:
		return math.Float64frombits(combineWords(w, order)), true
	}
	return 0, false
}

// FormatValue renders the typed value the way the GUI did.
func FormatValue(t DataType, w []uint16, order WordOrder) string {
	switch t {
	case TypeBIN:
		s := fmt.Sprintf("%016b", combineWords(w, order))
		return s[0:4] + " " + s[4:8] + " " + s[8:12] + " " + s[12:16]
	case TypeU16:
		return strconv.FormatUint(combineWords(w, order), 10)
	case TypeI16:
		return strconv.Itoa(int(int16(combineWords(w, order))))
	case TypeU32:
		return strconv.FormatUint(uint64(combine(w[0], w[1], order)), 10)
	case TypeI32:
		return strconv.Itoa(int(int32(combine(w[0], w[1], order))))
	case TypeF32:
		return FormatF32(math.Float32frombits(combine(w[0], w[1], order)))
	case TypeU64:
		return strconv.FormatUint(combineWords(w, order), 10)
	case TypeI64:
		return strconv.FormatInt(int64(combineWords(w, order)), 10)
	case TypeF64:
		return FormatF64(math.Float64frombits(combineWords(w, order)))
	}
	return "?"
}

// Decimal places per register width; see formatFloat.
const (
	f32Decimals = 3
	f64Decimals = 8
)

// formatFloat is FormatF32/FormatF64's shared rule, with the decimal count
// following the register width: F32 gets 3 decimals, F64 gets 8. A value
// within one display tick of an integer gets none, and |v|<1 gets extra
// figures so small values keep their significant digits.
//
// Precision used to be 3 for both, so a value kept its presentation when its
// register width changed. That made F64 indistinguishable from F32 on screen,
// which defeats the point of cycling a register to F64 at all: pi read as F64
// showed 3.142, telling you nothing an F32 could not.
//
// The GUI tested `v % 1 < 0.001`, which is true for every negative number and
// printed -2.5 as "-3"; this uses the distance to the nearest integer instead.
func formatFloat(v float64, bitSize int) string {
	decimals := f32Decimals
	if bitSize == 64 {
		decimals = f64Decimals
	}
	// One display tick: the smallest difference the chosen precision can show,
	// so "near enough an integer to print as one" scales with the type.
	tick := math.Pow(10, -float64(decimals))
	switch {
	case math.IsNaN(v):
		return "NaN"
	case math.IsInf(v, 1):
		return "+Inf"
	case math.IsInf(v, -1):
		return "-Inf"
	case v == 0:
		return strconv.FormatFloat(0, 'f', decimals, bitSize)
	case math.Abs(v) < 1:
		exp := int(math.Floor(math.Log10(math.Abs(v))))
		if exp < -6 {
			return strconv.FormatFloat(v, 'e', decimals, bitSize)
		}
		return strconv.FormatFloat(v, 'f', decimals-exp, bitSize)
	case math.Abs(v-math.Round(v)) < tick:
		return strconv.FormatFloat(v, 'f', 0, bitSize)
	default:
		return strconv.FormatFloat(v, 'f', decimals, bitSize)
	}
}

// maxScaledDecimals caps the width a multiplier can force, so float noise in
// a map's multiplier cannot widen a column without limit.
const maxScaledDecimals = 10

// decimalPlaces counts the digits after the point in v's shortest exact
// decimal form: 0.1 gives 1, 0.0625 gives 4, 10 gives 0.
func decimalPlaces(v float64) int {
	s := strconv.FormatFloat(v, 'f', -1, 64)
	i := strings.IndexByte(s, '.')
	if i < 0 {
		return 0
	}
	return min(len(s)-i-1, maxScaledDecimals)
}

// scaledDecimals is the resolution an integer register's scaled value is shown
// at: the one the map declares. A multiplier of 0.1 resolves tenths, 1 resolves
// whole units, so a counter keeps every digit rather than being rounded to six
// significant figures and printed as 1.23457e+08.
func scaledDecimals(mult, offset float64) int {
	return max(decimalPlaces(mult), decimalPlaces(offset))
}

// formatScaledValue renders an already-scaled value. The three places a scaled
// value reaches a user — the tile's Scaled column, a map entry's engineering
// text and the write form's preview — all go through here, so the same
// register never shows a different resolution in two panes.
//
// A float register is left at six significant figures: it carries its own
// resolution, and the multiplier says nothing about it, so deriving decimals
// from the multiplier would round pi to "3" at multiplier 1. Only integer
// registers take their resolution from the map.
//
// floatBits is 32 or 64 for a float register and 0 for everything else.
func formatScaledValue(v float64, floatBits int, mult, offset float64) string {
	if floatBits != 0 {
		return strconv.FormatFloat(v, 'g', 6, 64)
	}
	return strconv.FormatFloat(v, 'f', scaledDecimals(mult, offset), 64)
}

// floatBits reports 32 or 64 for a float row type, 0 otherwise.
func (t DataType) floatBits() int {
	switch t {
	case TypeF32:
		return 32
	case TypeF64:
		return 64
	}
	return 0
}

// FormatF32 follows the GUI: see formatFloat.
func FormatF32(f float32) string { return formatFloat(float64(f), 32) }

// FormatF64 is FormatF32's F64 counterpart. It shares formatFloat's rule but
// not its precision: an F64 prints f64Decimals places so the extra width is
// visible on screen.
func FormatF64(f float64) string { return formatFloat(f, 64) }

// EditValue renders a row's value for pre-filling a write form: exact rather
// than display-rounded, so writing it back unchanged changes nothing.
func EditValue(t DataType, w []uint16, order WordOrder) string {
	switch t {
	case TypeF32:
		return strconv.FormatFloat(float64(math.Float32frombits(combine(w[0], w[1], order))), 'g', -1, 32)
	case TypeF64:
		return strconv.FormatFloat(math.Float64frombits(combineWords(w, order)), 'g', -1, 64)
	case TypeBIN:
		return FormatValue(TypeU16, w, order)
	}
	return FormatValue(t, w, order)
}

// parseUint64 parses s's unsigned magnitude (decimal or 0x-prefixed hex) and
// reports separately whether s carried a leading '-', since U64's full range
// doesn't fit in a signed int64 for parseInteger to return directly. Leading
// zeros stay decimal — Go's base-0 parse would read "010" as octal 8.
func parseUint64(s string) (mag uint64, neg bool, err error) {
	s = strings.TrimSpace(s)
	neg = strings.HasPrefix(s, "-")
	body := strings.TrimPrefix(strings.TrimPrefix(s, "-"), "+")
	base := 10
	if strings.HasPrefix(body, "0x") || strings.HasPrefix(body, "0X") {
		body, base = body[2:], 16
	}
	if body == "" {
		return 0, false, fmt.Errorf("%q is not a number", s)
	}
	mag, err = strconv.ParseUint(body, base, 64)
	if err != nil {
		return 0, false, fmt.Errorf("%q is not an integer", s)
	}
	return mag, neg, nil
}

// parseInteger accepts decimal and 0x-prefixed hex, signed within int64 —
// every register type but U64 fits int64, so this is the common path;
// Encode's U64 case uses parseUint64 directly for its wider range.
func parseInteger(s string) (int64, error) {
	mag, neg, err := parseUint64(s)
	if err != nil {
		return 0, err
	}
	// MinInt64's magnitude (9223372036854775808) is one more than MaxInt64,
	// since two's complement has one more negative value than positive;
	// this was unreachable before I64 (no other type's range comes close
	// to int64's own limit) so the off-by-one never surfaced.
	limit := uint64(math.MaxInt64)
	if neg {
		limit++
	}
	if mag > limit {
		return 0, fmt.Errorf("%q is not an integer", s)
	}
	if neg {
		return -int64(mag), nil
	}
	return int64(mag), nil
}

// encodeFloat parses text as a float and packs it per t: F32 truncates to
// float32 and is rejected outside its finite range (as before); F64 keeps
// full float64 precision and is rejected only for NaN/Inf, which have no
// register encoding.
func encodeFloat(t DataType, text string, order WordOrder) ([]uint16, error) {
	f, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return nil, fmt.Errorf("%q is not a number", text)
	}
	if t == TypeF32 {
		if math.IsNaN(f) || math.IsInf(f, 0) || math.Abs(f) > math.MaxFloat32 {
			return nil, fmt.Errorf("%s is outside the finite F32 range", text)
		}
		return split(math.Float32bits(float32(f)), order), nil
	}
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return nil, fmt.Errorf("%s is outside the finite F64 range", text)
	}
	return splitWords(math.Float64bits(f), 4, order), nil
}

// encodeU64 parses text as an unsigned 64-bit integer. U64's magnitude can
// exceed math.MaxInt64, so it can't share parseInteger and the signed range
// check in Encode below; parseUint64 reports the sign separately instead of
// folding it into a (possibly overflowing) signed result.
func encodeU64(text string, order WordOrder) ([]uint16, error) {
	mag, neg, err := parseUint64(text)
	if err != nil {
		return nil, err
	}
	if neg {
		return nil, fmt.Errorf("%s is outside the U64 range 0..%d", text, uint64(math.MaxUint64))
	}
	return splitWords(mag, 4, order), nil
}

// Encode turns typed text into register words. Out-of-range values are
// rejected, never truncated.
func Encode(t DataType, text string, order WordOrder) ([]uint16, error) {
	text = strings.TrimSpace(text)
	switch t {
	case TypeF32, TypeF64:
		return encodeFloat(t, text, order)
	case TypeU64:
		return encodeU64(text, order)
	}

	v, err := parseInteger(text)
	if err != nil {
		return nil, err
	}
	lo, hi := int64(0), int64(0)
	switch t {
	case TypeU16, TypeBIN:
		lo, hi = 0, math.MaxUint16
	case TypeI16:
		lo, hi = math.MinInt16, math.MaxInt16
	case TypeU32:
		lo, hi = 0, math.MaxUint32
	case TypeI32:
		lo, hi = math.MinInt32, math.MaxInt32
	case TypeI64:
		lo, hi = math.MinInt64, math.MaxInt64
	default:
		return nil, fmt.Errorf("cannot encode %s", t)
	}
	if v < lo || v > hi {
		return nil, fmt.Errorf("%d is outside the %s range %d..%d", v, t, lo, hi)
	}
	// splitWords handles every width uniformly, including one register: byte
	// swap is a wire property independent of type width, so a U16/I16/BIN
	// write must honour BADC/DCBA the same way a U32 or U64 write does. Word
	// order itself has no effect at width one (see combineWords).
	return splitWords(uint64(v), t.Words(), order), nil
}

// ParseCoil accepts 0/1, on/off and true/false.
func ParseCoil(text string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "1", "on", "true":
		return true, nil
	case "0", "off", "false":
		return false, nil
	}
	return false, fmt.Errorf("coil value %q must be 0 or 1", text)
}

// RowMatcher decides whether a row survives the `/` filter. Today it matches
// on address; a register-map decoder can extend it to match Name.
type RowMatcher func(Row) bool

// NewAddrMatcher builds a matcher from filter text: "N" keeps rows covering
// address N, "A-B" keeps rows overlapping that range, anything else is a
// substring match against the address label and the name.
func NewAddrMatcher(text string) RowMatcher {
	text = strings.TrimSpace(text)
	if text == "" {
		return func(Row) bool { return true }
	}
	lo, hi, ok := parseRange(text)
	if ok {
		return func(r Row) bool {
			end := int(r.Addr) + max(len(r.Words), 1) - 1
			return int(r.Addr) <= hi && end >= lo
		}
	}
	needle := strings.ToLower(text)
	return func(r Row) bool {
		return strings.Contains(r.AddrLabel(), needle) || strings.Contains(strings.ToLower(r.Name), needle)
	}
}

func parseRange(text string) (lo, hi int, ok bool) {
	a, b, isRange := strings.Cut(text, "-")
	x, err := strconv.Atoi(a)
	if err != nil {
		return 0, 0, false
	}
	if !isRange {
		return x, x, true
	}
	y, err := strconv.Atoi(b)
	if err != nil || y < x {
		return 0, 0, false
	}
	return x, y, true
}
