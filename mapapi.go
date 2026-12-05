package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"ModbusExplorer/internal/mbcore"
	"ModbusExplorer/internal/modbusmap"

	"github.com/simonvetter/modbus"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// loadedMap is the Map in use for this session.
type loadedMap struct {
	file   string // file name in the Maps folder
	doc    modbusmap.Document
	byName map[string]modbusmap.Entry
	warns  []string
}

// MapInfo describes the loaded Map.
type MapInfo struct {
	File     string
	Device   string
	Entries  int
	Warnings []string
}

func (m *loadedMap) info() MapInfo {
	device := m.doc.Device
	if device == "" {
		device = strings.TrimSuffix(strings.TrimSuffix(m.file, ".yaml"), ".yml")
	}
	return MapInfo{File: m.file, Device: device, Entries: len(m.doc.Registers), Warnings: m.warns}
}

// EntryInfo is one Entry as search shows it.
type EntryInfo struct {
	Name        string
	Address     int
	DocAddress  string
	Kind        string
	Type        string
	Unit        string
	Access      string
	Description string
	Writable    bool
}

func entryInfo(e modbusmap.Entry) EntryInfo {
	return EntryInfo{
		Name: e.Name, Address: int(e.Address), DocAddress: e.DocAddress, Kind: string(e.Kind),
		Type: string(e.Type), Unit: e.Unit, Access: string(e.Access), Description: e.Description,
		Writable: e.Access != modbusmap.AccessR && (e.Kind == modbusmap.KindHR || e.Kind == modbusmap.KindCO),
	}
}

// EntryValue is one Entry's latest reading.
type EntryValue struct {
	Name        string
	Value       string // engineering value with unit, enum label or set bit names
	Raw         []uint16
	Address     int
	Kind        string
	Unit        string
	Access      string
	Writable    bool
	Description string
	Error       string
}

// valueFor starts an EntryValue with e's identity and metadata.
func valueFor(e modbusmap.Entry) EntryValue {
	i := entryInfo(e)
	return EntryValue{Name: e.Name, Address: i.Address, Kind: i.Kind, Unit: i.Unit, Access: i.Access, Writable: i.Writable, Description: i.Description}
}

// LoadMap validates the Map at path, copies it into the Maps folder and
// makes it the session's Map. A Map with errors is not copied.
func (a *App) LoadMap(path string) (MapInfo, error) {
	if _, _, err := loadMapFile(path); err != nil {
		return MapInfo{}, err
	}
	dest := filepath.Join(a.mapsDir(), filepath.Base(path))
	if !samePath(path, dest) {
		data, err := os.ReadFile(path)
		if err != nil {
			return MapInfo{}, err
		}
		if err := writeFileAtomic(dest, data); err != nil {
			return MapInfo{}, fmt.Errorf("copy into Maps folder: %w", err)
		}
	}
	info, err := a.useMap(filepath.Base(path))
	if err != nil {
		return MapInfo{}, err
	}
	a.rememberDevice()
	return info, nil
}

// OpenMapDialog asks the user for a Map file and loads it. It returns nil
// when the user cancels.
func (a *App) OpenMapDialog() (*MapInfo, error) {
	if a.ctx == nil {
		return nil, errors.New("no window to open a dialog in")
	}
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title:   "Open Map",
		Filters: []runtime.FileFilter{{DisplayName: "Maps (*.yaml, *.yml)", Pattern: "*.yaml;*.yml"}},
	})
	if err != nil || path == "" {
		return nil, err
	}
	info, err := a.LoadMap(path)
	if err != nil {
		return nil, err
	}
	return &info, nil
}

// MapFiles lists the Maps in the Maps folder.
func (a *App) MapFiles() ([]string, error) {
	entries, err := os.ReadDir(a.mapsDir())
	if errors.Is(err, os.ErrNotExist) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	names := []string{}
	for _, e := range entries {
		n := e.Name()
		if !e.IsDir() && (strings.HasSuffix(n, ".yaml") || strings.HasSuffix(n, ".yml")) {
			names = append(names, n)
		}
	}
	return names, nil
}

// UseMap makes a Map already in the Maps folder the session's Map.
func (a *App) UseMap(file string) (MapInfo, error) {
	info, err := a.useMap(file)
	if err != nil {
		return MapInfo{}, err
	}
	a.rememberDevice()
	return info, nil
}

func (a *App) useMap(file string) (MapInfo, error) {
	if file != filepath.Base(file) {
		return MapInfo{}, fmt.Errorf("%q is not a Map file name", file)
	}
	doc, warns, err := loadMapFile(filepath.Join(a.mapsDir(), file))
	if err != nil {
		return MapInfo{}, err
	}
	m := &loadedMap{file: file, doc: doc, byName: make(map[string]modbusmap.Entry, len(doc.Registers)), warns: warns}
	for _, e := range doc.Registers {
		m.byName[e.Name] = e
	}
	a.mu.Lock()
	a.m = m
	a.split = map[string]bool{}
	a.mu.Unlock()
	info := m.info()
	a.emit("mapLoaded", info)
	return info, nil
}

