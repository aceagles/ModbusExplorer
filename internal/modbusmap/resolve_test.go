package modbusmap_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"ModbusExplorer/internal/modbusmap"
)

func TestResolve_byName(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)

	mapsDir := filepath.Join(configHome, "modbustui", "maps")
	require.NoError(t, os.MkdirAll(mapsDir, 0o755))
	want := filepath.Join(mapsDir, "pe-gen3.yaml")
	require.NoError(t, os.WriteFile(want, []byte("schema: 1\n"), 0o644))

	got, err := modbusmap.Resolve("pe-gen3")
	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestResolve_byPath(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "custom.yaml")
	require.NoError(t, os.WriteFile(path, []byte("schema: 1\n"), 0o644))

	got, err := modbusmap.Resolve(path)
	require.NoError(t, err)
	assert.Equal(t, path, got)
}

func TestResolve_missingByName(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)

	_, err := modbusmap.Resolve("no-such-map")
	require.Error(t, err)
	tried := filepath.Join(configHome, "modbustui", "maps", "no-such-map.yaml")
	assert.Contains(t, err.Error(), tried)
}

func TestResolve_missingByPath(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "gone.yaml")

	_, err := modbusmap.Resolve(path)
	require.Error(t, err)
	assert.Contains(t, err.Error(), path)
}
