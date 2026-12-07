package mbtest

// Pure register encoding for the fixture device. Split out from fixture.go
// because it has no state and no dependency on the modbus server types, so
// it can be table-tested on its own.

import "math"

// WordOrder is how a multi-register value is split across registers, using
// the ABCD/CDAB/BADC/DCBA vocabulary from modbustui's CONTEXT.md: the four
// letters are the value's bytes from most to least significant; each pair of
// letters is one register. ABCD is high word first with no byte swap, CDAB
// is low word first with no byte swap, BADC is high word first with each
// register's bytes swapped, and DCBA is low word first with both swaps
// (full little-endian).
type WordOrder int

const (
	// OrderABCD puts the high word first, bytes in their natural order.
	OrderABCD WordOrder = iota
	// OrderCDAB puts the low word first, bytes in their natural order.
	OrderCDAB
	// OrderBADC puts the high word first with each register's two bytes swapped.
	OrderBADC
	// OrderDCBA puts the low word first with each register's two bytes swapped
	// (equivalent to reading the value little-endian throughout).
	OrderDCBA
)

// encodeF32 packs f into two registers in the given word order.
func encodeF32(f float32, order WordOrder) []uint16 {
	bits := math.Float32bits(f)
	a := byte(bits >> 24)
	b := byte(bits >> 16)
	c := byte(bits >> 8)
	d := byte(bits)
	switch order {
	case OrderCDAB:
		return []uint16{wordOf(c, d), wordOf(a, b)}
	case OrderBADC:
		return []uint16{wordOf(b, a), wordOf(d, c)}
	case OrderDCBA:
		return []uint16{wordOf(d, c), wordOf(b, a)}
	default: // OrderABCD
		return []uint16{wordOf(a, b), wordOf(c, d)}
	}
}

// wordOf packs two bytes into one register, high byte first.
func wordOf(hi, lo byte) uint16 {
	return uint16(hi)<<8 | uint16(lo)
}

// int16ToUint16 reinterprets v's two's-complement bit pattern as a register
// word. A direct uint16(int16(-1)) conversion of a *constant* negative value
// is a compile error in Go (constant overflow), even though the same
// conversion is well-defined at runtime; routing negative fixture constants
// through this function sidesteps that.
func int16ToUint16(v int16) uint16 {
	return uint16(v)
}

// encodeU64 packs v into four registers, most significant word first, with
// no byte swap within each register. The fixture has no documented need for
// the other three word orders on its 64-bit registers, so only this one is
// implemented; add the others here if a future fixture entry needs them.
func encodeU64(v uint64) []uint16 {
	return []uint16{
		uint16(v >> 48),
		uint16(v >> 32),
		uint16(v >> 16),
		uint16(v),
	}
}

// encodeF64 packs f the same way as encodeU64, via its IEEE-754 bit pattern.
func encodeF64(f float64) []uint16 {
	return encodeU64(math.Float64bits(f))
}

// encodeU32 packs v into two registers, high word first, no byte swap. Used
// for the fixture's input registers, which document only this order.
func encodeU32(v uint32) []uint16 {
	return []uint16{uint16(v >> 16), uint16(v)}
}

// stringToRegisters packs s into n registers, two bytes (big-endian) per
// register, zero-padding s if it is shorter than 2*n bytes and truncating if
// longer.
func stringToRegisters(s string, n int) []uint16 {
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
		words[i] = wordOf(hi, lo)
	}
	return words
}
