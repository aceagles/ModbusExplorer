// Package targets loads a Targets file: the YAML list of devices a fleet
// `map verify --targets` checks.
//
// Schema (schema: 1):
//
//	schema: 1
//	targets:
//	  - name: inverter-1        # required, unique
//	    address: 10.0.0.5:502   # required, host:port
//	    unit: 1                 # required, Modbus unit id 0-255
//	    map: sma.yaml           # required, see below
//	    group: site-a           # optional
//
// Unit is required, not defaulted: the unit id is part of what identifies a
// device on a gateway, and a silent default of 1 would verify the wrong
// device without any diagnostic.
//
// Map resolution. If map contains a path separator or ends in .yaml/.yml,
// it is a path: it is taken relative to the Targets file's directory (an
// absolute path is used as is) and used if the file exists. Otherwise, or
// if that file does not exist, it is looked up in the maps directory the
// caller passes to Load: a name N resolves to <mapsDir>/N.yaml, and a value
// already ending in .yaml/.yml to <mapsDir>/<value>. This is the same
// naming rule as modbusmap.Resolve. The resolved path is made absolute and
// checked to exist; the map itself is not parsed here.
package targets

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"ModbusExplorer/internal/modbusmap"
	"gopkg.in/yaml.v3"
)

// Target is one device in a Targets file.
type Target struct {
	Name    string
	Address string // host:port
	Unit    uint8
	MapPath string // absolute path of the resolved map file; empty when unresolved (LoadLenient only)
	MapRef  string // the map value as written in the file; empty when absent (LoadLenient only)
	Group   string // empty when unset
	Line    int    // line of the target's entry in the file
}

// File is a loaded Targets file.
type File struct {
	Path    string
	Targets []Target
}

// Load reads path as a schema-1 Targets file. mapsDir is where a bare map
// name resolves; empty means no named maps exist. Diagnostics are the same
// type modbusmap.Load returns, one per problem at the offending line; err
// is set whenever any diagnostic is an error. Load returns every target it
// could build so a caller can report all problems in one pass.
func Load(path, mapsDir string) (File, []modbusmap.Diagnostic, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return File{}, nil, err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return File{}, nil, err
	}
	return loadData(path, abs, data, mapsDir, false)
}

// LoadLenient is Load for ModbusExplorer's Saved devices: map is optional,
// and a map that does not resolve is a warning on that target (MapPath
// empty, MapRef kept) rather than an error that hides every device. A file
// in which every target has a resolvable map loads the same way in both.
func LoadLenient(path, mapsDir string) (File, []modbusmap.Diagnostic, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return File{}, nil, err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return File{}, nil, err
	}
	return loadData(path, abs, data, mapsDir, true)
}

func loadData(path, abs string, data []byte, mapsDir string, lenient bool) (File, []modbusmap.Diagnostic, error) {
	l := &loader{path: path, dir: filepath.Dir(abs), mapsDir: mapsDir, lenient: lenient}
	f := File{Path: path, Targets: l.parse(data)}
	if l.errors == 0 {
		return f, l.diags, nil
	}
	return f, l.diags, fmt.Errorf("%s: %d error(s)", path, l.errors)
}

type loader struct {
	path, dir, mapsDir string
	lenient            bool
	diags              []modbusmap.Diagnostic
	errors             int
}

func (l *loader) warn(line int, format string, args ...any) {
	l.diags = append(l.diags, modbusmap.Diagnostic{File: l.path, Line: line, Level: modbusmap.LevelWarning, Message: fmt.Sprintf(format, args...)})
}

func (l *loader) fatal(line int, format string, args ...any) {
	l.diags = append(l.diags, modbusmap.Diagnostic{File: l.path, Line: line, Level: modbusmap.LevelError, Message: fmt.Sprintf(format, args...)})
	l.errors++
}

