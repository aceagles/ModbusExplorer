package mbcore

import (
	"fmt"
	"math"
	"testing"

	"ModbusExplorer/internal/modbusmap"

	"github.com/stretchr/testify/require"
)

// swapWord independently swaps a register's two bytes, for building BADC/DCBA
// test fixtures without going through the swapBytes helper under test.
func swapWord(w uint16) uint16 { return w>>8 | w<<8 }

func TestFormatValueEachTypeAllOrders(t *testing.T) {
	f32 := math.Float32bits(12.5) // 0x41480000
	i32 := uint32(0xFFFFFFFE)     // -2
	u32 := uint32(0x00012345)     // 74565
	hi := func(v uint32) uint16 { return uint16(v >> 16) }
	lo := func(v uint32) uint16 { return uint16(v) }

	cases := []struct {
		name  string
		t     DataType
		words []uint16
		order WordOrder
		want  string
	}{
		{"U16", TypeU16, []uint16{0xFFFF}, HighFirst, "65535"},
		{"I16 negative", TypeI16, []uint16{0xFF85}, HighFirst, "-123"},
		{"I16 positive", TypeI16, []uint16{0x7FFF}, HighFirst, "32767"},
		{"BIN", TypeBIN, []uint16{0xA5F0}, HighFirst, "1010 0101 1111 0000"},
		{"U32 ABCD", TypeU32, []uint16{hi(u32), lo(u32)}, HighFirst, "74565"},
		{"U32 CDAB", TypeU32, []uint16{lo(u32), hi(u32)}, LowFirst, "74565"},
		{"U32 ABCD read as CDAB", TypeU32, []uint16{hi(u32), lo(u32)}, LowFirst, "591724545"},
		{"U32 BADC", TypeU32, []uint16{swapWord(hi(u32)), swapWord(lo(u32))}, HighFirstSwap, "74565"},
		{"U32 DCBA", TypeU32, []uint16{swapWord(lo(u32)), swapWord(hi(u32))}, LowFirstSwap, "74565"},
		{"I32 ABCD", TypeI32, []uint16{hi(i32), lo(i32)}, HighFirst, "-2"},
		{"I32 CDAB", TypeI32, []uint16{lo(i32), hi(i32)}, LowFirst, "-2"},
		{"I32 BADC", TypeI32, []uint16{swapWord(hi(i32)), swapWord(lo(i32))}, HighFirstSwap, "-2"},
		{"I32 DCBA", TypeI32, []uint16{swapWord(lo(i32)), swapWord(hi(i32))}, LowFirstSwap, "-2"},
		{"F32 ABCD", TypeF32, []uint16{hi(f32), lo(f32)}, HighFirst, "12.500"},
		{"F32 CDAB", TypeF32, []uint16{lo(f32), hi(f32)}, LowFirst, "12.500"},
		{"F32 BADC", TypeF32, []uint16{swapWord(hi(f32)), swapWord(lo(f32))}, HighFirstSwap, "12.500"},
		{"F32 DCBA", TypeF32, []uint16{swapWord(lo(f32)), swapWord(hi(f32))}, LowFirstSwap, "12.500"},
	}
	for _, c := range cases {
		if got := FormatValue(c.t, c.words, c.order); got != c.want {
			t.Errorf("%s: FormatValue(%v) = %q, want %q", c.name, c.words, got, c.want)
		}
	}
}

// words64 splits v into four registers, most significant word first, no
// byte swap (HighFirst/ABCD) — the base layout the order-combo helpers below
// transform for the other three orders.
func words64(v uint64) []uint16 {
	return []uint16{uint16(v >> 48), uint16(v >> 32), uint16(v >> 16), uint16(v)}
}

// reverseWords reverses whole-register order, the four-register analogue of
// combine's word-order swap (w0,w1 → w1,w0) that WordOrder.lowFirst applies.
func reverseWords(w []uint16) []uint16 {
	return []uint16{w[3], w[2], w[1], w[0]}
}

