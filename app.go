package main

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"ModbusExplorer/internal/modbusmap"

	"github.com/simonvetter/modbus"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// errReadOnly is returned for any write while the connection is Read-only.
var errReadOnly = errors.New("read-only: enable writes for this session first")

// App is the backend bound to the frontend.
type App struct {
	ctx context.Context // set at startup; nil when driven without Wails

	// emit sends an event to the frontend. It is a no-op until startup, so
	// App can be driven without Wails in tests.
	emit func(event string, data ...interface{})

	// configDir holds targets.yaml, device-state.json and maps/.
	configDir string

	mu            sync.Mutex
	client        *modbus.ModbusClient
	connected     bool
	host          string
	port          int
	unitID        int
	writesEnabled bool
	device        string // Saved device name of this connection; "" when none
	m             *loadedMap
	split         map[string]bool // Entries read alone after an exception 2

	filesMu sync.Mutex // serialises targets.yaml and device-state.json updates

	launchDevice string // Saved device named by --connect; taken once
}

// NewApp creates a new App application struct.
func NewApp() *App {
	return &App{
		emit:      func(string, ...interface{}) {},
		configDir: defaultConfigDir(),
		split:     map[string]bool{},
	}
}

// startup is called when the app starts.
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.emit = func(event string, data ...interface{}) { runtime.EventsEmit(ctx, event, data...) }
}

// TakeLaunchDevice returns the Saved device named with --connect at launch,
// once. Later calls return "", so reloading the page does not reconnect.
func (a *App) TakeLaunchDevice() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	name := a.launchDevice
	a.launchDevice = ""
	return name
}

// Version is the build's version, for the header.
func (a *App) Version() string { return version }

// Connect opens a Modbus TCP connection and remembers it as a Saved device.
// Every connection starts Read-only.
func (a *App) Connect(ip string, port int, unitID int) error {
	if err := a.connect(ip, port, unitID); err != nil {
		return err
	}
	a.rememberDevice()
	return nil
}

func (a *App) connect(ip string, port int, unitID int) error {
	if unitID < 0 || unitID > 255 {
		return fmt.Errorf("unit ID %d is out of range 0-255", unitID)
	}
	a.Disconnect()
	client, err := modbus.NewClient(&modbus.ClientConfiguration{
		URL:     fmt.Sprintf("tcp://%s:%d", ip, port),
		Timeout: 10 * time.Second,
	})
	if err != nil {
		return err
	}
	if err := client.Open(); err != nil {
		a.SetConnected(false)
		return err
	}
	if err := client.SetUnitId(uint8(unitID)); err != nil {
		client.Close()
		a.SetConnected(false)
		return err
	}
	a.mu.Lock()
	a.client = client
	a.host, a.port, a.unitID = ip, port, unitID
	a.device = ""
	a.mu.Unlock()
	a.setWritesEnabled(false)
	a.SetConnected(true)
	return nil
}

// SetUnitId changes the unit ID on the open connection, if any.
func (a *App) SetUnitId(id int) error {
	if id < 0 || id > 255 {
		return fmt.Errorf("unit ID %d is out of range 0-255", id)
	}
	a.mu.Lock()
	changed := a.client != nil && id != a.unitID
	a.unitID = id
	if changed {
		// Another unit is another device: it is no longer the Saved device
		// this connection was opened for, and the Write unlock does not carry
		// over to it.
		a.device = ""
	}
	var err error
	if a.client != nil {
		err = a.client.SetUnitId(uint8(id))
	}
	a.mu.Unlock()
	if changed {
		a.setWritesEnabled(false)
	}
	return err
}

// Disconnect closes the connection and returns to Read-only.
func (a *App) Disconnect() {
	a.mu.Lock()
	client, was := a.client, a.connected
	a.client = nil
	a.device = ""
	a.mu.Unlock()
	if client != nil {
		client.Close()
	}
	a.setWritesEnabled(false)
	if was {
		a.SetConnected(false)
	}
}

type modbusData struct {
	Address uint16
	Value   uint16
}

// SetConnected records and announces the connection state.
func (a *App) SetConnected(isConnected bool) {
	a.mu.Lock()
	a.connected = isConnected
	if !isConnected {
		a.writesEnabled = false
	}
	a.mu.Unlock()
	a.emit("setConnected", isConnected)
}

// session returns the client if connected.
func (a *App) session() (*modbus.ModbusClient, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.client == nil {
		return nil, errors.New("client is not configured")
	}
	if !a.connected {
		return nil, errors.New("disconnected from server")
	}
	return a.client, nil
}

