package mbcore

// Inverse encoding: turning the engineering value a person types for a write
// back into register words. Like format.go and decode.go, this file is pure
// (no tview or Modbus client dependency) so it is testable on its own and
// safe to call before anything is sent to a device (see PRD "Inverse
// encoder" under S7, and ADR 0001 for the one scaling formula this inverts).
//
// InverseEncode is deliberately the exact inverse of FormatEntry: it shares
// FormatEntry's scaling formula, and calls FormatEntry itself to produce the
// read-back preview, so a write's confirm dialogue can never disagree with
// what the view will show once the write lands. It reuses decode.go's Encode
// and word-order bit layout for the actual register packing rather than
// re-implementing it, since Encode already handles every DataType including
// U64/I64/F64.
import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"ModbusExplorer/internal/modbusmap"
)

// InverseEncode turns text — the engineering value a person typed for entry
// e — into the words a write should send. sf is e's own resolved
// scale-factor value, exactly as FormatEntry takes it: required (non-nil)
// whenever e.ScaleRegister is set, ignored otherwise.
//
// It returns the register words to write, rawTyped (the typed raw value
// actually encoded — e.g. 123 for "12.34" at ×0.1), and readBack — the
// engineering text FormatEntry(e, words, sf) renders for those words, i.e.
// what the device will read back. Wiring this into the write form (the
// confirm dialogue, re-reading a pending SF first) is I7.2; this function
// only ever reads e and sf, never a live device.
//
// Integer types round half away from zero (math.Round's rule); F32/F64 keep
// the value exactly as parsed. An enum entry resolves text against its
// labels first (falling back to a bare number), bypassing multiplier/offset
// entirely — the same way FormatEntry's formatEnum does not scale.
//
// InverseEncode refuses, before doing any of that: an access: r entry (the
// message points at an address tile, per US-33), a bitfield entry (writes
// are not supported yet, per US-35), a STRING entry (same reason), and a
// kind: ir or di entry (both are inherently read-only on the wire). Every
// other error — an unparsable value, an out-of-range value (reported in
// engineering units, per US-31), or a scale_register entry whose SF has not
// been resolved (sf == nil) — comes from decoding text itself.
func InverseEncode(e modbusmap.Entry, text string, sf *float64) (words []uint16, rawTyped float64, readBack string, err error) {
	if err := refusalReason(e); err != nil {
		return nil, 0, "", err
	}

	dt, err := inverseDataType(e)
	if err != nil {
		return nil, 0, "", err
	}
	order := wordOrderForEntry(e)

	text = strings.TrimSpace(text)
	if text == "" {
		return nil, 0, "", errors.New("a value is required")
	}

	var raw, mult, offset float64
	switch {
	case e.Enum != nil:
		raw, err = enumRawValue(e, text)
		mult, offset = 1, 0
	default:
		raw, err = scaledRawValue(e, text, sf)
		mult, offset = resolvedScale(e, sf)
	}
	if err != nil {
		return nil, 0, "", err
	}

	rawTyped, rawText, err := roundAndCheckRange(dt, raw, mult, offset, text, e.Unit)
	if err != nil {
		return nil, 0, "", err
	}

	words, err = Encode(dt, rawText, order)
	if err != nil {
		// Not expected once roundAndCheckRange has already bounded rawTyped
		// to dt's range, but Encode's own error is more informative than
		// swallowing it if the two ever disagree.
		return nil, 0, "", err
	}
	return words, rawTyped, FormatEntry(e, words, sf), nil
}

// refusalReason reports why e can never be written from a view, or nil when
// a write is worth attempting. Checked in the order the PRD lists them:
// read-only, bitfield, STRING, ir/di.
func refusalReason(e modbusmap.Entry) error {
	switch {
	case e.Access == modbusmap.AccessR:
		return fmt.Errorf("%s is read-only; write from an address tile if you really mean it", entryLabel(e))
	case e.Bitfield != nil:
		return errors.New("bitfield writes are not supported yet")
	case e.Type == modbusmap.TypeSTRING:
		return errors.New("STRING writes are not supported yet")
	case e.Kind == modbusmap.KindIR || e.Kind == modbusmap.KindDI:
		return fmt.Errorf("%s entries are read-only; write from an address tile if you really mean it", e.Kind)
	default:
		return nil
	}
}

// entryLabel names e for an error message, falling back to a generic phrase
// for an entry with no Name (an unmapped address tile write, say).
func entryLabel(e modbusmap.Entry) string {
	if e.Name != "" {
		return e.Name
	}
	return "this entry"
}

// inverseDataType maps e's modbusmap.Type to the decode.go DataType Encode
// packs words for. A co/di entry carries the zero Type; it reads and writes
// as an unsigned 16-bit word, the same convention FormatEntry's
// numericValue uses. e.Type == TypeSTRING is refused before this runs.
func inverseDataType(e modbusmap.Entry) (DataType, error) {
	switch e.Type {
	case modbusmap.TypeU16, "":
		return TypeU16, nil
	case modbusmap.TypeI16:
		return TypeI16, nil
	case modbusmap.TypeU32:
		return TypeU32, nil
	case modbusmap.TypeI32:
		return TypeI32, nil
	case modbusmap.TypeF32:
		return TypeF32, nil
	case modbusmap.TypeU64:
		return TypeU64, nil
	case modbusmap.TypeI64:
		return TypeI64, nil
	case modbusmap.TypeF64:
		return TypeF64, nil
	case modbusmap.TypeBIN:
		return TypeBIN, nil
	default:
		return 0, fmt.Errorf("cannot encode a write for type %s", e.Type)
	}
}

