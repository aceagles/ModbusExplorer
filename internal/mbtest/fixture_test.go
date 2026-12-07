package mbtest

import (
	"bytes"
	"encoding/binary"
	"log"
	"math"
	"sync"
	"testing"
	"time"

	"github.com/simonvetter/modbus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fixtureStart is every test's construction-time instant (c=0 at that
// moment); a fakeClock then moves independently of it to land on a chosen c.
var fixtureStart = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// fakeClock is a controllable time source. FixtureDevice reads its start
// time once, at construction, so advancing a fakeClock afterwards moves the
// counter deterministically without sleeping real time.
type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

// newTestDevice builds a FixtureDevice at fixtureStart (c=0) and immediately
// advances its clock by tick seconds, logging to a buffer the test can
// inspect.
func newTestDevice(tick int64) (*FixtureDevice, *bytes.Buffer) {
	var buf bytes.Buffer
	logger := log.New(&buf, "", 0)
	clock := &fakeClock{t: fixtureStart}
	dev := NewFixtureDevice(logger, clock.now)
	clock.advance(time.Duration(tick) * time.Second)
	return dev, &buf
}

// refF32 computes the expected two registers for f in the given word order,
// independently of encode.go's bit-shift implementation, via encoding/binary.
func refF32(t *testing.T, f float32, order WordOrder) []uint16 {
	t.Helper()
	var buf [4]byte
	binary.BigEndian.PutUint32(buf[:], math.Float32bits(f))
	w0 := binary.BigEndian.Uint16(buf[0:2])
	w1 := binary.BigEndian.Uint16(buf[2:4])
	swap := func(w uint16) uint16 { return w<<8 | w>>8 }
	switch order {
	case OrderABCD:
		return []uint16{w0, w1}
	case OrderCDAB:
		return []uint16{w1, w0}
	case OrderBADC:
		return []uint16{swap(w0), swap(w1)}
	case OrderDCBA:
		return []uint16{swap(w1), swap(w0)}
	}
	t.Fatalf("unknown word order %d", order)
	return nil
}

// refU64 computes the expected four registers for v, most significant word
// first, independently of encode.go.
func refU64(v uint64) []uint16 {
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], v)
	return []uint16{
		binary.BigEndian.Uint16(buf[0:2]),
		binary.BigEndian.Uint16(buf[2:4]),
		binary.BigEndian.Uint16(buf[4:6]),
		binary.BigEndian.Uint16(buf[6:8]),
	}
}

// readHR reads qty holding registers starting at addr as unit 1.
func readHR(t *testing.T, dev *FixtureDevice, addr, qty uint16) ([]uint16, error) {
	t.Helper()
	return dev.HandleHoldingRegisters(&modbus.HoldingRegistersRequest{
		UnitId:   1,
		Addr:     addr,
		Quantity: qty,
	})
}

