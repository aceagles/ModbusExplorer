// Package mbtest serves a documented, deterministic fixture device over
// Modbus TCP so modbustui (and any other Modbus client) can be tested
// against known register values instead of live hardware.
//
// The fixture's layout is fixed on purpose: I1.2's fixture register map
// mirrors the doc comment on [FixtureDevice] register-by-register, so a
// change here without a matching map update would silently desync the two.
// This package deliberately does not load a map itself, does not vary its
// layout at runtime, and does not import tview or tui-toolkit — it is a
// test double, not a second copy of modbustui.
package mbtest

import (
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/simonvetter/modbus"
)

// Modbus function codes, used only for the request log and counters: the
// RequestHandler interface collapses FC06/FC16 into one HandleHoldingRegisters
// call (and FC05/FC0F into one HandleCoils call), distinguished only by
// Quantity. cmd/modbustui always writes registers via FC16 and coils via
// FC05 (see transport.go), so this fixture logs every register write as
// FC16 to match its one real caller, and picks FC05/FC0F for coils by
// quantity since both are plausible there.
const (
	fcReadCoils              uint8 = 1
	fcReadDiscreteInputs     uint8 = 2
	fcReadHoldingRegisters   uint8 = 3
	fcReadInputRegisters     uint8 = 4
	fcWriteSingleCoil        uint8 = 5
	fcWriteMultipleRegisters uint8 = 16
	fcWriteMultipleCoils     uint8 = 15
)

// Fixture register layout (0-based protocol addresses, per ADR 0003; c is
// the counter below). I1.2's fixture map is generated to match this exactly.
//
//	HR 0       counter U16 +1/s
//	HR 1-2     F32 ABCD  12.5 + 0.25*c
//	HR 3       I16       -123 - (c%10)
//	HR 4-5     F32 CDAB  99.75 (constant)
//	HR 10      U16       2305 (constant; doc'd elsewhere as grid_v x0.1 V)
//	HR 11      I16       1234 (constant "power" raw value)
//	HR 12      I16       -1 (constant scale factor for HR 11)
//	HR 14      I16       500 (constant; its SF register is documented at HR 60,
//	                     which always answers exception 2 -- see below)
//	HR 20      enum      0..4, incrementing every 5s
//	HR 21      bitfield  mirrors the raw counter (uint16(c))
//	HR 30-37   ASCII     "MBSERVER-FIXTURE"
//	HR 40-43   U64       c * 1e9
//	HR 44-47   F64       3.14159265 (constant)
//	HR 48-49   F32 BADC  12.5 (constant)
//	HR 50-51   F32 DCBA  12.5 (constant)
//	HR 60-69   any read or write touching this range fails: exception 2
//	HR 100-199 writable scratch, raw uint16 words, all zero until written.
//	           Sub-addresses carry meaning for I1.2's map (100 U16, 101 I16
//	           with its SF at 102 = -2, 103 enum, 104 marked read-only in the
//	           map) but this device enforces none of that itself: the whole
//	           range is plain read/write scratch, because that access rule
//	           belongs to the map (I1.2), not the wire.
//	HR 200-203 fixed values 200-203; a read with quantity > 1 touching this
//	           range fails with exception 2, a single-register read succeeds.
//	           Not writable (outside the 100-199 scratch range).
//	HR 1000-1499 bulk counters: HR(1000+i) = uint16(c + i)
//	HR 300-306 fault block, fixed and read-only, the same on every run:
//	           300 U16 0xFFFF; 301 I16 -5 (0xFFFB); 302-303 F32 NaN, ABCD
//	           (0x7FC0 0x0000); 304 U16 2305; 305 U16 0; 306 U16 50
//	           faults.yaml maps each word.
//	Every other HR address reads as 0 and cannot be written.
//
//	IR 0       c*2
//	IR 1-2     U32, high word first: c*100000
//	Every other IR address reads as 0.
//
//	CO 0       toggles every second (true when c is odd); not writable
//	CO 1-63    writable scratch, bool, all false until written
//	Every other coil address reads as false and cannot be written.
//
//	DI 0-15    bit i of the raw counter; DI(i) = (c>>i)&1
//	Every other DI address reads as false.
const (
	fixtureASCII   = "MBSERVER-FIXTURE"
	fixturePower   = 1234
	fixturePowerSF = -1
	fixtureHR14    = 500

	deadZoneStart = 60
	deadZoneEnd   = 69

	scratchStart = 100
	scratchEnd   = 199

	singleOnlyStart = 200
	singleOnlyEnd   = 203

	bulkCounterStart = 1000
	bulkCounterEnd   = 1499

	faultStart = 300
	faultEnd   = 306

	writableCoilStart = 1
	writableCoilEnd   = 63
)

