package mbcore

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"ModbusExplorer/internal/modbusmap"
)

// TestInverseEncode locks InverseEncode against the I7.1 acceptance
// criteria: rounding, range checks reported in engineering units, enum
// label lookup, offset entries, the SF formula and the refusal set.
func TestInverseEncode(t *testing.T) {
	invStateEnum := &modbusmap.EnumDef{
		Name:   "inv_state_enum",
		Labels: map[uint64]string{0: "Off", 1: "Standby", 2: "Running", 3: "Fault"},
	}
	alarmsBitfield := &modbusmap.BitfieldDef{
		Name:   "alarms_1",
		Labels: map[int]string{0: "OverTemp"},
	}

	tests := []struct {
		name       string
		entry      modbusmap.Entry
		text       string
		sf         *float64
		wantWords  []uint16
		wantRaw    float64
		wantBack   string
		wantErrSub string // empty means no error expected
	}{
		{
			name:      "scaled write rounds and reads back",
			entry:     modbusmap.Entry{Kind: modbusmap.KindHR, Type: modbusmap.TypeU16, Access: modbusmap.AccessRW, Multiplier: 0.1},
			text:      "12.34",
			wantWords: []uint16{0x007B},
			wantRaw:   123,
			wantBack:  "12.3",
		},
		{
			name:      "negative half rounds away from zero",
			entry:     modbusmap.Entry{Kind: modbusmap.KindHR, Type: modbusmap.TypeI16, Access: modbusmap.AccessRW, Multiplier: 0.1},
			text:      "-0.05",
			wantWords: []uint16{int16Word(-1)},
			wantRaw:   -1,
			wantBack:  "-0.1",
		},
		{
			name:       "out of range names the range in engineering units",
			entry:      modbusmap.Entry{Kind: modbusmap.KindHR, Type: modbusmap.TypeU16, Access: modbusmap.AccessRW, Multiplier: 0.1},
			text:       "6553.6",
			wantErrSub: "0..6553.5",
		},
		{
			name:      "SF -2 inverts through 10^SF",
			entry:     modbusmap.Entry{Kind: modbusmap.KindHR, Type: modbusmap.TypeI16, Access: modbusmap.AccessRW, ScaleRegister: "power_sf"},
			text:      "1.234",
			sf:        float64Ptr(-2),
			wantWords: []uint16{123},
			wantRaw:   123,
			wantBack:  "1.23",
		},
		{
			name:      "enum label resolves to its raw value",
			entry:     modbusmap.Entry{Kind: modbusmap.KindHR, Type: modbusmap.TypeU16, Access: modbusmap.AccessRW, Enum: invStateEnum},
			text:      "Running",
			wantWords: []uint16{2},
			wantRaw:   2,
			wantBack:  "2 Running",
		},
		{
			name:      "enum accepts a raw number with no label",
			entry:     modbusmap.Entry{Kind: modbusmap.KindHR, Type: modbusmap.TypeU16, Access: modbusmap.AccessRW, Enum: invStateEnum},
			text:      "7",
			wantWords: []uint16{7},
			wantRaw:   7,
			wantBack:  "7 ?",
		},
		{
			name:       "unknown enum label is refused",
			entry:      modbusmap.Entry{Kind: modbusmap.KindHR, Type: modbusmap.TypeU16, Access: modbusmap.AccessRW, Enum: invStateEnum},
			text:       "Sleeping",
			wantErrSub: "not one of this entry's enum labels",
		},
		{
			name:      "offset entry inverts correctly",
			entry:     modbusmap.Entry{Kind: modbusmap.KindHR, Type: modbusmap.TypeU16, Access: modbusmap.AccessRW, Multiplier: 1, Offset: -500},
			text:      "20",
			wantWords: []uint16{520},
			wantRaw:   520,
			wantBack:  "20",
		},
		{
			name:      "F32 keeps full precision, not rounded to an integer",
			entry:     modbusmap.Entry{Kind: modbusmap.KindHR, Type: modbusmap.TypeF32, Access: modbusmap.AccessRW, Multiplier: 1},
			text:      "3.14159",
			wantWords: []uint16{0x4049, 0x0FD0},
			wantRaw:   3.14159,
			wantBack:  "3.14159", // float32(3.14159) round-trips through formatScaled's 6-sig-fig display unchanged
		},
		{
			name:       "access: r is refused as read-only in the Map",
			entry:      modbusmap.Entry{Kind: modbusmap.KindHR, Type: modbusmap.TypeU16, Access: modbusmap.AccessR},
			text:       "1",
			wantErrSub: "read-only",
		},
		{
			name:       "bitfield writes are refused",
			entry:      modbusmap.Entry{Kind: modbusmap.KindHR, Type: modbusmap.TypeU16, Access: modbusmap.AccessRW, Bitfield: alarmsBitfield},
			text:       "1",
			wantErrSub: "bitfield writes are not supported yet",
		},
		{
			name:       "STRING writes are refused",
			entry:      modbusmap.Entry{Kind: modbusmap.KindHR, Type: modbusmap.TypeSTRING, Access: modbusmap.AccessRW, Length: 4},
			text:       "hello",
			wantErrSub: "STRING writes are not supported yet",
		},
		{
			name:       "input register kind is refused",
			entry:      modbusmap.Entry{Kind: modbusmap.KindIR, Type: modbusmap.TypeU16},
			text:       "1",
			wantErrSub: "cannot be written",
		},
		{
			name:       "discrete input kind is refused",
			entry:      modbusmap.Entry{Kind: modbusmap.KindDI},
			text:       "1",
			wantErrSub: "cannot be written",
		},
		{
			name:       "unresolved scale factor is refused",
			entry:      modbusmap.Entry{Kind: modbusmap.KindHR, Type: modbusmap.TypeI16, Access: modbusmap.AccessRW, ScaleRegister: "power_sf"},
			text:       "1.234",
			sf:         nil,
			wantErrSub: "scale factor",
		},
		{
			name:       "unparsable text is refused",
			entry:      modbusmap.Entry{Kind: modbusmap.KindHR, Type: modbusmap.TypeU16, Access: modbusmap.AccessRW, Multiplier: 1},
			text:       "not-a-number",
			wantErrSub: "not a number",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			words, raw, back, err := InverseEncode(tt.entry, tt.text, tt.sf)
			if tt.wantErrSub != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErrSub)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantWords, words)
			assert.Equal(t, tt.wantRaw, raw)
			assert.Equal(t, tt.wantBack, back)
		})
	}
}