// TestDocumentedWordsPerRegion checks every documented HR/IR/CO/DI region
// against the layout in fixture.go's doc comment, at counter c=7 (chosen so
// the modulo-driven fields - HR3, HR20 - land on non-trivial values).
func TestDocumentedWordsPerRegion(t *testing.T) {
	const c = 7
	dev, _ := newTestDevice(c)

	t.Run("HR0 counter", func(t *testing.T) {
		words, err := readHR(t, dev, 0, 1)
		require.NoError(t, err)
		assert.Equal(t, []uint16{7}, words)
	})

	t.Run("HR1-2 F32 ABCD", func(t *testing.T) {
		words, err := readHR(t, dev, 1, 2)
		require.NoError(t, err)
		assert.Equal(t, refF32(t, 12.5+0.25*float32(c), OrderABCD), words)
	})

	t.Run("HR3 I16", func(t *testing.T) {
		words, err := readHR(t, dev, 3, 1)
		require.NoError(t, err)
		assert.Equal(t, int16(-130), int16(words[0]))
	})

	t.Run("HR4-5 F32 CDAB", func(t *testing.T) {
		words, err := readHR(t, dev, 4, 2)
		require.NoError(t, err)
		assert.Equal(t, refF32(t, 99.75, OrderCDAB), words)
	})

	t.Run("HR10 grid_v raw", func(t *testing.T) {
		words, err := readHR(t, dev, 10, 1)
		require.NoError(t, err)
		assert.Equal(t, []uint16{2305}, words)
	})

	t.Run("HR11-12 power and SF", func(t *testing.T) {
		words, err := readHR(t, dev, 11, 2)
		require.NoError(t, err)
		assert.Equal(t, int16(1234), int16(words[0]))
		assert.Equal(t, int16(-1), int16(words[1]))
	})

	t.Run("HR14 value with unreadable SF", func(t *testing.T) {
		words, err := readHR(t, dev, 14, 1)
		require.NoError(t, err)
		assert.Equal(t, int16(500), int16(words[0]))
	})

	t.Run("HR20 enum cycles every 5s", func(t *testing.T) {
		words, err := readHR(t, dev, 20, 1)
		require.NoError(t, err)
		assert.Equal(t, []uint16{uint16((c / 5) % 5)}, words)
	})

	t.Run("HR21 bitfield mirrors counter", func(t *testing.T) {
		words, err := readHR(t, dev, 21, 1)
		require.NoError(t, err)
		assert.Equal(t, []uint16{7}, words)
	})

	t.Run("HR30-37 ASCII", func(t *testing.T) {
		words, err := readHR(t, dev, 30, 8)
		require.NoError(t, err)
		want := make([]uint16, 8)
		s := "MBSERVER-FIXTURE"
		for i := range want {
			want[i] = uint16(s[2*i])<<8 | uint16(s[2*i+1])
		}
		assert.Equal(t, want, words)
	})

	t.Run("HR40-43 U64", func(t *testing.T) {
		words, err := readHR(t, dev, 40, 4)
		require.NoError(t, err)
		assert.Equal(t, refU64(uint64(c)*1e9), words)
	})

	t.Run("HR44-47 F64", func(t *testing.T) {
		words, err := readHR(t, dev, 44, 4)
		require.NoError(t, err)
		assert.Equal(t, refU64(math.Float64bits(3.14159265)), words)
	})

	t.Run("HR48-49 F32 BADC", func(t *testing.T) {
		words, err := readHR(t, dev, 48, 2)
		require.NoError(t, err)
		assert.Equal(t, refF32(t, 12.5, OrderBADC), words)
	})

	t.Run("HR50-51 F32 DCBA", func(t *testing.T) {
		words, err := readHR(t, dev, 50, 2)
		require.NoError(t, err)
		assert.Equal(t, refF32(t, 12.5, OrderDCBA), words)
	})

	t.Run("HR1000-1499 bulk counters", func(t *testing.T) {
		words, err := readHR(t, dev, 1000, 5)
		require.NoError(t, err)
		assert.Equal(t, []uint16{7, 8, 9, 10, 11}, words)
	})

	t.Run("HR unmapped reads zero", func(t *testing.T) {
		words, err := readHR(t, dev, 500, 3)
		require.NoError(t, err)
		assert.Equal(t, []uint16{0, 0, 0}, words)
	})

	t.Run("IR0 and IR1-2", func(t *testing.T) {
		words, err := dev.HandleInputRegisters(&modbus.InputRegistersRequest{UnitId: 1, Addr: 0, Quantity: 3})
		require.NoError(t, err)
		wantU32 := refU64(uint64(c) * 100000)
		assert.Equal(t, []uint16{uint16(c * 2), wantU32[2], wantU32[3]}, words)
	})

	t.Run("DI0-15 counter bits", func(t *testing.T) {
		bits, err := dev.HandleDiscreteInputs(&modbus.DiscreteInputsRequest{UnitId: 1, Addr: 0, Quantity: 16})
		require.NoError(t, err)
		want := make([]bool, 16)
		want[0], want[1], want[2] = true, true, true // 7 = 0b0111
		assert.Equal(t, want, bits)
	})

	t.Run("CO0 toggles with counter parity", func(t *testing.T) {
		bits, err := dev.HandleCoils(&modbus.CoilsRequest{UnitId: 1, Addr: 0, Quantity: 1})
		require.NoError(t, err)
		assert.Equal(t, []bool{true}, bits) // c=7 is odd
	})

	t.Run("CO1-63 default false", func(t *testing.T) {
		bits, err := dev.HandleCoils(&modbus.CoilsRequest{UnitId: 1, Addr: 1, Quantity: 63})
		require.NoError(t, err)
		for i, b := range bits {
			assert.Falsef(t, b, "coil %d", i+1)
		}
	})
}

// TestDeadZoneException2 checks that HR 60-69 fails exception 2 on read,
// whether the request lands exactly on the range or merely overlaps it.
func TestDeadZoneException2(t *testing.T) {
	dev, buf := newTestDevice(0)

	_, err := readHR(t, dev, 60, 1)
	require.Error(t, err)
	assert.Equal(t, modbus.ErrIllegalDataAddress, err)

	_, err = readHR(t, dev, 55, 10) // 55-64: overlaps the dead zone
	require.Error(t, err)
	assert.Equal(t, modbus.ErrIllegalDataAddress, err)

	assert.Contains(t, buf.String(), "exc2")
}

// TestSingleOnlyRange checks HR 200-203: a multi-register read touching the
// range fails exception 2, a single-register read succeeds.
func TestSingleOnlyRange(t *testing.T) {
	dev, _ := newTestDevice(0)

	_, err := readHR(t, dev, 200, 2)
	require.Error(t, err)
	assert.Equal(t, modbus.ErrIllegalDataAddress, err)

	words, err := readHR(t, dev, 200, 1)
	require.NoError(t, err)
	assert.Equal(t, []uint16{200}, words)

	words, err = readHR(t, dev, 203, 1)
	require.NoError(t, err)
	assert.Equal(t, []uint16{203}, words)
}