func (l *loader) parse(data []byte) []Target {
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		l.fatal(1, "invalid YAML: %s", err)
		return nil
	}
	if len(root.Content) == 0 {
		l.fatal(1, "empty targets file")
		return nil
	}
	top := root.Content[0]
	if top.Kind != yaml.MappingNode {
		l.fatal(top.Line, "targets file must be a YAML mapping")
		return nil
	}

	if n := field(top, "schema"); n == nil {
		l.fatal(top.Line, "missing schema (want schema: 1)")
	} else if v, err := strconv.Atoi(n.Value); err != nil || v != 1 {
		l.fatal(n.Line, "unknown schema %q (want schema: 1)", n.Value)
	}

	list := field(top, "targets")
	if list == nil {
		l.fatal(top.Line, "missing targets list")
		return nil
	}
	if list.Kind != yaml.SequenceNode {
		l.fatal(list.Line, "targets must be a list")
		return nil
	}

	var out []Target
	seen := map[string]int{}
	for _, item := range list.Content {
		t := l.parseTarget(item)
		if t.Name != "" {
			if first, dup := seen[t.Name]; dup {
				l.fatal(fieldLine(item, "name"), "duplicate target name %q (first at line %d)", t.Name, first)
			} else {
				seen[t.Name] = fieldLine(item, "name")
			}
		}
		out = append(out, t)
	}
	return out
}

func (l *loader) parseTarget(item *yaml.Node) Target {
	t := Target{Line: item.Line}
	if item.Kind != yaml.MappingNode {
		l.fatal(item.Line, "target must be a mapping")
		return t
	}
	required := []string{"name", "address", "unit", "map"}
	if l.lenient {
		required = required[:3]
	}
	for _, key := range required {
		if field(item, key) == nil {
			l.fatal(item.Line, "target is missing %s", key)
		}
	}

	if n := field(item, "name"); n != nil {
		if strings.TrimSpace(n.Value) == "" {
			l.fatal(n.Line, "target name is empty")
		} else {
			t.Name = n.Value
		}
	}
	if n := field(item, "address"); n != nil {
		if err := checkAddress(n.Value); err != nil {
			l.fatal(n.Line, "bad address %q: %s", n.Value, err)
		} else {
			t.Address = n.Value
		}
	}
	if n := field(item, "unit"); n != nil {
		u, err := strconv.ParseUint(n.Value, 10, 8)
		if err != nil {
			l.fatal(n.Line, "bad unit %q (want an integer 0-255)", n.Value)
		} else {
			t.Unit = uint8(u)
		}
	}
	if n := field(item, "map"); n != nil {
		t.MapRef = n.Value
		if p, err := l.resolveMap(n.Value); err != nil {
			if l.lenient {
				l.warn(n.Line, "%s", err)
			} else {
				l.fatal(n.Line, "%s", err)
			}
		} else {
			t.MapPath = p
		}
	}
	if n := field(item, "group"); n != nil {
		t.Group = n.Value
	}
	return t
}

// checkAddress accepts host:port with a non-empty host and a port 1-65535.
func checkAddress(addr string) error {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("want host:port")
	}
	if host == "" {
		return fmt.Errorf("empty host")
	}
	p, err := strconv.Atoi(port)
	if err != nil || p < 1 || p > 65535 {
		return fmt.Errorf("port must be 1-65535")
	}
	return nil
}

// resolveMap applies the rule in the package doc and returns an absolute path.
func (l *loader) resolveMap(m string) (string, error) {
	if strings.TrimSpace(m) == "" {
		return "", fmt.Errorf("map is empty")
	}
	isPath := strings.ContainsAny(m, `/\`) || strings.HasSuffix(m, ".yaml") || strings.HasSuffix(m, ".yml")
	if isPath {
		p := m
		if !filepath.IsAbs(p) {
			p = filepath.Join(l.dir, p)
		}
		if isFile(p) {
			return p, nil
		}
	}
	if l.mapsDir == "" {
		return "", fmt.Errorf("map %q not found (no maps directory)", m)
	}
	name := m
	if !strings.HasSuffix(m, ".yaml") && !strings.HasSuffix(m, ".yml") {
		name += ".yaml"
	}
	p := filepath.Join(l.mapsDir, name)
	if !isFile(p) {
		return "", fmt.Errorf("map %q not found relative to the targets file or at %s", m, p)
	}
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	return p, nil
}

func isFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func field(n *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i+1]
		}
	}
	return nil
}

func fieldLine(n *yaml.Node, key string) int {
	if v := field(n, key); v != nil {
		return v.Line
	}
	return n.Line
}