// CloseMap drops the session's Map.
func (a *App) CloseMap() {
	a.mu.Lock()
	a.m = nil
	a.mu.Unlock()
	a.emit("mapLoaded", nil)
}

// CurrentMap returns the session's Map, or nil.
func (a *App) CurrentMap() *MapInfo {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.m == nil {
		return nil
	}
	info := a.m.info()
	return &info
}

func loadMapFile(path string) (modbusmap.Document, []string, error) {
	doc, diags, err := modbusmap.Load(path)
	lines := make([]string, 0, len(diags))
	for _, d := range diags {
		lines = append(lines, d.String())
	}
	if err != nil {
		if len(lines) > 0 {
			return doc, lines, fmt.Errorf("%w\n%s", err, strings.Join(lines, "\n"))
		}
		return doc, lines, err
	}
	return doc, lines, nil
}

func samePath(a, b string) bool {
	aa, err1 := filepath.Abs(a)
	bb, err2 := filepath.Abs(b)
	return err1 == nil && err2 == nil && aa == bb
}

func (a *App) currentMap() (*loadedMap, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.m == nil {
		return nil, errors.New("no Map loaded")
	}
	return a.m, nil
}

var (
	decimalRE = regexp.MustCompile(`^\d+$`)
	hexRE     = regexp.MustCompile(`^0[xX][0-9a-fA-F]+$`)
)

// SearchMap ranks the loaded Map's Entries against text: words match name,
// description, enum and bit labels; a bare decimal or 0x hex number matches
// the Entry at that protocol address. An empty query lists Entries in
// address order. limit <= 0 means 200.
func (a *App) SearchMap(text string, limit int) ([]EntryInfo, error) {
	m, err := a.currentMap()
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 200
	}
	text = strings.TrimSpace(text)
	switch {
	case decimalRE.MatchString(text):
		text = "addr:" + text
	case hexRE.MatchString(text):
		n, err := strconv.ParseUint(text[2:], 16, 16)
		if err != nil {
			return nil, fmt.Errorf("address %s is out of range", text)
		}
		text = fmt.Sprintf("addr:%d", n)
	}
	q, err := modbusmap.ParseQuery(text)
	if err != nil {
		return nil, err
	}
	ranked := modbusmap.Rank(q, m.doc.Registers)
	if len(ranked) > limit {
		ranked = ranked[:limit]
	}
	out := make([]EntryInfo, 0, len(ranked))
	for _, s := range ranked {
		out = append(out, entryInfo(s.Entry))
	}
	return out, nil
}

// ReadEntries reads the named Entries in as few safe requests as the read
// planner allows and returns one EntryValue per name, in order.
func (a *App) ReadEntries(names []string) ([]EntryValue, error) {
	client, err := a.session()
	if err != nil {
		return nil, err
	}
	m, err := a.currentMap()
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	split := make(map[string]bool, len(a.split))
	for k, v := range a.split {
		split[k] = v
	}
	a.mu.Unlock()

	got := map[string]EntryValue{}
	var list []modbusmap.Entry
	for _, n := range names {
		e, ok := m.byName[n]
		switch {
		case !ok:
			got[n] = EntryValue{Name: n, Error: "not in the loaded Map"}
		case e.Access == modbusmap.AccessW:
			v := valueFor(e)
			v.Error = "write-only"
			got[n] = v
		default:
			list = append(list, e)
		}
	}
	record := func(e modbusmap.Entry, start uint16, words []uint16, err error) {
		v := valueFor(e)
		if err != nil {
			v.Error = err.Error()
		} else {
			off := int(e.Address - start)
			w := append([]uint16(nil), words[off:off+e.Words()]...)
			v.Raw = w
			v.Value = mbcore.FormatEntry(e, w, nil)
		}
		got[e.Name] = v
	}

	for _, r := range mbcore.Plan(list, mbcore.PlanOpts{MaxGap: m.doc.Defaults.MaxGap, Split: split}) {
		words, err := readWords(client, r.Kind, r.Start, r.Quantity)
		if err == modbus.ErrIllegalDataAddress && len(r.Entries) > 1 {
			// The device rejects this merged read; read its Entries alone
			// from now on.
			a.mu.Lock()
			for _, e := range r.Entries {
				a.split[e.Name] = true
			}
			a.mu.Unlock()
			for _, e := range r.Entries {
				w, err := readWords(client, entryKind(e), e.Address, e.Words())
				if err != nil && !isException(err) {
					a.readFailed(err)
					return nil, err
				}
				record(e, e.Address, w, err)
			}
			continue
		}
		if err != nil && !isException(err) {
			a.readFailed(err)
			return nil, err
		}
		for _, e := range r.Entries {
			record(e, r.Start, words, err)
		}
	}

	out := make([]EntryValue, len(names))
	for i, n := range names {
		out[i] = got[n]
	}
	return out, nil
}