// swapEachWord applies swapWord to every register, the four-register
// analogue of the byte-swap bit.
func swapEachWord(w []uint16) []uint16 {
	out := make([]uint16, len(w))
	for i, x := range w {
		out[i] = swapWord(x)
	}
	return out
}

// TestFormatValue64 decodes U64 max, I64 -1 and F64 pi in all four combined
// word/byte orders, the 64-bit half of I3.2's acceptance check (byte swap
// and word order already proved correct for 32-bit types above).
func TestFormatValue64(t *testing.T) {
	cases := []struct {
		name string
		typ  DataType
		v    uint64
		want string
	}{
		{"U64 max", TypeU64, math.MaxUint64, "18446744073709551615"},
		// -1's two's-complement bit pattern is all ones, same as MaxUint64;
		// uint64(int64(-1)) would be a disallowed constant conversion (Go
		// requires exact representability for constants, even though the
		// runtime conversion wraps fine — see mbtest/encode.go's
		// int16ToUint16 for the same pitfall).
		{"I64 -1", TypeI64, math.MaxUint64, "-1"},
		{"F64 pi", TypeF64, math.Float64bits(math.Pi), "3.14159265"},
	}
	for _, c := range cases {
		abcd := words64(c.v)
		orders := []struct {
			order WordOrder
			words []uint16
		}{
			{HighFirst, abcd},
			{LowFirst, reverseWords(abcd)},
			{HighFirstSwap, swapEachWord(abcd)},
			{LowFirstSwap, swapEachWord(reverseWords(abcd))},
		}
		for _, o := range orders {
			if got := FormatValue(c.typ, o.words, o.order); got != c.want {
				t.Errorf("%s %s: FormatValue(%v) = %q, want %q", c.name, o.order, o.words, got, c.want)
			}
		}
	}
}

// TestSetType64 checks the acceptance criterion "SetType swallows three
// rows and refuses at qty-3": a 64-bit type at offset i must swallow i+1,
// i+2, i+3, and is refused once fewer than four registers remain.
func TestSetType64(t *testing.T) {
	types := map[int]DataType{}
	n := 8

	if err := SetType(types, n, 0, TypeU64); err != nil {
		t.Fatalf("U64 at 0: %v", err)
	}
	if got, want := layoutOf(types, n), []string{"U64@0", "U16@4", "U16@5", "U16@6", "U16@7"}; !equal(got, want) {
		t.Fatalf("U64 at 0: %v, want %v", got, want)
	}

	// Only 3 registers remain at qty-3 (offset 5 of 8): refused.
	if err := SetType(types, n, n-3, TypeI64); err == nil {
		t.Fatal("I64 with 3 registers left (qty-3) was accepted")
	}
	// Exactly 4 remain at qty-4 (offset 4): fits.
	if err := SetType(types, n, n-4, TypeF64); err != nil {
		t.Fatalf("F64 with exactly 4 registers left (qty-4): %v", err)
	}
	if got, want := layoutOf(types, n), []string{"U64@0", "F64@4"}; !equal(got, want) {
		t.Fatalf("U64 then F64: %v, want %v", got, want)
	}

	// Switching back to U16 re-exposes all three swallowed registers.
	if err := SetType(types, n, 4, TypeU16); err != nil {
		t.Fatalf("back to U16: %v", err)
	}
	if got, want := layoutOf(types, n), []string{"U64@0", "U16@4", "U16@5", "U16@6", "U16@7"}; !equal(got, want) {
		t.Fatalf("back to U16: %v, want %v", got, want)
	}
}

func TestFormatF32(t *testing.T) {
	cases := map[float32]string{
		0:          "0.000",
		0.5:        "0.5000",
		-0.25:      "-0.2500",
		0.00012345: "0.0001234", // float32 0.00012345 is 1.23449997e-4
		3:          "3",
		-7:         "-7",
		100.0004:   "100",
		12.56:      "12.560",
		-2.5:       "-2.500", // the GUI printed "-3" here
	}
	for in, want := range cases {
		if got := FormatF32(in); got != want {
			t.Errorf("FormatF32(%v) = %q, want %q", in, got, want)
		}
	}
	if got := FormatF32(float32(math.Inf(1))); got != "+Inf" {
		t.Errorf("FormatF32(+Inf) = %q", got)
	}
}