// faultBlock is the fixed fault block at HR faultStart-faultEnd, one word per
// address. Each word plants one Verify rule for the faults.yaml map.
var faultBlock = [faultEnd - faultStart + 1]uint16{
	0xFFFF,         // HR 300 U16 not-available marker
	0xFFFB,         // HR 301 I16 -5, two's complement
	0x7FC0, 0x0000, // HR 302-303 F32 NaN, ABCD
	2305, // HR 304 U16 out of range for a 230 V entry
	0,    // HR 305 U16 zero
	50,   // HR 306 U16 steady in-range value
}

// Counters is a snapshot of how many requests [FixtureDevice] has served,
// for tests to assert on without depending on log output.
type Counters struct {
	Requests       int           // every request handled, reads and writes
	Exceptions     int           // requests that returned a Modbus exception
	ByFunctionCode map[uint8]int // requests per Modbus function code
}

// FixtureDevice is a [modbus.RequestHandler] over the fixture register
// layout documented above. Build one with [NewFixtureDevice].
type FixtureDevice struct {
	logger *log.Logger
	now    func() time.Time
	start  time.Time

	mu         sync.Mutex
	hrScratch  [scratchEnd - scratchStart + 1]uint16 // HR 100-199
	hrFixed200 [singleOnlyEnd - singleOnlyStart + 1]uint16
	coils      [writableCoilEnd]bool // index 0 is CO 1

	countersMu sync.Mutex
	counters   Counters
}

// NewFixtureDevice builds a fixture device that logs one line per request to
// logger. now defaults to time.Now when nil; tests pass a fake clock so the
// counter-driven registers are deterministic without sleeping real time.
func NewFixtureDevice(logger *log.Logger, now func() time.Time) *FixtureDevice {
	if now == nil {
		now = time.Now
	}
	d := &FixtureDevice{
		logger: logger,
		now:    now,
		start:  now(),
		counters: Counters{
			ByFunctionCode: make(map[uint8]int),
		},
	}
	d.hrScratch[102-scratchStart] = int16ToUint16(-2) // documented SF for the scaled scratch entry
	for i := range d.hrFixed200 {
		d.hrFixed200[i] = uint16(singleOnlyStart + i)
	}
	return d
}

// tick is c: whole seconds elapsed since the device was constructed.
func (d *FixtureDevice) tick() int64 {
	return int64(d.now().Sub(d.start) / time.Second)
}

// HandleCoils implements [modbus.RequestHandler].
func (d *FixtureDevice) HandleCoils(req *modbus.CoilsRequest) ([]bool, error) {
	fc := fcReadCoils
	if req.IsWrite {
		fc = fcWriteSingleCoil
		if req.Quantity > 1 {
			fc = fcWriteMultipleCoils
		}
	}

	if req.IsWrite {
		if !fullyWithin(req.Addr, req.Quantity, writableCoilStart, writableCoilEnd) {
			return nil, d.logReject(fc, req.UnitId, req.Addr, req.Quantity, modbus.ErrIllegalDataAddress)
		}
		d.mu.Lock()
		for i, v := range req.Args {
			d.coils[int(req.Addr)+i-1] = v
		}
		d.mu.Unlock()
		d.accept(fc, req.UnitId, req.Addr, req.Quantity)
		return nil, nil
	}

	c := d.tick()
	bits := make([]bool, req.Quantity)
	d.mu.Lock()
	for i := range bits {
		addr := int(req.Addr) + i
		switch {
		case addr == 0:
			bits[i] = c%2 == 1
		case addr >= writableCoilStart && addr <= writableCoilEnd:
			bits[i] = d.coils[addr-1]
		}
	}
	d.mu.Unlock()
	d.accept(fc, req.UnitId, req.Addr, req.Quantity)
	return bits, nil
}