// TestInverseEncodeRoundTrip is the property test the ticket calls for:
// encode an engineering value, then feed the resulting words straight back
// through FormatEntry, for every numeric type and all four word orders. A
// Multiplier of 1 and Offset of 0 make the engineering value equal the raw
// value exactly, so the read-back text should reproduce the input with no
// rounding for every type but the two floats keeping extra decimals through
// formatScaled's six-significant-figure display — chosen to sidestep that
// rather than duplicate formatScaled's rounding rule in the test.
//
// Each case is also decoded independently through decode.go's numeric(),
// rather than only round-tripping through FormatEntry, so a word-order bug
// that happened to cancel out between InverseEncode and FormatEntry (both
// call wordOrderForEntry/orderedBytes, but they are separate implementations
// per format.go's own module comment) would still be caught.
func TestInverseEncodeRoundTrip(t *testing.T) {
	orders := []struct {
		name      string
		wordOrder modbusmap.WordOrder
		byteSwap  bool
		local     WordOrder
	}{
		{"ABCD", modbusmap.HighFirst, false, HighFirst},
		{"CDAB", modbusmap.LowFirst, false, LowFirst},
		{"BADC", modbusmap.HighFirst, true, HighFirstSwap},
		{"DCBA", modbusmap.LowFirst, true, LowFirstSwap},
	}

	types := []struct {
		typ   modbusmap.Type
		dt    DataType
		text  string
		value float64
	}{
		{modbusmap.TypeU16, TypeU16, "12345", 12345},
		{modbusmap.TypeI16, TypeI16, "-12345", -12345},
		{modbusmap.TypeU32, TypeU32, "123456", 123456},
		{modbusmap.TypeI32, TypeI32, "-123456", -123456},
		{modbusmap.TypeU64, TypeU64, "123456789", 123456789},
		{modbusmap.TypeI64, TypeI64, "-123456789", -123456789},
		{modbusmap.TypeF32, TypeF32, "12.5", 12.5},
		{modbusmap.TypeF64, TypeF64, "12.5", 12.5},
	}

	for _, o := range orders {
		for _, tc := range types {
			t.Run(o.name+"/"+string(tc.typ), func(t *testing.T) {
				entry := modbusmap.Entry{
					Kind: modbusmap.KindHR, Type: tc.typ, Access: modbusmap.AccessRW,
					Multiplier: 1, WordOrder: o.wordOrder, ByteSwap: o.byteSwap,
				}
				words, raw, back, err := InverseEncode(entry, tc.text, nil)
				require.NoError(t, err)
				assert.Equal(t, tc.value, raw)

				// FormatEntry must give the value back.
				assert.Equal(t, back, FormatEntry(entry, words, nil))
				wantBack := formatDisplay(tc.typ, tc.value)
				assert.Equal(t, wantBack, back)

				// Independent cross-check through decode.go's own decoder, for
				// every type and order including a 1-register type under a
				// byte-swapped order: numeric()/FormatValue() now apply the
				// swap bit at every register width (see combineWords), so this
				// no longer needs to skip that case the way it once did.
				gotRaw, ok := numeric(tc.dt, words, o.local)
				require.True(t, ok)
				assert.Equal(t, tc.value, gotRaw)
			})
		}
	}
}

// formatG6 mirrors formatScaled's own precision (six significant figures)
// so the round-trip test's expectation is derived the same way FormatEntry
// derives it, rather than assuming a plain decimal always matches.
// formatDisplay mirrors formatScaledValue's rule for this table's entries
// (multiplier 1, no offset), independently of the production helper: an
// integer register shows every digit, a float register keeps six significant
// figures because the multiplier says nothing about its resolution.
func formatDisplay(t modbusmap.Type, v float64) string {
	switch t {
	case modbusmap.TypeF32, modbusmap.TypeF64:
		return strconv.FormatFloat(v, 'g', 6, 64)
	}
	return strconv.FormatFloat(v, 'f', 0, 64)
}
