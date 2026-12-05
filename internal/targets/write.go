package targets

import (
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// fileYAML and targetYAML are the schema-1 keys, in the order Write emits them.
type fileYAML struct {
	Schema  int          `yaml:"schema"`
	Targets []targetYAML `yaml:"targets"`
}

type targetYAML struct {
	Name    string `yaml:"name"`
	Address string `yaml:"address"`
	Unit    uint8  `yaml:"unit"`
	Map     string `yaml:"map,omitempty"`
	Group   string `yaml:"group,omitempty"`
}

// Write saves targets to path as a schema-1 Targets file, writing only schema
// keys. A target's map is written as MapRef. It writes to a temporary file
// in the same directory and renames it, so a crash never leaves half a file.
func Write(path string, targets []Target) error {
	out := fileYAML{Schema: 1, Targets: make([]targetYAML, 0, len(targets))}
	for _, t := range targets {
		out.Targets = append(out.Targets, targetYAML{Name: t.Name, Address: t.Address, Unit: t.Unit, Map: t.MapRef, Group: t.Group})
	}
	data, err := yaml.Marshal(out)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".targets-*.yaml")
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
