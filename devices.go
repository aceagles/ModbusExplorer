package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"sort"
	"strconv"
	"time"

	"ModbusExplorer/internal/targets"
)

// Device is a Saved device as the start screen shows it.
type Device struct {
	Name       string
	Host       string
	Port       int
	Unit       int
	Map        string // Map reference as saved; "" for none
	MapMissing bool   // Map is named but not found in the Maps folder
	Group      string
	LastUsed   string // RFC 3339; "" when never used
	Views      []ViewState
}

// ViewState is one saved View: a title, its Entries and its refresh rate.
type ViewState struct {
	Title   string
	Entries []string
	Rate    string
}

// deviceState is the app's own per-device data, kept beside targets.yaml.
type deviceState struct {
	LastUsed time.Time   `json:"lastUsed"`
	Views    []ViewState `json:"views"`
}

func (a *App) loadTargets() ([]targets.Target, error) {
	f, _, err := targets.LoadLenient(a.targetsPath(), a.mapsDir())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read saved devices: %w", err)
	}
	return f.Targets, nil
}

func (a *App) loadState() (map[string]deviceState, error) {
	data, err := os.ReadFile(a.statePath())
	if errors.Is(err, os.ErrNotExist) {
		return map[string]deviceState{}, nil
	}
	if err != nil {
		return nil, err
	}
	st := map[string]deviceState{}
	if err := json.Unmarshal(data, &st); err != nil {
		return nil, fmt.Errorf("read device state: %w", err)
	}
	return st, nil
}

func (a *App) saveState(st map[string]deviceState) error {
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(a.statePath(), data)
}

func toDevice(t targets.Target, st deviceState) Device {
	host, portText, _ := net.SplitHostPort(t.Address)
	port, _ := strconv.Atoi(portText)
	d := Device{
		Name: t.Name, Host: host, Port: port, Unit: int(t.Unit), Map: t.MapRef,
		MapMissing: t.MapRef != "" && t.MapPath == "", Group: t.Group, Views: st.Views,
	}
	if d.Views == nil {
		d.Views = []ViewState{}
	}
	if !st.LastUsed.IsZero() {
		d.LastUsed = st.LastUsed.Format(time.RFC3339)
	}
	return d
}