// TestRequestLogFormat checks the exact "REQ FC.. u.. AxQ status" line shape.
func TestRequestLogFormat(t *testing.T) {
	dev, buf := newTestDevice(0)

	_, err := readHR(t, dev, 100, 10)
	require.NoError(t, err)
	assert.Contains(t, buf.String(), "REQ FC03 u1 100x10 ok\n")

	buf.Reset()
	_, err = readHR(t, dev, 60, 1)
	require.Error(t, err)
	assert.Contains(t, buf.String(), "REQ FC03 u1 60x1 exc2\n")
}

// TestFC16WriteReadBack checks that a holding-register write to the scratch
// range is readable afterwards, and is logged as FC16.
func TestFC16WriteReadBack(t *testing.T) {
	dev, buf := newTestDevice(0)

	_, err := dev.HandleHoldingRegisters(&modbus.HoldingRegistersRequest{
		UnitId:   1,
		Addr:     100,
		Quantity: 1,
		IsWrite:  true,
		Args:     []uint16{4242},
	})
	require.NoError(t, err)
	assert.Contains(t, buf.String(), "REQ FC16 u1 100x1 ok\n")

	words, err := readHR(t, dev, 100, 1)
	require.NoError(t, err)
	assert.Equal(t, []uint16{4242}, words)
}

// TestScratchWriteOutsideRangeRejected checks that a write outside HR
// 100-199 (the only writable HR range) fails exception 2, without mutating
// the fixed 200-203 values.
func TestScratchWriteOutsideRangeRejected(t *testing.T) {
	dev, _ := newTestDevice(0)

	_, err := dev.HandleHoldingRegisters(&modbus.HoldingRegistersRequest{
		UnitId:   1,
		Addr:     200,
		Quantity: 1,
		IsWrite:  true,
		Args:     []uint16{9999},
	})
	require.Error(t, err)
	assert.Equal(t, modbus.ErrIllegalDataAddress, err)

	words, err := readHR(t, dev, 200, 1)
	require.NoError(t, err)
	assert.Equal(t, []uint16{200}, words, "rejected write must not mutate the fixed value")
}

// TestCoilWriteAndReadBack checks CO 1-63 is writable and CO 0 is not.
func TestCoilWriteAndReadBack(t *testing.T) {
	dev, _ := newTestDevice(0)

	_, err := dev.HandleCoils(&modbus.CoilsRequest{UnitId: 1, Addr: 5, Quantity: 1, IsWrite: true, Args: []bool{true}})
	require.NoError(t, err)

	bits, err := dev.HandleCoils(&modbus.CoilsRequest{UnitId: 1, Addr: 5, Quantity: 1})
	require.NoError(t, err)
	assert.Equal(t, []bool{true}, bits)

	_, err = dev.HandleCoils(&modbus.CoilsRequest{UnitId: 1, Addr: 0, Quantity: 1, IsWrite: true, Args: []bool{true}})
	require.Error(t, err)
	assert.Equal(t, modbus.ErrIllegalDataAddress, err)
}

// TestCounters checks the fixture exposes readable request counters covering
// both successes and exceptions.
func TestCounters(t *testing.T) {
	dev, _ := newTestDevice(0)

	_, _ = readHR(t, dev, 0, 1)
	_, _ = readHR(t, dev, 0, 1)
	_, _ = readHR(t, dev, 60, 1) // exception

	counters := dev.Counters()
	assert.Equal(t, 3, counters.Requests)
	assert.Equal(t, 1, counters.Exceptions)
	assert.Equal(t, 3, counters.ByFunctionCode[3])
}

// TestFaultBlock reads back each planted fault word, at two counter values,
// since the block is fixed and must read the same at any time. faults.yaml
// relies on these exact words.
func TestFaultBlock(t *testing.T) {
	cases := []struct {
		name string
		addr uint16
		qty  uint16
		want []uint16
	}{
		{"HR300 U16 0xFFFF", 300, 1, []uint16{0xFFFF}},
		{"HR301 I16 -5", 301, 1, []uint16{0xFFFB}},
		{"HR302-303 F32 NaN ABCD", 302, 2, []uint16{0x7FC0, 0x0000}},
		{"HR304 U16 out of range", 304, 1, []uint16{2305}},
		{"HR305 U16 zero", 305, 1, []uint16{0}},
		{"HR306 U16 steady", 306, 1, []uint16{50}},
		{"HR300-306 whole block", 300, 7, []uint16{0xFFFF, 0xFFFB, 0x7FC0, 0x0000, 2305, 0, 50}},
	}
	for _, tick := range []struct {
		name string
		c    int64
	}{{"c=0", 0}, {"c=7", 7}} {
		t.Run(tick.name, func(t *testing.T) {
			dev, _ := newTestDevice(tick.c)
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					words, err := readHR(t, dev, tc.addr, tc.qty)
					require.NoError(t, err)
					assert.Equal(t, tc.want, words)
				})
			}
		})
	}
}
