package main

import (
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"ModbusExplorer/internal/demoserver"

	"github.com/tbrandon/mbserver"
)

const demoMap = "testdata/maps/demo-bms.yaml"

// startDemo serves the demo-bms registers on a free local port.
func startDemo(t *testing.T) (*mbserver.Server, int) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	s, err := demoserver.Start("127.0.0.1:" + strconv.Itoa(port))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s, port
}

func newTestApp(t *testing.T, dir string) *App {
	t.Helper()
	a := NewApp()
	a.configDir = dir
	return a
}

func values(t *testing.T, a *App, names ...string) map[string]EntryValue {
	t.Helper()
	got, err := a.ReadEntries(names)
	if err != nil {
		t.Fatalf("ReadEntries: %v", err)
	}
	out := map[string]EntryValue{}
	for _, v := range got {
		out[v.Name] = v
	}
	return out
}

func TestSearchFindsByWordAddressAndBitName(t *testing.T) {
	a := newTestApp(t, t.TempDir())
	if _, err := a.LoadMap(demoMap); err != nil {
		t.Fatal(err)
	}
	for query, want := range map[string]string{
		"soc":              "soc",
		"0x0001":           "pack_current",
		"10":               "energy_total",
		"over-temperature": "alarm_word",
	} {
		got, err := a.SearchMap(query, 5)
		if err != nil {
			t.Fatalf("SearchMap(%q): %v", query, err)
		}
		if len(got) == 0 || got[0].Name != want {
			t.Errorf("SearchMap(%q) top = %+v, want %s", query, got, want)
		}
	}
	if _, err := os.Stat(filepath.Join(a.mapsDir(), "demo-bms.yaml")); err != nil {
		t.Errorf("LoadMap did not copy into the Maps folder: %v", err)
	}
}

func TestReadEntriesGivesEngineeringValues(t *testing.T) {
	_, port := startDemo(t)
	a := newTestApp(t, t.TempDir())
	if _, err := a.LoadMap(demoMap); err != nil {
		t.Fatal(err)
	}
	if err := a.Connect("127.0.0.1", port, 1); err != nil {
		t.Fatal(err)
	}
	defer a.Disconnect()
	got := values(t, a, "pack_voltage", "pack_current", "soc", "cell_temp_max", "run_state", "alarm_word",
		"energy_total", "grid_frequency", "ambient_temp", "contactor_closed", "no_such_entry")
	for name, want := range map[string]string{
		"pack_voltage":   "752",
		"pack_current":   "125",
		"soc":            "65.5",
		"cell_temp_max":  "-10",
		"run_state":      "Running",
		"alarm_word":     "Cell over-voltage, Over-temperature",
		"energy_total":   "12345.6",
		"grid_frequency": "50.02",
		"ambient_temp":   "21.5",
	} {
		v := got[name]
		if v.Error != "" || !strings.Contains(v.Value, want) {
			t.Errorf("%s = %q (err %q), want it to contain %q", name, v.Value, v.Error, want)
		}
	}
	if v := got["contactor_closed"]; v.Error != "" || len(v.Raw) != 1 || v.Raw[0] != 1 {
		t.Errorf("contactor_closed = %+v", v)
	}
	if got["no_such_entry"].Error == "" {
		t.Error("unknown Entry gave no per-Entry error")
	}
}

func TestNothingWritesUntilUnlocked(t *testing.T) {
	s, port := startDemo(t)
	a := newTestApp(t, t.TempDir())
	if _, err := a.LoadMap(demoMap); err != nil {
		t.Fatal(err)
	}
	if err := a.Connect("127.0.0.1", port, 1); err != nil {
		t.Fatal(err)
	}
	defer a.Disconnect()

	if _, err := a.WriteEntry("power_setpoint", "-5"); err == nil {
		t.Fatal("WriteEntry succeeded while Read-only")
	}
	if err := a.Write("Holding Register", 30, []uint16{7}); err == nil {
		t.Fatal("raw Write succeeded while Read-only")
	}
	if s.HoldingRegisters[20] != 0 || s.HoldingRegisters[30] != 0 {
		t.Fatal("a refused write changed a register")
	}

	if err := a.SetWritesEnabled(true); err != nil {
		t.Fatal(err)
	}
	p, err := a.WriteEntry("power_setpoint", "-5")
	if err != nil {
		t.Fatalf("WriteEntry after unlock: %v", err)
	}
	if s.HoldingRegisters[20] != 0xFFFB || len(p.Words) != 1 || p.Words[0] != 0xFFFB {
		t.Fatalf("power_setpoint wrote %#x, preview %+v", s.HoldingRegisters[20], p)
	}
	if _, err := a.WriteEntry("soc", "1"); err == nil || !strings.Contains(err.Error(), "read-only") {
		t.Fatalf("WriteEntry(soc) err = %v, want read-only refusal", err)
	}
	if err := a.Write("Holding Register", 2, []uint16{1}); err == nil || !strings.Contains(err.Error(), "soc") {
		t.Fatalf("raw write into soc err = %v, want refusal naming soc", err)
	}
	if s.HoldingRegisters[2] != 655 {
		t.Fatal("refused raw write changed soc")
	}
	if _, err := a.WriteEntry("contactor_closed", "0"); err == nil || !strings.Contains(err.Error(), "read-only") {
		t.Fatalf("WriteEntry(contactor_closed) err = %v, want read-only refusal", err)
	}
	if s.Coils[0] != 1 {
		t.Fatal("refused coil write changed contactor_closed")
	}
	if _, err := a.WriteEntry("fan_enable", "1"); err != nil || s.Coils[1] != 1 {
		t.Fatalf("WriteEntry(fan_enable): err %v, coil %d", err, s.Coils[1])
	}
	check, err := a.CheckRawWrite("Holding Register", 30, 1)
	if err != nil || check.Refused || len(check.Unmapped) != 1 {
		t.Fatalf("CheckRawWrite(30) = %+v, %v", check, err)
	}
	if err := a.Write("Holding Register", 30, []uint16{7}); err != nil || s.HoldingRegisters[30] != 7 {
		t.Fatalf("unmapped raw write: err %v, reg %d", err, s.HoldingRegisters[30])
	}

	if err := a.Connect("127.0.0.1", port, 1); err != nil {
		t.Fatal(err)
	}
	if a.WritesEnabled() {
		t.Fatal("reconnect kept the Write unlock")
	}
}