// wordOrderForEntry combines e's WordOrder and ByteSwap into decode.go's
// packed WordOrder, matching format.go's orderedBytes bit for bit: LowFirst
// reverses register order, ByteSwap swaps each register's two bytes. Kept in
// step with orderedBytes deliberately (see that function's comment on why
// format.go and decode.go's word-order logic are independent for now) so
// InverseEncode packs words in exactly the order FormatEntry decodes them.
func wordOrderForEntry(e modbusmap.Entry) WordOrder {
	var order WordOrder
	if e.WordOrder == modbusmap.LowFirst {
		order |= LowFirst
	}
	if e.ByteSwap {
		order |= HighFirstSwap
	}
	return order
}

// resolvedScale returns the multiplier and offset InverseEncode should use
// for a non-enum e: e.Multiplier/e.Offset normally, or 10^SF in place of the
// multiplier when e.ScaleRegister is set, matching FormatEntry's
// formatScaled. Called only after scaledRawValue has already validated sf,
// so the ScaleRegister/sf-nil case never reaches here.
func resolvedScale(e modbusmap.Entry, sf *float64) (mult, offset float64) {
	mult = e.Multiplier
	if e.ScaleRegister != "" && sf != nil {
		mult = math.Pow(10, *sf)
	}
	return mult, e.Offset
}

// scaledRawValue parses text as e's engineering value and inverts ADR 0001's
// formula to the typed raw value: raw = (value - offset) / multiplier, or
// / 10^SF in place of the multiplier when e.ScaleRegister is set. It refuses
// a scale_register entry when sf is nil (its SF has not been resolved) and
// an entry whose resolved multiplier is zero (nothing to invert).
func scaledRawValue(e modbusmap.Entry, text string, sf *float64) (float64, error) {
	v, err := strconv.ParseFloat(text, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("%q is not a number", text)
	}
	if e.ScaleRegister != "" && sf == nil {
		return 0, fmt.Errorf("%s's scale factor has not been read yet", entryLabel(e))
	}
	mult, offset := resolvedScale(e, sf)
	if mult == 0 {
		return 0, fmt.Errorf("%s has a zero multiplier and cannot be inverted", entryLabel(e))
	}
	return (v - offset) / mult, nil
}

// enumRawValue resolves text against e.Enum's labels: an exact match first,
// then a case-insensitive one, then a bare number (US-34 offers the labels
// in a dropdown, but a raw value the enum has no label for is still valid —
// FormatEntry renders it "N ?", the same as a value read off the wire).
func enumRawValue(e modbusmap.Entry, text string) (float64, error) {
	for v, label := range e.Enum.Labels {
		if label == text {
			return float64(v), nil
		}
	}
	for v, label := range e.Enum.Labels {
		if strings.EqualFold(label, text) {
			return float64(v), nil
		}
	}
	if n, err := parseInteger(text); err == nil && n >= 0 {
		return float64(n), nil
	}
	return 0, fmt.Errorf("%q is not one of this entry's enum labels or a raw number", text)
}

// registerBounds returns dt's raw value range: the same bounds Encode
// enforces internally, duplicated here (rather than exported from decode.go)
// because InverseEncode needs them a step earlier, to translate a
// range violation into engineering units before Encode ever sees the value.
func registerBounds(dt DataType) (lo, hi float64) {
	switch dt {
	case TypeU16, TypeBIN:
		return 0, math.MaxUint16
	case TypeI16:
		return math.MinInt16, math.MaxInt16
	case TypeU32:
		return 0, math.MaxUint32
	case TypeI32:
		return math.MinInt32, math.MaxInt32
	case TypeU64:
		return 0, math.MaxUint64
	case TypeI64:
		return math.MinInt64, math.MaxInt64
	case TypeF32:
		return -math.MaxFloat32, math.MaxFloat32
	default: // TypeF64
		return -math.MaxFloat64, math.MaxFloat64
	}
}

// roundAndCheckRange rounds raw to dt's precision — half away from zero for
// every integer type (math.Round's own rule), unchanged for F32/F64 so a
// write keeps full floating-point precision — then checks it against dt's
// range. Out of range, the error names the range in engineering units
// (US-31): registerBounds' raw lo/hi run back through the same
// multiplier/offset the caller inverted, so the message matches what a
// person typed rather than the register's raw limits. text is the original
// input, reused verbatim in the message instead of re-deriving it from raw
// (which can carry float rounding noise raw*mult+offset does not exactly
// undo). It returns rawTyped and rawText — rawTyped formatted for Encode.
func roundAndCheckRange(dt DataType, raw, mult, offset float64, text, unit string) (rawTyped float64, rawText string, err error) {
	isFloat := dt == TypeF32 || dt == TypeF64
	rounded := raw
	if !isFloat {
		rounded = math.Round(raw)
	}

	lo, hi := registerBounds(dt)
	if rounded < lo || rounded > hi {
		engLo, engHi := lo*mult+offset, hi*mult+offset
		if engLo > engHi {
			engLo, engHi = engHi, engLo
		}
		suffix := ""
		if unit != "" {
			suffix = " " + unit
		}
		return 0, "", fmt.Errorf("%s is outside the range %s..%s%s", text, formatG(engLo), formatG(engHi), suffix)
	}

	if isFloat {
		return rounded, strconv.FormatFloat(rounded, 'g', -1, 64), nil
	}
	return rounded, strconv.FormatFloat(rounded, 'f', -1, 64), nil
}

// formatG renders v with no trailing zeros or unnecessary precision, the
// form an engineering-unit range reads best in ("0..6553.5", not
// "0..6.5535e+03" or "0..6553.500000").
func formatG(v float64) string {
	return strconv.FormatFloat(v, 'g', -1, 64)
}