func layoutOf(types map[int]DataType, n int) []string {
	var out []string
	for _, r := range Layout(types, n) {
		out = append(out, r.Type.String()+"@"+string(rune('0'+r.Index)))
	}
	return out
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestSpanningWalk(t *testing.T) {
	types := map[int]DataType{}
	n := 4

	if err := SetType(types, n, 1, TypeF32); err != nil {
		t.Fatal(err)
	}
	if got, want := layoutOf(types, n), []string{"U16@0", "F32@1", "U16@3"}; !equal(got, want) {
		t.Fatalf("F32 at 1: %v, want %v", got, want)
	}

	// A 32-bit type on the last register is refused, and the map is untouched.
	if err := SetType(types, n, 3, TypeI32); err == nil {
		t.Fatal("32-bit type on the last register was accepted")
	}
	if got, want := layoutOf(types, n), []string{"U16@0", "F32@1", "U16@3"}; !equal(got, want) {
		t.Fatalf("after refused set: %v, want %v", got, want)
	}

	// Choosing a 32-bit type swallows a type recorded on the next register.
	types = map[int]DataType{1: TypeI16}
	if err := SetType(types, n, 0, TypeU32); err != nil {
		t.Fatal(err)
	}
	if _, ok := types[1]; ok {
		t.Fatal("type at the swallowed register survived")
	}
	if got, want := layoutOf(types, n), []string{"U32@0", "U16@2", "U16@3"}; !equal(got, want) {
		t.Fatalf("U32 at 0: %v, want %v", got, want)
	}

	// Changing back to 16-bit re-exposes the next register as its own row.
	if err := SetType(types, n, 0, TypeI16); err != nil {
		t.Fatal(err)
	}
	if got, want := layoutOf(types, n), []string{"I16@0", "U16@1", "U16@2", "U16@3"}; !equal(got, want) {
		t.Fatalf("back to I16: %v, want %v", got, want)
	}

	// Adjacent 32-bit rows tile without overlap.
	types = map[int]DataType{0: TypeF32, 2: TypeI32}
	if got, want := layoutOf(types, n), []string{"F32@0", "I32@2"}; !equal(got, want) {
		t.Fatalf("two wide rows: %v, want %v", got, want)
	}

	// Shrinking the quantity under a 32-bit row shows it as U16 but keeps the
	// map entry, so growing the quantity brings it back.
	types = map[int]DataType{2: TypeF32}
	if got, want := layoutOf(types, 3), []string{"U16@0", "U16@1", "U16@2"}; !equal(got, want) {
		t.Fatalf("qty 3: %v, want %v", got, want)
	}
	if got, want := layoutOf(types, 4), []string{"U16@0", "U16@1", "F32@2"}; !equal(got, want) {
		t.Fatalf("qty back to 4: %v, want %v", got, want)
	}
}

// TestNextTypeFits checks nextType against the number of registers actually
// available (remaining), generalized from the old wide bool so it can skip
// 64-bit types near the end of a group the same way it always skipped
// 32-bit ones on the last register.
func TestNextTypeFits(t *testing.T) {
	// remaining=1 (last register): only 1-word types fit.
	if got := nextType(TypeI16, 1, 1); got != TypeBIN {
		t.Errorf("I16 → next, remaining=1: %s, want BIN", got)
	}
	if got := nextType(TypeU16, -1, 1); got != TypeBIN {
		t.Errorf("U16 ← back, remaining=1: %s, want BIN", got)
	}
	// remaining=2: 32-bit types fit, 64-bit still doesn't.
	if got := nextType(TypeI16, 1, 2); got != TypeU32 {
		t.Errorf("I16 → next, remaining=2: %s, want U32", got)
	}
	if got := nextType(TypeF32, 1, 2); got != TypeBIN {
		t.Errorf("F32 → next, remaining=2: %s, want BIN (64-bit skipped)", got)
	}
	// remaining=3 (the third-last register of a group): still not enough
	// for a 64-bit type, even though one is next in the cycle after F32.
	if got := nextType(TypeF32, 1, 3); got != TypeBIN {
		t.Errorf("F32 → next, remaining=3: %s, want BIN (64-bit skipped)", got)
	}
	if got := nextType(TypeU32, 1, 3); got != TypeI32 {
		t.Errorf("U32 → next, remaining=3: %s, want I32", got)
	}
	// remaining=4: a 64-bit type now fits.
	if got := nextType(TypeF32, 1, 4); got != TypeU64 {
		t.Errorf("F32 → next, remaining=4: %s, want U64", got)
	}
	if got := nextType(TypeBIN, -1, 4); got != TypeF64 {
		t.Errorf("BIN ← back, remaining=4: %s, want F64", got)
	}
}

func TestDecodeRegistersAddressesAndWords(t *testing.T) {
	rows := DecodeRegisters(100, []uint16{1, 0x4148, 0x0000, 0xFF85}, map[int]DataType{1: TypeF32, 3: TypeI16}, HighFirst)
	if len(rows) != 3 {
		t.Fatalf("got %d rows", len(rows))
	}
	if rows[1].AddrLabel() != "101-102" || rows[1].RawLabel() != "0x4148 0x0000" || rows[1].Value != "12.500" {
		t.Errorf("F32 row = %q %q %q", rows[1].AddrLabel(), rows[1].RawLabel(), rows[1].Value)
	}
	if rows[2].Addr != 103 || rows[2].Value != "-123" {
		t.Errorf("I16 row = %d %q", rows[2].Addr, rows[2].Value)
	}
}

func TestEncodeAllOrders(t *testing.T) {
	cases := []struct {
		t    DataType
		in   string
		want string // FormatValue of the encoded words
	}{
		{TypeU16, "0", "0"},
		{TypeU16, "65535", "65535"},
		{TypeU16, "0x00FF", "255"},
		{TypeU16, "010", "10"}, // decimal, not octal
		{TypeI16, "-32768", "-32768"},
		{TypeI16, "32767", "32767"},
		{TypeI16, "-1", "-1"},
		{TypeU32, "4294967295", "4294967295"},
		{TypeU32, "74565", "74565"},
		{TypeI32, "-2147483648", "-2147483648"},
		{TypeI32, "-2", "-2"},
		{TypeF32, "12.56", "12.560"},
		{TypeF32, "-2.5", "-2.500"},
		{TypeF32, "0.1", "0.1000"},
	}
	for _, order := range []WordOrder{HighFirst, LowFirst, HighFirstSwap, LowFirstSwap} {
		for _, c := range cases {
			words, err := Encode(c.t, c.in, order)
			if err != nil {
				t.Errorf("%s %s %q: %v", order, c.t, c.in, err)
				continue
			}
			if len(words) != c.t.Words() {
				t.Errorf("%s %s %q: %d words", order, c.t, c.in, len(words))
			}
			if got := FormatValue(c.t, words, order); got != c.want {
				t.Errorf("%s %s %q → %v → %q, want %q", order, c.t, c.in, words, got, c.want)
			}
		}
	}
}

// TestEncode64 round-trips U64, I64 and F64 through Encode/FormatValue in
// all four combined orders, and checks the values each type's range refuses.
func TestEncode64(t *testing.T) {
	cases := []struct {
		typ  DataType
		in   string
		want string
	}{
		{TypeU64, "18446744073709551615", "18446744073709551615"},
		{TypeU64, "0", "0"},
		{TypeU64, "0xFFFFFFFFFFFFFFFF", "18446744073709551615"},
		{TypeI64, "-9223372036854775808", "-9223372036854775808"},
		{TypeI64, "9223372036854775807", "9223372036854775807"},
		{TypeI64, "-1", "-1"},
		{TypeF64, "3.14159265358979", "3.14159265"},
		{TypeF64, "-2.5", "-2.50000000"},
	}
	for _, order := range []WordOrder{HighFirst, LowFirst, HighFirstSwap, LowFirstSwap} {
		for _, c := range cases {
			words, err := Encode(c.typ, c.in, order)
			if err != nil {
				t.Errorf("%s %s %q: %v", order, c.typ, c.in, err)
				continue
			}
			if len(words) != 4 {
				t.Errorf("%s %s %q: %d words, want 4", order, c.typ, c.in, len(words))
			}
			if got := FormatValue(c.typ, words, order); got != c.want {
				t.Errorf("%s %s %q → %v → %q, want %q", order, c.typ, c.in, words, got, c.want)
			}
		}
	}

	bad := []struct {
		typ DataType
		in  string
	}{
		{TypeU64, "-1"},
		{TypeU64, "18446744073709551616"},
		{TypeI64, "9223372036854775808"},
		{TypeI64, "-9223372036854775809"},
		{TypeF64, "NaN"},
		{TypeF64, "Inf"},
		{TypeF64, "-Inf"},
	}
	for _, c := range bad {
		if w, err := Encode(c.typ, c.in, HighFirst); err == nil {
			t.Errorf("%s %q accepted as %v", c.typ, c.in, w)
		}
	}

	// Pre-filled edit value writes back to the same words, same as the F32
	// round trip in TestEncodeWordOrderOnTheWire.
	orig, _ := Encode(TypeF64, "3.14159265358979", HighFirst)
	back, _ := Encode(TypeF64, EditValue(TypeF64, orig, HighFirst), HighFirst)
	if !equalWords(orig, back) {
		t.Errorf("F64 EditValue round trip %04X → %04X", orig, back)
	}
}

// equalWords compares two register slices for the EditValue round-trip check.
func equalWords(a, b []uint16) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestEncodeRejectsOutOfRange(t *testing.T) {
	bad := []struct {
		t  DataType
		in string
	}{
		{TypeU16, "65536"},
		{TypeU16, "-1"},
		{TypeI16, "32768"},
		{TypeI16, "-32769"},
		{TypeU32, "4294967296"},
		{TypeU32, "-1"},
		{TypeI32, "2147483648"},
		{TypeI32, "-2147483649"},
		{TypeF32, "1e39"},
		{TypeF32, "NaN"},
		{TypeF32, "Inf"},
		{TypeU16, "1.5"},
		{TypeU16, ""},
		{TypeI16, "abc"},
	}
	for _, c := range bad {
		if w, err := Encode(c.t, c.in, HighFirst); err == nil {
			t.Errorf("%s %q accepted as %v", c.t, c.in, w)
		}
	}
}

// TestFormatValueOneRegisterAllOrders locks the bug fix itself: a
// one-register type's byte-swap bit must flip its decoded value exactly the
// way swapWord predicts, in every one of the four combined orders, while
// word order alone (HighFirst vs LowFirst, neither swapped) changes nothing
// — reversing a one-element register slice is a no-op (see combineWords).
func TestFormatValueOneRegisterAllOrders(t *testing.T) {
	u16 := uint16(0x1234)
	i16 := uint16(0xFF10) // -240, and its swap 0x10FF = 4351
	bin := uint16(0xA5F0)

	cases := []struct {
		name  string
		t     DataType
		word  uint16
		order WordOrder
		want  string
	}{
		{"U16 ABCD", TypeU16, u16, HighFirst, "4660"},
		{"U16 CDAB (word order alone: no-op)", TypeU16, u16, LowFirst, "4660"},
		{"U16 BADC (swapped)", TypeU16, swapWord(u16), HighFirstSwap, "4660"},
		{"U16 DCBA (swapped)", TypeU16, swapWord(u16), LowFirstSwap, "4660"},
		{"I16 ABCD", TypeI16, i16, HighFirst, "-240"},
		{"I16 CDAB (word order alone: no-op)", TypeI16, i16, LowFirst, "-240"},
		{"I16 BADC (swapped)", TypeI16, swapWord(i16), HighFirstSwap, "-240"},
		{"I16 DCBA (swapped)", TypeI16, swapWord(i16), LowFirstSwap, "-240"},
		{"BIN ABCD", TypeBIN, bin, HighFirst, "1010 0101 1111 0000"},
		{"BIN BADC (swapped)", TypeBIN, swapWord(bin), HighFirstSwap, "1010 0101 1111 0000"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := FormatValue(c.t, []uint16{c.word}, c.order)
			require.Equalf(t, c.want, got, "words %04X order %s", c.word, c.order)
		})
	}

	// A word left unswapped under a swapped order must NOT decode to the
	// same value as ABCD — otherwise this test would pass even if the byte
	// swap bit were silently ignored again.
	require.NotEqual(t, "4660", FormatValue(TypeU16, []uint16{u16}, HighFirstSwap),
		"BADC on an unswapped word decoded as if the swap bit were ignored")
}