func entryKind(e modbusmap.Entry) mbcore.Kind {
	switch e.Kind {
	case modbusmap.KindIR:
		return mbcore.KindInput
	case modbusmap.KindCO:
		return mbcore.KindCoil
	case modbusmap.KindDI:
		return mbcore.KindDiscrete
	default:
		return mbcore.KindHolding
	}
}

func readWords(client *modbus.ModbusClient, k mbcore.Kind, start uint16, qty int) ([]uint16, error) {
	switch k {
	case mbcore.KindInput:
		return client.ReadRegisters(start, uint16(qty), modbus.INPUT_REGISTER)
	case mbcore.KindCoil:
		bits, err := client.ReadCoils(start, uint16(qty))
		return bitsToWords(bits), err
	case mbcore.KindDiscrete:
		bits, err := client.ReadDiscreteInputs(start, uint16(qty))
		return bitsToWords(bits), err
	default:
		return client.ReadRegisters(start, uint16(qty), modbus.HOLDING_REGISTER)
	}
}

// WritePreview is what a write of an Entry would send.
type WritePreview struct {
	Entry    string
	Address  int
	Kind     string
	Words    []uint16
	ReadBack string // the value as a View would show it after the write
}

// PreviewEntryWrite encodes text for the named Entry without writing, for
// the Write confirmation.
func (a *App) PreviewEntryWrite(name, text string) (WritePreview, error) {
	m, err := a.currentMap()
	if err != nil {
		return WritePreview{}, err
	}
	e, ok := m.byName[name]
	if !ok {
		return WritePreview{}, fmt.Errorf("%s is not in the loaded Map", name)
	}
	if e.Kind == modbusmap.KindCO {
		v, err := parseCoil(text)
		if err != nil {
			return WritePreview{}, err
		}
		if e.Access == modbusmap.AccessR {
			return WritePreview{}, fmt.Errorf("the Map marks %s read-only", e.Name)
		}
		return WritePreview{Entry: e.Name, Address: int(e.Address), Kind: string(e.Kind), Words: []uint16{v}, ReadBack: strconv.Itoa(int(v))}, nil
	}
	words, _, readBack, err := mbcore.InverseEncode(e, text, nil)
	if err != nil {
		return WritePreview{}, err
	}
	return WritePreview{Entry: e.Name, Address: int(e.Address), Kind: string(e.Kind), Words: words, ReadBack: readBack}, nil
}

func parseCoil(text string) (uint16, error) {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "1", "on", "true":
		return 1, nil
	case "0", "off", "false":
		return 0, nil
	}
	return 0, fmt.Errorf("a coil takes 1 or 0, not %q", text)
}

// WriteEntry writes text to the named Entry. It is refused while Read-only
// and for any Entry the Map does not mark writable.
func (a *App) WriteEntry(name, text string) (WritePreview, error) {
	client, err := a.session()
	if err != nil {
		return WritePreview{}, err
	}
	if !a.WritesEnabled() {
		return WritePreview{}, errReadOnly
	}
	p, err := a.PreviewEntryWrite(name, text)
	if err != nil {
		return WritePreview{}, err
	}
	addr := uint16(p.Address)
	if p.Kind == string(modbusmap.KindCO) {
		err = client.WriteCoil(addr, p.Words[0] > 0)
	} else {
		err = client.WriteRegisters(addr, p.Words)
	}
	if err != nil {
		a.readFailed(err)
		return WritePreview{}, err
	}
	return p, nil
}

// WriteState is the connection and write-unlock state for the header.
type WriteState struct {
	Connected     bool
	WritesEnabled bool
	Host          string
	Port          int
	Unit          int
	Device        string
}

// GetWriteState returns the current WriteState.
func (a *App) GetWriteState() WriteState {
	a.mu.Lock()
	defer a.mu.Unlock()
	return WriteState{Connected: a.connected, WritesEnabled: a.writesEnabled, Host: a.host, Port: a.port, Unit: a.unitID, Device: a.device}
}

// WritesEnabled reports whether this session has a Write unlock.
func (a *App) WritesEnabled() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.connected && a.writesEnabled
}

// SetWritesEnabled turns the Write unlock on or off for this connection
// only. It is never saved.
func (a *App) SetWritesEnabled(on bool) error {
	a.mu.Lock()
	connected := a.connected
	a.mu.Unlock()
	if on && !connected {
		return errors.New("connect before enabling writes")
	}
	a.setWritesEnabled(on)
	return nil
}

func (a *App) setWritesEnabled(on bool) {
	a.mu.Lock()
	a.writesEnabled = on
	a.mu.Unlock()
	a.emit("writesEnabled", on)
}