// HandleDiscreteInputs implements [modbus.RequestHandler].
func (d *FixtureDevice) HandleDiscreteInputs(req *modbus.DiscreteInputsRequest) ([]bool, error) {
	c := d.tick()
	bits := make([]bool, req.Quantity)
	for i := range bits {
		addr := int(req.Addr) + i
		if addr >= 0 && addr <= 15 {
			bits[i] = (c>>uint(addr))&1 == 1
		}
	}
	d.accept(fcReadDiscreteInputs, req.UnitId, req.Addr, req.Quantity)
	return bits, nil
}

// HandleHoldingRegisters implements [modbus.RequestHandler].
func (d *FixtureDevice) HandleHoldingRegisters(req *modbus.HoldingRegistersRequest) ([]uint16, error) {
	fc := fcReadHoldingRegisters
	if req.IsWrite {
		fc = fcWriteMultipleRegisters
	}

	if rangesOverlap(req.Addr, req.Quantity, deadZoneStart, deadZoneEnd) {
		return nil, d.logReject(fc, req.UnitId, req.Addr, req.Quantity, modbus.ErrIllegalDataAddress)
	}

	if req.IsWrite {
		if !fullyWithin(req.Addr, req.Quantity, scratchStart, scratchEnd) {
			return nil, d.logReject(fc, req.UnitId, req.Addr, req.Quantity, modbus.ErrIllegalDataAddress)
		}
		d.mu.Lock()
		for i, v := range req.Args {
			d.hrScratch[int(req.Addr)+i-scratchStart] = v
		}
		d.mu.Unlock()
		d.accept(fc, req.UnitId, req.Addr, req.Quantity)
		return nil, nil
	}

	if req.Quantity > 1 && rangesOverlap(req.Addr, req.Quantity, singleOnlyStart, singleOnlyEnd) {
		return nil, d.logReject(fc, req.UnitId, req.Addr, req.Quantity, modbus.ErrIllegalDataAddress)
	}

	c := d.tick()
	words := make([]uint16, req.Quantity)
	d.mu.Lock()
	for i := range words {
		words[i] = d.holdingWord(int(req.Addr)+i, c)
	}
	d.mu.Unlock()
	d.accept(fc, req.UnitId, req.Addr, req.Quantity)
	return words, nil
}

// HandleInputRegisters implements [modbus.RequestHandler].
func (d *FixtureDevice) HandleInputRegisters(req *modbus.InputRegistersRequest) ([]uint16, error) {
	c := d.tick()
	words := make([]uint16, req.Quantity)
	for i := range words {
		addr := int(req.Addr) + i
		switch addr {
		case 0:
			words[i] = uint16(c * 2)
		case 1, 2:
			words[i] = encodeU32(uint32(c) * 100000)[addr-1]
		}
	}
	d.accept(fcReadInputRegisters, req.UnitId, req.Addr, req.Quantity)
	return words, nil
}