// ListDevices returns the Saved devices, most recently used first.
func (a *App) ListDevices() ([]Device, error) {
	a.filesMu.Lock()
	defer a.filesMu.Unlock()
	ts, err := a.loadTargets()
	if err != nil {
		return nil, err
	}
	st, err := a.loadState()
	if err != nil {
		return nil, err
	}
	out := make([]Device, 0, len(ts))
	for _, t := range ts {
		out = append(out, toDevice(t, st[t.Name]))
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].LastUsed != out[j].LastUsed {
			return out[i].LastUsed > out[j].LastUsed
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

// SaveDevice adds or replaces a Saved device. oldName renames an existing
// device (its Views move with it); pass "" or d.Name otherwise.
func (a *App) SaveDevice(oldName string, d Device) error {
	if d.Name == "" {
		return errors.New("a Saved device needs a name")
	}
	if d.Host == "" || d.Port < 1 || d.Port > 65535 || d.Unit < 0 || d.Unit > 255 {
		return errors.New("a Saved device needs a host, a port 1-65535 and a unit ID 0-255")
	}
	if oldName == "" {
		oldName = d.Name
	}
	a.filesMu.Lock()
	defer a.filesMu.Unlock()
	ts, err := a.loadTargets()
	if err != nil {
		return err
	}
	t := targets.Target{Name: d.Name, Address: net.JoinHostPort(d.Host, strconv.Itoa(d.Port)), Unit: uint8(d.Unit), MapRef: d.Map, Group: d.Group}
	replaced := false
	for i := range ts {
		switch ts[i].Name {
		case oldName:
			ts[i] = t
			replaced = true
		case d.Name:
			return fmt.Errorf("a Saved device called %q already exists", d.Name)
		}
	}
	if !replaced {
		ts = append(ts, t)
	}
	if err := targets.Write(a.targetsPath(), ts); err != nil {
		return err
	}
	if oldName != d.Name {
		st, err := a.loadState()
		if err != nil {
			return err
		}
		if s, ok := st[oldName]; ok {
			st[d.Name] = s
			delete(st, oldName)
			if err := a.saveState(st); err != nil {
				return err
			}
		}
		a.mu.Lock()
		if a.device == oldName {
			a.device = d.Name
		}
		a.mu.Unlock()
	}
	a.emit("devicesChanged")
	return nil
}

// DeleteDevice removes a Saved device and its Views.
func (a *App) DeleteDevice(name string) error {
	a.filesMu.Lock()
	defer a.filesMu.Unlock()
	ts, err := a.loadTargets()
	if err != nil {
		return err
	}
	kept := ts[:0]
	for _, t := range ts {
		if t.Name != name {
			kept = append(kept, t)
		}
	}
	if err := targets.Write(a.targetsPath(), kept); err != nil {
		return err
	}
	st, err := a.loadState()
	if err != nil {
		return err
	}
	delete(st, name)
	if err := a.saveState(st); err != nil {
		return err
	}
	a.emit("devicesChanged")
	return nil
}

// SaveDeviceViews stores the Views of a Saved device.
func (a *App) SaveDeviceViews(name string, views []ViewState) error {
	a.filesMu.Lock()
	defer a.filesMu.Unlock()
	st, err := a.loadState()
	if err != nil {
		return err
	}
	s := st[name]
	s.Views = views
	st[name] = s
	return a.saveState(st)
}

// ConnectResult is what ConnectDevice did.
type ConnectResult struct {
	Device  Device
	Map     *MapInfo
	Warning string // e.g. the Map was not found; the device is still connected
}

// ConnectDevice loads a Saved device's Map, then connects to it. A Map that
// is missing or broken gives a warning and the device still connects.
func (a *App) ConnectDevice(name string) (ConnectResult, error) {
	devices, err := a.ListDevices()
	if err != nil {
		return ConnectResult{}, err
	}
	var d *Device
	for i := range devices {
		if devices[i].Name == name {
			d = &devices[i]
		}
	}
	if d == nil {
		return ConnectResult{}, fmt.Errorf("no Saved device called %q", name)
	}
	res := ConnectResult{Device: *d}
	switch {
	case d.Map == "":
		a.CloseMap()
	case d.MapMissing:
		a.CloseMap()
		res.Warning = fmt.Sprintf("Map %q is not in the Maps folder; connected without it", d.Map)
	default:
		file := d.Map
		if filepathExt(file) == "" {
			file += ".yaml"
		}
		if info, err := a.useMap(file); err != nil {
			a.CloseMap()
			res.Warning = fmt.Sprintf("Map %q did not load; connected without it: %v", d.Map, err)
		} else {
			res.Map = &info
		}
	}
	if err := a.connect(d.Host, d.Port, d.Unit); err != nil {
		return ConnectResult{}, err
	}
	a.mu.Lock()
	a.device = d.Name
	a.mu.Unlock()
	a.touchDevice(d.Name)
	return res, nil
}

func filepathExt(name string) string {
	for i := len(name) - 1; i >= 0 && name[i] != '/' && name[i] != '\\'; i-- {
		if name[i] == '.' {
			return name[i:]
		}
	}
	return ""
}

func (a *App) touchDevice(name string) {
	a.filesMu.Lock()
	defer a.filesMu.Unlock()
	st, err := a.loadState()
	if err != nil {
		return
	}
	s := st[name]
	s.LastUsed = time.Now().UTC()
	st[name] = s
	if a.saveState(st) == nil {
		a.emit("devicesChanged")
	}
}

// rememberDevice records the current connection as a Saved device: it
// adopts an existing device with the same address and unit (updating its
// Map to the loaded one), or adds a new one named "host:port unit N".
// Failures are not fatal to the connection.
func (a *App) rememberDevice() {
	a.mu.Lock()
	if !a.connected {
		a.mu.Unlock()
		return
	}
	host, port, unit, current := a.host, a.port, a.unitID, a.device
	mapFile := ""
	if a.m != nil {
		mapFile = a.m.file
	}
	a.mu.Unlock()

	devices, err := a.ListDevices()
	if err != nil {
		return
	}
	var match *Device
	for i := range devices {
		d := &devices[i]
		if d.Name == current || (current == "" && d.Host == host && d.Port == port && d.Unit == unit) {
			match = d
			break
		}
	}
	if match == nil {
		match = &Device{Name: fmt.Sprintf("%s:%d unit %d", host, port, unit), Host: host, Port: port, Unit: unit}
	}
	if mapFile != "" {
		match.Map = mapFile
	}
	if err := a.SaveDevice(match.Name, *match); err != nil {
		return
	}
	a.mu.Lock()
	a.device = match.Name
	a.mu.Unlock()
	a.touchDevice(match.Name)
}
