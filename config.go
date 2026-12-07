package main

import (
	"os"
	"path/filepath"
)

// configDirEnv overrides the config folder, for tests and portable use.
const configDirEnv = "MODBUSEXPLORER_CONFIG_DIR"

// defaultConfigDir is <UserConfigDir>/ModbusExplorer (on Windows,
// %AppData%\ModbusExplorer), unless MODBUSEXPLORER_CONFIG_DIR is set.
func defaultConfigDir() string {
	if d := os.Getenv(configDirEnv); d != "" {
		return d
	}
	base, err := os.UserConfigDir()
	if err != nil {
		base = "."
	}
	return filepath.Join(base, "ModbusExplorer")
}

func (a *App) mapsDir() string     { return filepath.Join(a.configDir, "maps") }
func (a *App) targetsPath() string { return filepath.Join(a.configDir, "targets.yaml") }
func (a *App) statePath() string   { return filepath.Join(a.configDir, "device-state.json") }

// writeFileAtomic writes data to a temporary file beside path and renames
// it into place.
func writeFileAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), path)
}
