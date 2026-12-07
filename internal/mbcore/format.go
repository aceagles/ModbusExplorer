package mbcore

// Engineering-value formatting for map entries. Like decode.go, this file is
// pure: it turns a modbusmap.Entry plus the raw words already read from the
// wire into display text, with no tview or Modbus client dependency, so it
// is usable by address tiles, views, writes and a headless `map read` alike
// (see PRD "Engineering formatter" under S4, and modbustui CONTEXT.md for
// the ABCD/CDAB/BADC/DCBA word-order vocabulary).
//
// FormatEntry decodes every entry type itself — including U64/I64/F64 and
// Entry.ByteSwap — rather than reusing decode.go's DataType/WordOrder: I3.2
// (U64/I64/F64 in the tile type cycle) and I2.2/I3.1 (byte swap in decode.go)
// are not done yet, and another agent is mid-change on decode.go's WordOrder
// while this file is being written. The two decoders would agree today (both
// implement the same ABCD/CDAB/BADC/DCBA rules) but are kept independent so
// neither blocks the other. Once both land, decode.go's combine/numeric
// helpers could grow byte-swap and 64-bit support and this file could call
// them instead of orderedBytes/decodeUint/numericValue below — that is the
// seam future work plugs into; FormatEntry's own signature does not need to
// change either way, since it always took raw words in and text out.
import (
	"math"
	"strconv"
	"strings"

	"ModbusExplorer/internal/modbusmap"
)

// FormatEntry renders words as the one-line engineering value a view row
// shows for e: a scaled number with its unit, an "N label" enum (an unknown
// raw value renders "N ?"), a bitfield's set labels joined with ", " (or "—"
// when none are set or labelled), or decoded ASCII text for a STRING entry.
// words is whatever DecodeRegisters/DecodeBits already read for e's address
// range — e.Words() registers, or one bit packed as 0/1 for a co/di entry.
//
// sf is the entry's own scale-factor value, consulted only when
// e.ScaleRegister is set: value = typed_raw × 10^SF + offset replaces the
// usual multiplier per ADR 0001. nil renders "?" — the SF register has not
// been read yet, its read failed, or it returned the SunSpec
// not-implemented sentinel 0x8000; a caller with no scale_register entries
// can always pass nil. Resolving *when* to pass nil belongs to the read
// planner (S6), not here.
func FormatEntry(e modbusmap.Entry, words []uint16, sf *float64) string {
	switch {
	case e.Bitfield != nil:
		return formatBitfield(e, words)
	case e.Enum != nil:
		return formatEnum(e, words)
	case e.Type == modbusmap.TypeSTRING:
		return decodeASCII(words, e.ByteSwap)
	default:
		v, ok := numericValue(e, words)
		if !ok {
			return "?"
		}
		return formatScaled(e, v, sf)
	}
}

// orderedBytes returns words as a big-endian byte slice — most significant
// byte first — after applying order (register order) and byteSwap (the two
// bytes within each register), so every multi-register type below reads it
// with one left-shift accumulation instead of its own word-order switch.
// order == HighFirst, byteSwap == false reproduces words unchanged (ABCD);
// LowFirst reverses the register order (CDAB); byteSwap swaps each
// register's two bytes on top of either (BADC, DCBA).
func orderedBytes(words []uint16, order modbusmap.WordOrder, byteSwap bool) []byte {
	n := len(words)
	b := make([]byte, 0, n*2)
	for i := range words {
		w := words[i]
		if order == modbusmap.LowFirst {
			w = words[n-1-i]
		}
		hi, lo := byte(w>>8), byte(w)
		if byteSwap {
			hi, lo = lo, hi
		}
		b = append(b, hi, lo)
	}
	return b
}

// decodeUint reads b as an unsigned big-endian integer. It accepts any
// length, so it serves 16-, 32- and 64-bit words alike (and, for a co/di
// entry, the single 0/1 byte pair FormatEntry's caller packs into words).
func decodeUint(b []byte) uint64 {
	var v uint64
	for _, x := range b {
		v = v<<8 | uint64(x)
	}
	return v
}

// signExtend reinterprets the low bits bits of v as a two's-complement
// integer of that width.
func signExtend(v uint64, bits int) int64 {
	shift := 64 - bits
	return int64(v<<shift) >> shift
}

