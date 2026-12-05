package modbusmap

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Resolve turns a map name or path into a file path. nameOrPath is
// returned unchanged when it contains a path separator or ends in
// ".yaml"; otherwise it resolves to
// <UserConfigDir>/modbustui/maps/<name>.yaml, honouring XDG_CONFIG_HOME
// through os.UserConfigDir. Either way, the returned path is checked to
// exist; the error names the path Resolve tried.
func Resolve(nameOrPath string) (string, error) {
	if looksLikePath(nameOrPath) {
		if _, err := os.Stat(nameOrPath); err != nil {
			return "", fmt.Errorf("map %q not found: %w", nameOrPath, err)
		}
		return nameOrPath, nil
	}

	dir, err := Dir()
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, nameOrPath+".yaml")
	if _, err := os.Stat(path); err != nil {
		return "", fmt.Errorf("map %q not found at %s", nameOrPath, path)
	}
	return path, nil
}

// Dir is the one directory a bare map name resolves in,
// <UserConfigDir>/modbustui/maps, honouring XDG_CONFIG_HOME through
// os.UserConfigDir. Resolve and any caller offering the user a choice of
// maps go through it, so "where maps live" has a single definition.
func Dir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "modbustui", "maps"), nil
}

// Names lists the map names in Dir, sorted, with ".yaml" trimmed — exactly
// the names Resolve accepts. A missing directory lists nothing rather than
// failing: a session with no maps saved yet should still be offered an
// empty list, not an error.
func Names() ([]string, error) {
	dir, err := Dir()
	if err != nil {
		return nil, err
	}
	ents, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(ents))
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".yaml") {
			continue
		}
		names = append(names, strings.TrimSuffix(e.Name(), ".yaml"))
	}
	slices.Sort(names)
	return names, nil
}

// looksLikePath reports whether nameOrPath should be treated as a path
// rather than a bare map name: it names a directory (filepath.Base
// changes it) or ends in ".yaml".
func looksLikePath(nameOrPath string) bool {
	return filepath.Base(nameOrPath) != nameOrPath || strings.HasSuffix(nameOrPath, ".yaml")
}