func TestSavedDeviceReconnectsWithMapAfterRestart(t *testing.T) {
	_, port := startDemo(t)
	dir := t.TempDir()
	a := newTestApp(t, dir)
	if err := a.Connect("127.0.0.1", port, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := a.LoadMap(demoMap); err != nil {
		t.Fatal(err)
	}
	devices, err := a.ListDevices()
	if err != nil || len(devices) != 1 || devices[0].Map != "demo-bms.yaml" {
		t.Fatalf("ListDevices = %+v, %v", devices, err)
	}
	name := devices[0].Name
	if err := a.SaveDeviceViews(name, []ViewState{{Title: "Pack", Entries: []string{"soc"}, Rate: "1s"}}); err != nil {
		t.Fatal(err)
	}
	a.Disconnect()

	b := newTestApp(t, dir) // a restart
	res, err := b.ConnectDevice(name)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Disconnect()
	if res.Warning != "" || res.Map == nil || len(res.Device.Views) != 1 {
		t.Fatalf("ConnectDevice = %+v", res)
	}
	if got := b.GetWriteState().Device; got != name {
		t.Fatalf("WriteState.Device = %q, want %q", got, name)
	}
	if v := values(t, b, "soc")["soc"]; !strings.Contains(v.Value, "65.5") {
		t.Fatalf("soc after reconnect = %+v", v)
	}
	if devs, _ := b.ListDevices(); len(devs) != 1 {
		t.Fatalf("reconnect duplicated the device: %+v", devs)
	}

	b.Disconnect()
	if err := os.Rename(filepath.Join(dir, "maps", "demo-bms.yaml"), filepath.Join(dir, "moved.yaml")); err != nil {
		t.Fatal(err)
	}
	c := newTestApp(t, dir)
	res, err = c.ConnectDevice(name)
	if err != nil {
		t.Fatalf("ConnectDevice with a moved Map: %v", err)
	}
	defer c.Disconnect()
	if res.Warning == "" || res.Map != nil || !c.GetWriteState().Connected {
		t.Fatalf("moved Map: %+v", res)
	}
}

func TestMergedReadRejectedFallsBackToSingleReads(t *testing.T) {
	s, port := startDemo(t)
	// Like some BMSs: any holding-register read of more than one word gets
	// exception 2 (illegal data address).
	var multiReads atomic.Int32
	s.RegisterFunctionHandler(3, func(s *mbserver.Server, f mbserver.Framer) ([]byte, *mbserver.Exception) {
		if qty := mbserver.BytesToUint16(f.GetData()[2:4])[0]; qty > 1 {
			multiReads.Add(1)
			return []byte{}, &mbserver.IllegalDataAddress
		}
		return mbserver.ReadHoldingRegisters(s, f)
	})
	a := newTestApp(t, t.TempDir())
	if _, err := a.LoadMap(demoMap); err != nil {
		t.Fatal(err)
	}
	if err := a.Connect("127.0.0.1", port, 1); err != nil {
		t.Fatal(err)
	}
	defer a.Disconnect()

	for poll := 1; poll <= 2; poll++ {
		got := values(t, a, "pack_voltage", "pack_current")
		if v := got["pack_voltage"]; v.Error != "" || !strings.Contains(v.Value, "752") {
			t.Fatalf("poll %d pack_voltage = %+v", poll, v)
		}
		if v := got["pack_current"]; v.Error != "" || !strings.Contains(v.Value, "125") {
			t.Fatalf("poll %d pack_current = %+v", poll, v)
		}
	}
	if n := multiReads.Load(); n != 1 {
		t.Fatalf("server saw %d merged reads, want 1 (the second poll should read singly)", n)
	}
}

func TestUnitChangeDropsWriteUnlockAndSavedDevice(t *testing.T) {
	_, port := startDemo(t)
	a := newTestApp(t, t.TempDir())
	if err := a.Connect("127.0.0.1", port, 1); err != nil {
		t.Fatal(err)
	}
	defer a.Disconnect()
	if a.GetWriteState().Device == "" {
		t.Fatal("Connect did not record a Saved device")
	}
	if err := a.SetWritesEnabled(true); err != nil {
		t.Fatal(err)
	}

	if err := a.SetUnitId(1); err != nil { // same unit: nothing changes
		t.Fatal(err)
	}
	if !a.WritesEnabled() || a.GetWriteState().Device == "" {
		t.Fatal("re-setting the same unit dropped the unlock or the Saved device")
	}

	if err := a.SetUnitId(7); err != nil {
		t.Fatal(err)
	}
	ws := a.GetWriteState()
	if ws.WritesEnabled || ws.Device != "" || ws.Unit != 7 || !ws.Connected {
		t.Fatalf("after unit change WriteState = %+v, want unit 7, still connected, Read-only, no Saved device", ws)
	}
}