// TestEncodeOneRegisterAllOrders locks Encode's 1-register path (the write
// side of the same bug) against its exact byte pattern on the wire, in all
// four combined orders — not just that Encode/FormatValue round-trip, which
// would pass even if both sides silently ignored the swap bit together.
func TestEncodeOneRegisterAllOrders(t *testing.T) {
	cases := []struct {
		name string
		t    DataType
		in   string
		want uint16 // exact register word Encode must produce
	}{
		{"U16 ABCD", TypeU16, "4660", 0x1234},
		{"U16 CDAB (word order alone: no-op)", TypeU16, "4660", 0x1234},
		{"U16 BADC (swapped)", TypeU16, "4660", 0x3412},
		{"U16 DCBA (swapped)", TypeU16, "4660", 0x3412},
		{"I16 ABCD", TypeI16, "-240", 0xFF10},
		{"I16 BADC (swapped)", TypeI16, "-240", 0x10FF},
		{"BIN ABCD", TypeBIN, "42480", 0xA5F0},
		{"BIN BADC (swapped)", TypeBIN, "42480", 0xF0A5},
	}
	orderFor := map[string]WordOrder{
		"U16 ABCD": HighFirst, "U16 CDAB (word order alone: no-op)": LowFirst,
		"U16 BADC (swapped)": HighFirstSwap, "U16 DCBA (swapped)": LowFirstSwap,
		"I16 ABCD": HighFirst, "I16 BADC (swapped)": HighFirstSwap,
		"BIN ABCD": HighFirst, "BIN BADC (swapped)": HighFirstSwap,
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			order := orderFor[c.name]
			words, err := Encode(c.t, c.in, order)
			require.NoError(t, err)
			require.Len(t, words, 1)
			require.Equalf(t, c.want, words[0], "Encode(%s, %q, %s)", c.t, c.in, order)

			// Round trip: decoding what was just encoded must reproduce in.
			back := FormatValue(c.t, words, order)
			if c.t == TypeBIN {
				return // BIN's FormatValue renders bits, not the decimal text encoded.
			}
			require.Equal(t, c.in, back)
		})
	}
}