// isException reports a Modbus exception response: the device answered, so
// the connection is still good.
func isException(err error) bool {
	switch err {
	case modbus.ErrIllegalFunction, modbus.ErrIllegalDataAddress, modbus.ErrIllegalDataValue,
		modbus.ErrServerDeviceFailure, modbus.ErrAcknowledge, modbus.ErrServerDeviceBusy,
		modbus.ErrMemoryParityError, modbus.ErrGWPathUnavailable, modbus.ErrGWTargetFailedToRespond:
		return true
	}
	return false
}

// readFailed marks the app disconnected unless err is a Modbus exception.
func (a *App) readFailed(err error) {
	if !isException(err) {
		a.SetConnected(false)
	}
}

// Read reads an Address group: an exact kind, start address and quantity.
func (a *App) Read(inputType string, address uint16, quantity uint16) ([]modbusData, error) {
	client, err := a.session()
	if err != nil {
		return nil, err
	}
	var results []uint16
	switch inputType {
	case "Discrete Input", "Coil":
		var bits []bool
		if inputType == "Discrete Input" {
			bits, err = client.ReadDiscreteInputs(address, quantity)
		} else {
			bits, err = client.ReadCoils(address, quantity)
		}
		results = bitsToWords(bits)
	case "Input Register":
		results, err = client.ReadRegisters(address, quantity, modbus.INPUT_REGISTER)
	case "Holding Register":
		results, err = client.ReadRegisters(address, quantity, modbus.HOLDING_REGISTER)
	default:
		return nil, fmt.Errorf("invalid input type: %s", inputType)
	}
	if err != nil {
		a.readFailed(err)
		return nil, err
	}
	out := make([]modbusData, 0, len(results))
	for i, v := range results {
		out = append(out, modbusData{Address: address + uint16(i), Value: v})
	}
	return out, nil
}

func bitsToWords(bits []bool) []uint16 {
	words := make([]uint16, len(bits))
	for i, b := range bits {
		if b {
			words[i] = 1
		}
	}
	return words
}

// RawWriteCheck is what the Map says about a raw-address write, for the
// Write confirmation.
type RawWriteCheck struct {
	Refused  bool
	Reason   string
	Entries  []string // Entries the write touches
	Unmapped []int    // addresses no Entry covers
}

// CheckRawWrite reports how the loaded Map judges a raw write of count
// registers (or one coil) at address. It writes nothing.
func (a *App) CheckRawWrite(inputType string, address uint16, count int) (RawWriteCheck, error) {
	kind, err := writeKind(inputType)
	if err != nil {
		return RawWriteCheck{}, err
	}
	if kind == modbusmap.KindCO {
		count = 1
	}
	a.mu.Lock()
	m := a.m
	a.mu.Unlock()
	var c RawWriteCheck
	if m == nil {
		for i := 0; i < count; i++ {
			c.Unmapped = append(c.Unmapped, int(address)+i)
		}
		return c, nil
	}
	seen := map[string]bool{}
	for i := 0; i < count; i++ {
		addr := address + uint16(i)
		entries := m.doc.EntriesAt(kind, addr)
		if len(entries) == 0 {
			c.Unmapped = append(c.Unmapped, int(addr))
		}
		for _, e := range entries {
			if !seen[e.Name] {
				seen[e.Name] = true
				c.Entries = append(c.Entries, e.Name)
			}
			if e.Access == modbusmap.AccessR && !c.Refused {
				c.Refused = true
				c.Reason = fmt.Sprintf("the Map marks %s (%s %d) read-only", e.Name, e.Kind, e.Address)
			}
		}
	}
	return c, nil
}

func writeKind(inputType string) (modbusmap.Kind, error) {
	switch inputType {
	case "Holding Register":
		return modbusmap.KindHR, nil
	case "Coil":
		return modbusmap.KindCO, nil
	}
	return "", fmt.Errorf("cannot write a %s", inputType)
}

// Write writes raw values from an Address group. It is refused while
// Read-only and when the loaded Map marks any target address read-only.
func (a *App) Write(inputType string, address uint16, value []uint16) error {
	client, err := a.session()
	if err != nil {
		return err
	}
	if !a.WritesEnabled() {
		return errReadOnly
	}
	if len(value) == 0 {
		return errors.New("nothing to write")
	}
	check, err := a.CheckRawWrite(inputType, address, len(value))
	if err != nil {
		return err
	}
	if check.Refused {
		return fmt.Errorf("refused: %s", check.Reason)
	}
	if inputType == "Holding Register" {
		err = client.WriteRegisters(address, value)
	} else {
		err = client.WriteCoil(address, value[0] > 0)
	}
	if err != nil {
		a.readFailed(err)
	}
	return err
}
