package targets

import (
	"os"
	"path/filepath"
	"testing"

	"ModbusExplorer/internal/modbusmap"
)

func TestWriteRoundTripsAndStrictLoadAccepts(t *testing.T) {
	dir := t.TempDir()
	maps := filepath.Join(dir, "maps")
	if err := os.MkdirAll(maps, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(maps, "bms.yaml"), []byte("schema: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "targets.yaml")
	in := []Target{{Name: "bms", Address: "127.0.0.1:5020", Unit: 1, MapRef: "bms", Group: "rig"}}
	if err := Write(path, in); err != nil {
		t.Fatal(err)
	}
	f, _, err := Load(path, maps)
	if err != nil {
		t.Fatalf("strict Load rejected Write output: %v", err)
	}
	got := f.Targets[0]
	if got.Name != "bms" || got.Address != "127.0.0.1:5020" || got.Unit != 1 || got.MapRef != "bms" || got.Group != "rig" || got.MapPath == "" {
		t.Fatalf("round trip = %+v", got)
	}
}

func TestLoadLenientKeepsDevicesWithMissingOrNoMap(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "targets.yaml")
	in := []Target{
		{Name: "gone", Address: "10.0.0.1:502", Unit: 1, MapRef: "gone"},
		{Name: "raw", Address: "10.0.0.2:502", Unit: 2},
	}
	if err := Write(path, in); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Load(path, dir); err == nil {
		t.Fatal("strict Load accepted a missing map")
	}
	f, diags, err := LoadLenient(path, dir)
	if err != nil {
		t.Fatalf("LoadLenient: %v", err)
	}
	if len(f.Targets) != 2 || f.Targets[0].MapPath != "" || f.Targets[0].MapRef != "gone" {
		t.Fatalf("targets = %+v", f.Targets)
	}
	if len(diags) != 1 || diags[0].Level != modbusmap.LevelWarning {
		t.Fatalf("diags = %v", diags)
	}
}
