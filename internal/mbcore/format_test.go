package mbcore

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"ModbusExplorer/internal/modbusmap"
)

// packWords builds the register words a STRING entry would read for s: two
// ASCII bytes per register, high byte first. It is the test's own encoder,
// independent of decodeASCII, so the test proves decode against a known
// encoding rather than against itself.
func packWords(s string, n int) []uint16 {
	b := []byte(s)
	words := make([]uint16, n)
	for i := range n {
		var hi, lo byte
		if 2*i < len(b) {
			hi = b[2*i]
		}
		if 2*i+1 < len(b) {
			lo = b[2*i+1]
		}
		words[i] = uint16(hi)<<8 | uint16(lo)
	}
	return words
}

// int16Word reinterprets v's two's-complement bit pattern as a register
// word. A direct uint16(int16(v)) conversion of a *constant* negative value
// is a compile-time overflow error in Go even though the same conversion is
// well-defined at runtime; routing negative fixtures through a real
// parameter sidesteps that (mirrors internal/mbtest's int16ToUint16).
func int16Word(v int16) uint16 { return uint16(v) }

func TestEngFormat(t *testing.T) {
	alarmsBitfield := &modbusmap.BitfieldDef{
		Name:   "alarms_1",
		Labels: map[int]string{0: "OverTemp", 3: "DoorOpen"},
	}
	invStateEnum := &modbusmap.EnumDef{
		Name:   "inv_state_enum",
		Labels: map[uint64]string{0: "Off", 1: "Standby", 2: "Running", 3: "Fault", 4: "Derated"},
	}
	onOffEnum := &modbusmap.EnumDef{
		Name:   "on_off",
		Labels: map[uint64]string{0: "OFF", 1: "ON"},
	}

	tests := []struct {
		name  string
		entry modbusmap.Entry
		words []uint16
		sf    *float64
		want  string
	}{
		{
			name:  "scaled with unit",
			entry: modbusmap.Entry{Kind: modbusmap.KindHR, Type: modbusmap.TypeU16, Multiplier: 0.1, Unit: "V"},
			words: []uint16{2305},
			want:  "230.5 V",
		},
		{
			name:  "enum known value",
			entry: modbusmap.Entry{Kind: modbusmap.KindHR, Type: modbusmap.TypeU16, Enum: invStateEnum},
			words: []uint16{3},
			want:  "3 Fault",
		},
		{
			name:  "enum unknown value",
			entry: modbusmap.Entry{Kind: modbusmap.KindHR, Type: modbusmap.TypeU16, Enum: invStateEnum},
			words: []uint16{7},
			want:  "7 ?",
		},
		{
			name:  "bitfield set bits",
			entry: modbusmap.Entry{Kind: modbusmap.KindHR, Type: modbusmap.TypeU16, Bitfield: alarmsBitfield},
			words: []uint16{0b1001}, // bit 0 (OverTemp) and bit 3 (DoorOpen)
			want:  "OverTemp, DoorOpen",
		},
		{
			name:  "bitfield no bits set",
			entry: modbusmap.Entry{Kind: modbusmap.KindHR, Type: modbusmap.TypeU16, Bitfield: alarmsBitfield},
			words: []uint16{0},
			want:  "—",
		},
		{
			name:  "string fixture",
			entry: modbusmap.Entry{Kind: modbusmap.KindHR, Type: modbusmap.TypeSTRING, Length: 8},
			words: packWords("MBSERVER-FIXTURE", 8),
			want:  "MBSERVER-FIXTURE",
		},
		{
			name:  "offset-only entry",
			entry: modbusmap.Entry{Kind: modbusmap.KindHR, Type: modbusmap.TypeU16, Multiplier: 1, Offset: -500},
			words: []uint16{520},
			want:  "20",
		},
		{
			name:  "I16 negative with multiplier",
			entry: modbusmap.Entry{Kind: modbusmap.KindHR, Type: modbusmap.TypeI16, Multiplier: 0.1, Unit: "A"},
			words: []uint16{int16Word(-123)},
			want:  "-12.3 A",
		},
		{
			name:  "co/di entry with a 0/1 enum",
			entry: modbusmap.Entry{Kind: modbusmap.KindDI, Enum: onOffEnum},
			words: []uint16{1},
			want:  "1 ON",
		},
		{
			name:  "pending scale-factor read renders ?",
			entry: modbusmap.Entry{Kind: modbusmap.KindHR, Type: modbusmap.TypeI16, ScaleRegister: "power_sf"},
			words: []uint16{1234},
			sf:    nil,
			want:  "?",
		},
		{
			name:  "resolved scale-factor scales by 10^SF",
			entry: modbusmap.Entry{Kind: modbusmap.KindHR, Type: modbusmap.TypeI16, ScaleRegister: "power_sf"},
			words: []uint16{1234},
			sf:    float64Ptr(-1),
			want:  "123.4",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := FormatEntry(tt.entry, tt.words, tt.sf)
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestEngFormatByteOrders locks FormatEntry's word-order and byte-swap
// decode against internal/mbtest's encoder for the same four orders the
// fixture device uses (HR 1-2 ABCD, 4-5 CDAB, 48-49 BADC, 50-51 DCBA), so a
// future change to orderedBytes cannot silently disagree with the fixture.
func TestEngFormatByteOrders(t *testing.T) {
	tests := []struct {
		name      string
		wordOrder modbusmap.WordOrder
		byteSwap  bool
		words     []uint16
	}{
		{"ABCD", modbusmap.HighFirst, false, []uint16{0x4148, 0x0000}},
		{"CDAB", modbusmap.LowFirst, false, []uint16{0x0000, 0x4148}},
		{"BADC", modbusmap.HighFirst, true, []uint16{0x4841, 0x0000}},
		{"DCBA", modbusmap.LowFirst, true, []uint16{0x0000, 0x4841}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			entry := modbusmap.Entry{
				Kind: modbusmap.KindHR, Type: modbusmap.TypeF32,
				WordOrder: tt.wordOrder, ByteSwap: tt.byteSwap, Multiplier: 1,
			}
			got := FormatEntry(entry, tt.words, nil)
			assert.Equal(t, "12.5", got)
		})
	}
}

func TestDecodeASCII(t *testing.T) {
	tests := []struct {
		name     string
		words    []uint16
		byteSwap bool
		want     string
	}{
		{
			name:  "trailing NULs dropped",
			words: []uint16{uint16('H')<<8 | uint16('I'), 0x0000},
			want:  "HI",
		},
		{
			name:  "non-printable becomes a dot",
			words: []uint16{uint16('A')<<8 | 0x01, uint16(0x7F)<<8 | uint16('Z')},
			want:  "A..Z",
		},
		{
			name:     "byte swap flips each register's pair",
			words:    []uint16{uint16('I')<<8 | uint16('H')},
			byteSwap: true,
			want:     "HI",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, decodeASCII(tt.words, tt.byteSwap))
		})
	}
}

func float64Ptr(v float64) *float64 { return &v }