// TestDecodeMatchesFormatEntryOneRegisterAllOrders cross-checks decode.go's
// FormatValue against format.go's FormatEntry for U16 and I16 under all four
// combined orders — the one-register counterpart of
// TestDecodeMatchesFormatEntryFor64Bit, added because BADC/DCBA is exactly
// where the two decoders used to disagree (format.go's orderedBytes always
// applied the byte swap; decode.go's numeric/FormatValue did not).
func TestDecodeMatchesFormatEntryOneRegisterAllOrders(t *testing.T) {
	orders := []struct {
		local    WordOrder
		mapOrder modbusmap.WordOrder
		byteSwap bool
	}{
		{HighFirst, modbusmap.HighFirst, false},
		{LowFirst, modbusmap.LowFirst, false},
		{HighFirstSwap, modbusmap.HighFirst, true},
		{LowFirstSwap, modbusmap.LowFirst, true},
	}
	types := []struct {
		decodeType DataType
		mapType    modbusmap.Type
	}{
		{TypeU16, modbusmap.TypeU16},
		{TypeI16, modbusmap.TypeI16},
	}
	word := uint16(0xAB34)
	for _, typ := range types {
		for _, o := range orders {
			t.Run(fmt.Sprintf("%s/%s", typ.decodeType, o.local), func(t *testing.T) {
				words := []uint16{word}
				want := FormatValue(typ.decodeType, words, o.local)

				e := modbusmap.Entry{Kind: modbusmap.KindHR, Type: typ.mapType, Access: modbusmap.AccessRW, Multiplier: 1, WordOrder: o.mapOrder, ByteSwap: o.byteSwap}
				got := FormatEntry(e, words, nil)
				// FormatEntry appends no unit here (Multiplier 1, no Unit), so
				// its text is exactly the same decimal FormatValue renders.
				require.Equalf(t, want, got, "%s order=%s: decode.go %q, format.go %q", typ.decodeType, o.local, want, got)
			})
		}
	}
}

