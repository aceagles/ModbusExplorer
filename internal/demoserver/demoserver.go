// Package demoserver runs a Modbus TCP server seeded with the raw values the
// synthetic Map testdata/maps/demo-bms.yaml describes. testServer and the Go
// tests share it so both see the same registers.
package demoserver

import (
	"math"

	"github.com/tbrandon/mbserver"
)

// Seed writes the demo-bms raw values into s.
func Seed(s *mbserver.Server) {
	hr := s.HoldingRegisters
	hr[0] = 7520                               // pack_voltage 752.0 V
	hr[1] = 10125                              // pack_current 125 A
	hr[2] = 655                                // soc 65.5 %
	hr[3] = 0xFF9C                             // cell_temp_max -10.0 degC
	hr[4] = 1                                  // run_state Running
	hr[5] = 0x0021                             // alarm_word bits 0 and 5
	hr[10], hr[11] = 123456>>16, 123456&0xFFFF // energy_total 12345.6 kWh (high word first)
	f := math.Float32bits(50.02)
	hr[12], hr[13] = uint16(f>>16), uint16(f) // grid_frequency 50.02 Hz
	s.InputRegisters[0] = 215                 // ambient_temp 21.5 degC
	s.Coils[0] = 1                            // contactor_closed
	s.Coils[1] = 0                            // fan_enable (writable)
}

// Start listens on addr (host:port) with a seeded server.
func Start(addr string) (*mbserver.Server, error) {
	s := mbserver.NewServer()
	Seed(s)
	if err := s.ListenTCP(addr); err != nil {
		return nil, err
	}
	return s, nil
}