// numericValue decodes words as e's typed raw value, honouring e.WordOrder
// and e.ByteSwap. It returns false for a type numericValue does not cover
// (today, only STRING — routed elsewhere in FormatEntry before this runs).
// A co/di entry carries the zero Type; its raw value is the 0/1 word
// unsigned, the same as U16.
func numericValue(e modbusmap.Entry, words []uint16) (float64, bool) {
	b := orderedBytes(words, e.WordOrder, e.ByteSwap)
	switch e.Type {
	case modbusmap.TypeU16, modbusmap.TypeU32, modbusmap.TypeU64, modbusmap.TypeBIN, "":
		return float64(decodeUint(b)), true
	case modbusmap.TypeI16:
		return float64(signExtend(decodeUint(b), 16)), true
	case modbusmap.TypeI32:
		return float64(signExtend(decodeUint(b), 32)), true
	case modbusmap.TypeI64:
		return float64(signExtend(decodeUint(b), 64)), true
	case modbusmap.TypeF32:
		return float64(math.Float32frombits(uint32(decodeUint(b)))), true
	case modbusmap.TypeF64:
		return math.Float64frombits(decodeUint(b)), true
	default:
		return 0, false
	}
}

// formatScaled renders raw (e's typed value) per ADR 0001: value = raw ×
// multiplier + offset, or raw × 10^SF + offset when e.ScaleRegister is set.
// Precision comes from scaledDecimals, which Row.Scaled and the write form
// also use, so a value does not appear to change resolution when a map starts
// covering its address or when it is shown in a different pane.
func formatScaled(e modbusmap.Entry, raw float64, sf *float64) string {
	mult := e.Multiplier
	if e.ScaleRegister != "" {
		if sf == nil {
			return "?"
		}
		mult = math.Pow(10, *sf)
	}
	v := raw*mult + e.Offset
	s := formatScaledValue(v, entryFloatBits(e.Type), mult, e.Offset)
	if e.Unit == "" {
		return s
	}
	return s + " " + e.Unit
}

// formatEnum renders words' raw value against e.Enum: "N Label" for a known
// value, "N ?" for one the enum does not define.
func formatEnum(e modbusmap.Entry, words []uint16) string {
	v := decodeUint(orderedBytes(words, e.WordOrder, e.ByteSwap))
	n := strconv.FormatUint(v, 10)
	if label, ok := e.Enum.Label(v); ok {
		return n + " " + label
	}
	return n + " ?"
}

// formatBitfield renders words' set, labelled bits against e.Bitfield, low
// bit first, joined with ", "; "—" when no bit is both set and labelled.
// e.Type.Width() bounds the scan for a sized type; a co/di entry (zero
// Type, zero Width) scans the one word FormatEntry's caller packs it into.
func formatBitfield(e modbusmap.Entry, words []uint16) string {
	v := decodeUint(orderedBytes(words, e.WordOrder, e.ByteSwap))
	width := e.Type.Width()
	if width == 0 {
		width = len(words) * 16
	}

	var labels []string
	for bit := 0; bit < width; bit++ {
		if v&(1<<uint(bit)) == 0 {
			continue
		}
		if label, ok := e.Bitfield.Label(bit); ok {
			labels = append(labels, label)
		}
	}
	if len(labels) == 0 {
		return "—"
	}
	return strings.Join(labels, ", ")
}

// decodeASCII renders a STRING entry's words as text: two ASCII characters
// per register, high byte first unless byteSwap swaps the pair, NUL bytes
// dropped (the pad byte, not a displayable character), and any other
// non-printable byte (outside 0x20-0x7E) shown as '.'. Word order plays no
// part here — a vendor document giving a STRING's registers as, say,
// low-word-first would still list its characters left to right — so this
// reads words in the order given, unlike orderedBytes above.
func decodeASCII(words []uint16, byteSwap bool) string {
	var sb strings.Builder
	for _, w := range words {
		hi, lo := byte(w>>8), byte(w)
		if byteSwap {
			hi, lo = lo, hi
		}
		for _, c := range [2]byte{hi, lo} {
			switch {
			case c == 0:
				continue
			case c < 0x20 || c > 0x7E:
				sb.WriteByte('.')
			default:
				sb.WriteByte(c)
			}
		}
	}
	return sb.String()
}

// entryFloatBits reports 32 or 64 for a float-typed entry, 0 otherwise, so
// scaledDecimals can tell a self-resolving float from a scaled integer.
func entryFloatBits(t modbusmap.Type) int {
	switch t {
	case modbusmap.TypeF32:
		return 32
	case modbusmap.TypeF64:
		return 64
	}
	return 0
}