// TestDecodeMatchesFormatEntryFor64Bit cross-checks decode.go's numeric
// against format.go's numericValue for U64/I64/F64 across all four combined
// orders. The two decoders are deliberately independent (see format.go's
// package doc) until a later cleanup consolidates them; this proves they
// already agree on the same raw words, so that consolidation changes no
// observable behaviour.
func TestDecodeMatchesFormatEntryFor64Bit(t *testing.T) {
	words := []uint16{0x1122, 0x3344, 0x5566, 0x7788}
	orders := []struct {
		order    WordOrder
		mapOrder modbusmap.WordOrder
		byteSwap bool
	}{
		{HighFirst, modbusmap.HighFirst, false},
		{LowFirst, modbusmap.LowFirst, false},
		{HighFirstSwap, modbusmap.HighFirst, true},
		{LowFirstSwap, modbusmap.LowFirst, true},
	}
	types := []struct {
		decodeType DataType
		mapType    modbusmap.Type
	}{
		{TypeU64, modbusmap.TypeU64},
		{TypeI64, modbusmap.TypeI64},
		{TypeF64, modbusmap.TypeF64},
	}
	for _, typ := range types {
		for _, o := range orders {
			want, ok := numeric(typ.decodeType, words, o.order)
			require.Truef(t, ok, "%s: decode.go numeric returned false", typ.decodeType)
			e := modbusmap.Entry{Type: typ.mapType, WordOrder: o.mapOrder, ByteSwap: o.byteSwap}
			got, ok := numericValue(e, words)
			require.Truef(t, ok, "%s: format.go numericValue returned false", typ.decodeType)
			require.Equalf(t, want, got, "%s order=%s: decode.go %v, format.go %v", typ.decodeType, o.order, want, got)
		}
	}
}

