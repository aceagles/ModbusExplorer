package targets

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// load writes body next to a maps dir holding named.yaml and a sibling
// maps/local.yaml, then loads it.
func load(t *testing.T, body string) (File, string, string, error, []string) {
	t.Helper()
	root := t.TempDir()
	mapsDir := filepath.Join(root, "cfg")
	write(t, filepath.Join(mapsDir, "named.yaml"), "schema: 1\n")
	write(t, filepath.Join(root, "fleet", "maps", "local.yaml"), "schema: 1\n")
	p := filepath.Join(root, "fleet", "targets.yaml")
	write(t, p, body)
	f, diags, err := Load(p, mapsDir)
	var msgs []string
	for _, d := range diags {
		msgs = append(msgs, d.String())
	}
	return f, root, p, err, msgs
}

func TestLoadValid(t *testing.T) {
	f, root, _, err, msgs := load(t, `schema: 1
targets:
  - name: a
    address: 10.0.0.5:502
    unit: 1
    map: maps/local.yaml
    group: site
  - name: b
    address: plc.local:1502
    unit: 7
    map: named
`)
	if err != nil {
		t.Fatalf("err = %v, diags %v", err, msgs)
	}
	if len(f.Targets) != 2 {
		t.Fatalf("targets = %d", len(f.Targets))
	}
	a, b := f.Targets[0], f.Targets[1]
	if a.Name != "a" || a.Address != "10.0.0.5:502" || a.Unit != 1 || a.Group != "site" {
		t.Errorf("a = %+v", a)
	}
	if want := filepath.Join(root, "fleet", "maps", "local.yaml"); a.MapPath != want {
		t.Errorf("a.MapPath = %q, want %q", a.MapPath, want)
	}
	if want := filepath.Join(root, "cfg", "named.yaml"); b.MapPath != want {
		t.Errorf("b.MapPath = %q, want %q", b.MapPath, want)
	}
	if b.Unit != 7 || b.Group != "" {
		t.Errorf("b = %+v", b)
	}
}

func TestRelativeMapUsesTargetsDir(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "fleet", "m.yaml"), "schema: 1\n")
	p := filepath.Join(root, "fleet", "t.yaml")
	write(t, p, "schema: 1\ntargets:\n  - {name: a, address: h:1, unit: 1, map: m.yaml}\n")
	t.Chdir(t.TempDir()) // a different directory with no m.yaml
	f, _, err := Load(p, "")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(root, "fleet", "m.yaml"); f.Targets[0].MapPath != want {
		t.Errorf("MapPath = %q, want %q", f.Targets[0].MapPath, want)
	}
}

func TestInvalid(t *testing.T) {
	cases := []struct {
		name, body string
		line       int
		contains   string
	}{
		{"missing field", "schema: 1\ntargets:\n  - name: a\n    address: h:1\n    map: named\n", 3, "missing unit"},
		{"duplicate name", "schema: 1\ntargets:\n  - {name: a, address: h:1, unit: 1, map: named}\n  - {name: a, address: h:2, unit: 1, map: named}\n", 4, "duplicate target name"},
		{"bad address", "schema: 1\ntargets:\n  - name: a\n    address: nohostport\n    unit: 1\n    map: named\n", 4, "bad address"},
		{"bad port", "schema: 1\ntargets:\n  - name: a\n    address: h:99999\n    unit: 1\n    map: named\n", 4, "bad address"},
		{"unknown schema", "schema: 2\ntargets: []\n", 1, "unknown schema"},
		{"missing schema", "targets: []\n", 1, "missing schema"},
		{"unresolvable map", "schema: 1\ntargets:\n  - name: a\n    address: h:1\n    unit: 1\n    map: nope\n", 6, "not found"},
		{"unresolvable path", "schema: 1\ntargets:\n  - name: a\n    address: h:1\n    unit: 1\n    map: x/nope.yaml\n", 6, "not found"},
		{"bad unit", "schema: 1\ntargets:\n  - name: a\n    address: h:1\n    unit: 300\n    map: named\n", 5, "bad unit"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, p, err, msgs := load(t, tc.body)
			if err == nil {
				t.Fatal("want error")
			}
			if len(msgs) != 1 {
				t.Fatalf("diags = %v", msgs)
			}
			want := p + ":" + itoa(tc.line) + ": error: "
			if !strings.HasPrefix(msgs[0], want) || !strings.Contains(msgs[0], tc.contains) {
				t.Errorf("diag = %q, want prefix %q containing %q", msgs[0], want, tc.contains)
			}
		})
	}
}

func itoa(n int) string { return strconv.Itoa(n) }