// holdingWord returns the value of one holding register at addr, given the
// counter c. Callers hold d.mu, since scratch and fixed-200 reads touch
// shared state.
func (d *FixtureDevice) holdingWord(addr int, c int64) uint16 {
	switch {
	case addr == 0:
		return uint16(c)
	case addr >= 1 && addr <= 2:
		return encodeF32(12.5+0.25*float32(c), OrderABCD)[addr-1]
	case addr == 3:
		return uint16(int16(-123 - (c % 10)))
	case addr >= 4 && addr <= 5:
		return encodeF32(99.75, OrderCDAB)[addr-4]
	case addr == 10:
		return 2305
	case addr == 11:
		return uint16(int16(fixturePower))
	case addr == 12:
		return int16ToUint16(fixturePowerSF)
	case addr == 14:
		return uint16(int16(fixtureHR14))
	case addr == 20:
		return uint16((c / 5) % 5)
	case addr == 21:
		return uint16(c)
	case addr >= 30 && addr <= 37:
		return stringToRegisters(fixtureASCII, 8)[addr-30]
	case addr >= 40 && addr <= 43:
		return encodeU64(uint64(c) * 1e9)[addr-40]
	case addr >= 44 && addr <= 47:
		return encodeF64(3.14159265)[addr-44]
	case addr >= 48 && addr <= 49:
		return encodeF32(12.5, OrderBADC)[addr-48]
	case addr >= 50 && addr <= 51:
		return encodeF32(12.5, OrderDCBA)[addr-50]
	case addr >= scratchStart && addr <= scratchEnd:
		return d.hrScratch[addr-scratchStart]
	case addr >= singleOnlyStart && addr <= singleOnlyEnd:
		return d.hrFixed200[addr-singleOnlyStart]
	case addr >= bulkCounterStart && addr <= bulkCounterEnd:
		return uint16(c + int64(addr-bulkCounterStart))
	case addr >= faultStart && addr <= faultEnd:
		return faultBlock[addr-faultStart]
	default:
		return 0
	}
}

// fullyWithin reports whether [addr, addr+qty) sits entirely inside [lo, hi].
func fullyWithin(addr, qty uint16, lo, hi int) bool {
	start := int(addr)
	end := start + int(qty) - 1
	return start >= lo && end <= hi
}

// rangesOverlap reports whether [addr, addr+qty) intersects [lo, hi].
func rangesOverlap(addr, qty uint16, lo, hi int) bool {
	start := int(addr)
	end := start + int(qty) - 1
	return start <= hi && end >= lo
}

// accept records a successful request and logs it.
func (d *FixtureDevice) accept(fc uint8, unitID uint8, addr, qty uint16) {
	d.logRequest(fc, unitID, addr, qty, nil)
}

// logReject records a failed request, logs it, and returns err so callers
// can write `return nil, d.logReject(...)` regardless of their slice type.
func (d *FixtureDevice) logReject(fc uint8, unitID uint8, addr, qty uint16, err error) error {
	d.logRequest(fc, unitID, addr, qty, err)
	return err
}

// exceptionCodes maps the sentinel errors this fixture returns to their
// Modbus exception code, for the request log line. Extend this if a new
// region starts returning a different exception.
var exceptionCodes = map[error]int{
	modbus.ErrIllegalDataAddress: 2,
	modbus.ErrIllegalDataValue:   3,
}

// logRequest writes one "REQ FC<NN> u<unit> <addr>x<qty> <status>" line and
// updates the counters, where status is "ok" or "exc<code>".
func (d *FixtureDevice) logRequest(fc uint8, unitID uint8, addr, qty uint16, err error) {
	status := "ok"
	if err != nil {
		code, ok := exceptionCodes[err]
		if !ok {
			code = 4 // server device failure: an error this fixture didn't anticipate
		}
		status = fmt.Sprintf("exc%d", code)
	}
	if d.logger != nil {
		d.logger.Printf("REQ FC%02d u%d %dx%d %s", fc, unitID, addr, qty, status)
	}

	d.countersMu.Lock()
	d.counters.Requests++
	if err != nil {
		d.counters.Exceptions++
	}
	d.counters.ByFunctionCode[fc]++
	d.countersMu.Unlock()
}

// Counters returns a snapshot of the requests served so far.
func (d *FixtureDevice) Counters() Counters {
	d.countersMu.Lock()
	defer d.countersMu.Unlock()
	byFC := make(map[uint8]int, len(d.counters.ByFunctionCode))
	for k, v := range d.counters.ByFunctionCode {
		byFC[k] = v
	}
	return Counters{
		Requests:       d.counters.Requests,
		Exceptions:     d.counters.Exceptions,
		ByFunctionCode: byFC,
	}
}