func TestParseCoil(t *testing.T) {
	for in, want := range map[string]bool{"1": true, "on": true, "0": false, "OFF": false} {
		got, err := ParseCoil(in)
		if err != nil || got != want {
			t.Errorf("ParseCoil(%q) = %v, %v", in, got, err)
		}
	}
	if _, err := ParseCoil("2"); err == nil {
		t.Error("ParseCoil(2) accepted")
	}
}

func TestAddrMatcher(t *testing.T) {
	rows := DecodeRegisters(100, []uint16{0, 0, 0, 0}, map[int]DataType{1: TypeF32}, HighFirst)
	keep := func(filter string) []string {
		m := NewAddrMatcher(filter)
		var out []string
		for _, r := range rows {
			if m(r) {
				out = append(out, r.AddrLabel())
			}
		}
		return out
	}
	if got := keep("102"); !equal(got, []string{"101-102"}) {
		t.Errorf("102 → %v", got)
	}
	if got := keep("100-101"); !equal(got, []string{"100", "101-102"}) {
		t.Errorf("100-101 → %v", got)
	}
	if got := keep(""); len(got) != 3 {
		t.Errorf("empty filter → %v", got)
	}
}

func TestMappedRowScales(t *testing.T) {
	r := Row{Type: TypeI16, Words: []uint16{0xFF85}}
	if r.Scaled(HighFirst) != "" {
		t.Error("unmapped row produced a scaled value")
	}
	r.Multiplier, r.Offset = 0.1, 1
	if got := r.Scaled(HighFirst); got != "-11.3" {
		t.Errorf("scaled = %q", got)
	}
}
