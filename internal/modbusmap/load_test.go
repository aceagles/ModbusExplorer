package modbusmap_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"ModbusExplorer/internal/modbusmap"
)

// writeMap writes src to a fresh map.yaml under t.TempDir and returns its
// path.
func writeMap(t *testing.T, src string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "map.yaml")
	require.NoError(t, os.WriteFile(path, []byte(src), 0o644))
	return path
}

// onlyError loads path and asserts diags holds exactly one LevelError
// diagnostic, at wantLine, and that Load's error is non-nil.
func onlyError(t *testing.T, path string, wantLine int) {
	t.Helper()
	_, diags, err := modbusmap.Load(path)
	require.Error(t, err)
	var errs []modbusmap.Diagnostic
	for _, d := range diags {
		if d.Level == modbusmap.LevelError {
			errs = append(errs, d)
		}
	}
	require.Len(t, errs, 1, "diagnostics: %v", diags)
	assert.Equal(t, wantLine, errs[0].Line, "diagnostic: %s", errs[0])
}

func TestLoad_valid(t *testing.T) {
	path := writeMap(t, `schema: 1
registers:
  - {name: foo, address: 0, kind: hr, type: U16}
`)
	doc, diags, err := modbusmap.Load(path)
	require.NoError(t, err)
	assert.Empty(t, diags)
	require.Len(t, doc.Registers, 1)
	assert.Equal(t, "foo", doc.Registers[0].Name)
	assert.Equal(t, float64(1), doc.Registers[0].Multiplier)
	assert.Equal(t, modbusmap.AccessR, doc.Registers[0].Access)
}

func TestLoad(t *testing.T) {
	cases := []struct {
		name     string
		src      string
		wantLine int
	}{
		{
			name: "missing schema",
			src: `registers:
  - {name: foo, address: 0, kind: hr, type: U16}
`,
			wantLine: 1,
		},
		{
			name: "invalid schema",
			src: `schema: 2
registers:
  - {name: foo, address: 0, kind: hr, type: U16}
`,
			wantLine: 1,
		},
		{
			name: "unknown kind",
			src: `schema: 1
registers:
  - {name: foo, address: 0, kind: xx, type: U16}
`,
			wantLine: 3,
		},
		{
			name: "kind needs a type",
			src: `schema: 1
registers:
  - {name: foo, address: 0, kind: hr}
`,
			wantLine: 3,
		},
		{
			name: "unknown type",
			src: `schema: 1
registers:
  - {name: foo, address: 0, kind: hr, type: XX}
`,
			wantLine: 3,
		},
		{
			name: "type not valid for kind",
			src: `schema: 1
registers:
  - {name: foo, address: 0, kind: co, type: U16}
`,
			wantLine: 3,
		},
		{
			name: "STRING without length",
			src: `schema: 1
registers:
  - {name: foo, address: 0, kind: hr, type: STRING}
`,
			wantLine: 3,
		},
		{
			name: "length elsewhere",
			src: `schema: 1
registers:
  - {name: foo, address: 0, kind: hr, type: U16, length: 2}
`,
			wantLine: 3,
		},
		{
			name: "STRING length exceeds max read",
			src: `schema: 1
registers:
  - {name: foo, address: 0, kind: hr, type: STRING, length: 126}
`,
			wantLine: 3,
		},
		{
			name: "address out of range",
			src: `schema: 1
registers:
  - {name: foo, address: 70000, kind: hr, type: U16}
`,
			wantLine: 3,
		},
		{
			name: "multi-register entry overruns 65535",
			src: `schema: 1
registers:
  - {name: foo, address: 65535, kind: hr, type: U32}
`,
			wantLine: 3,
		},
		{
			name: "multiplier with scale_register",
			src: `schema: 1
registers:
  - {name: sf, address: 0, kind: hr, type: U16}
  - {name: foo, address: 1, kind: hr, type: U32, multiplier: 2, scale_register: sf}
`,
			wantLine: 4,
		},
		{
			name: "scale_register naming no entry",
			src: `schema: 1
registers:
  - {name: foo, address: 0, kind: hr, type: U16, scale_register: missing}
`,
			wantLine: 3,
		},
		{
			name: "multiplier 0",
			src: `schema: 1
registers:
  - {name: foo, address: 0, kind: hr, type: U16, multiplier: 0}
`,
			wantLine: 3,
		},
		{
			name: "duplicate register names",
			src: `schema: 1
registers:
  - {name: foo, address: 0, kind: hr, type: U16}
  - {name: foo, address: 1, kind: hr, type: U16}
`,
			wantLine: 4,
		},
		{
			name: "duplicate labels within an enum",
			src: `schema: 1
enums:
  st: {0: Idle, 1: Idle}
registers:
  - {name: foo, address: 0, kind: hr, type: U16, enum: st}
`,
			wantLine: 3,
		},
		{
			name: "duplicate labels within a bitfield",
			src: `schema: 1
bitfields:
  bf: {0: A, 1: A}
registers:
  - {name: foo, address: 0, kind: hr, type: U16, bitfield: bf}
`,
			wantLine: 3,
		},
		{
			name: "unknown enum reference",
			src: `schema: 1
registers:
  - {name: foo, address: 0, kind: hr, type: U16, enum: missing}
`,
			wantLine: 3,
		},
		{
			name: "unknown bitfield reference",
			src: `schema: 1
registers:
  - {name: foo, address: 0, kind: hr, type: U16, bitfield: missing}
`,
			wantLine: 3,
		},
		{
			name: "bit index beyond the type width",
			src: `schema: 1
registers:
  - {name: foo, address: 0, kind: hr, type: U16, bitfield: {20: Oops}}
`,
			wantLine: 3,
		},
		{
			name: "invalid defaults value: word_order",
			src: `schema: 1
defaults: {word_order: sideways}
registers:
  - {name: foo, address: 0, kind: hr, type: U16}
`,
			wantLine: 2,
		},
		{
			name: "invalid defaults value: default_poll",
			src: `schema: 1
defaults: {default_poll: 3s}
registers:
  - {name: foo, address: 0, kind: hr, type: U16}
`,
			wantLine: 2,
		},
		{
			name: "invalid defaults value: max_gap",
			src: `schema: 1
defaults: {max_gap: 200}
registers:
  - {name: foo, address: 0, kind: hr, type: U16}
`,
			wantLine: 2,
		},
		{
			name: "register entry needs a name",
			src: `schema: 1
registers:
  - {address: 0, kind: hr, type: U16}
`,
			wantLine: 3,
		},
		{
			name: "unknown access",
			src: `schema: 1
registers:
  - {name: foo, address: 0, kind: hr, type: U16, access: rx}
`,
			wantLine: 3,
		},
		{
			name: "invalid word_order override",
			src: `schema: 1
registers:
  - {name: foo, address: 0, kind: hr, type: U16, word_order: sideways}
`,
			wantLine: 3,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			onlyError(t, writeMap(t, tc.src), tc.wantLine)
		})
	}
}

func TestLoad_overlapIsWarningNotError(t *testing.T) {
	path := writeMap(t, `schema: 1
registers:
  - {name: a, address: 0, kind: hr, type: U16}
  - {name: b, address: 0, kind: hr, type: U16}
`)
	doc, diags, err := modbusmap.Load(path)
	require.NoError(t, err)
	require.Len(t, diags, 1)
	assert.Equal(t, modbusmap.LevelWarning, diags[0].Level)
	assert.Equal(t, 4, diags[0].Line)
	assert.Contains(t, diags[0].Message, "overlap")

	both := doc.EntriesAt(modbusmap.KindHR, 0)
	assert.Len(t, both, 2)
}

func TestLoad_scaleRegisterWidthWarning(t *testing.T) {
	path := writeMap(t, `schema: 1
registers:
  - {name: sf, address: 0, kind: hr, type: F32}
  - {name: val, address: 2, kind: hr, type: U16, scale_register: sf}
`)
	_, diags, err := modbusmap.Load(path)
	require.NoError(t, err)
	require.Len(t, diags, 1)
	assert.Equal(t, modbusmap.LevelWarning, diags[0].Level)
	assert.Equal(t, 4, diags[0].Line)
	assert.Contains(t, diags[0].Message, "single-register integer")
}

func TestLoad_stringLengthAtMaxIsAccepted(t *testing.T) {
	path := writeMap(t, `schema: 1
registers:
  - {name: foo, address: 0, kind: hr, type: STRING, length: 125}
`)
	doc, diags, err := modbusmap.Load(path)
	require.NoError(t, err)
	assert.Empty(t, diags)
	require.Len(t, doc.Registers, 1)
	assert.Equal(t, 125, doc.Registers[0].Length)
}

// TestLoad_metadataNonStringValueWarns covers the metadata fix directly
// rather than via a testdata/bad fixture: the golden-loop test in
// cmd/modbustui/mapcmd_test.go requires every testdata/bad fixture to exit
// 1, but a non-string metadata value is only ever a warning (ADR 0003: it's
// informational), so it belongs here instead.
func TestLoad_metadataNonStringValueWarns(t *testing.T) {
	cases := []struct {
		name    string
		src     string
		wantMsg string
	}{
		{
			name: "sequence value",
			src: `schema: 1
metadata:
  source: [a, b]
registers:
  - {name: foo, address: 0, kind: hr, type: U16}
`,
			wantMsg: `metadata "source" is a sequence; only string values are kept`,
		},
		{
			name: "mapping value",
			src: `schema: 1
metadata:
  source: {a: b}
registers:
  - {name: foo, address: 0, kind: hr, type: U16}
`,
			wantMsg: `metadata "source" is a mapping; only string values are kept`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc, diags, err := modbusmap.Load(writeMap(t, tc.src))
			require.NoError(t, err)
			require.Len(t, diags, 1)
			assert.Equal(t, modbusmap.LevelWarning, diags[0].Level)
			assert.Equal(t, 3, diags[0].Line)
			assert.Contains(t, diags[0].Message, tc.wantMsg)
			assert.NotContains(t, doc.Metadata, "source")
		})
	}
}

// TestLoad_metadataScalarValuesKeptAsString documents the pre-existing
// behavior for scalar metadata values: yaml.v3 decodes a non-string scalar
// (int, bool) into a string field by its literal text, and that is
// preserved as-is — only sequences and mappings are new warnings.
func TestLoad_metadataScalarValuesKeptAsString(t *testing.T) {
	path := writeMap(t, `schema: 1
metadata:
  name: gen3
  count: 5
  enabled: true
registers:
  - {name: foo, address: 0, kind: hr, type: U16}
`)
	doc, diags, err := modbusmap.Load(path)
	require.NoError(t, err)
	assert.Empty(t, diags)
	assert.Equal(t, map[string]string{"name": "gen3", "count": "5", "enabled": "true"}, doc.Metadata)
}

func TestLoad_caseOnlyNameWarning(t *testing.T) {
	path := writeMap(t, `schema: 1
registers:
  - {name: Foo, address: 0, kind: hr, type: U16}
  - {name: foo, address: 1, kind: hr, type: U16}
`)
	_, diags, err := modbusmap.Load(path)
	require.NoError(t, err)
	require.Len(t, diags, 1)
	assert.Equal(t, modbusmap.LevelWarning, diags[0].Level)
	assert.Equal(t, 4, diags[0].Line)
	assert.Contains(t, diags[0].Message, "only by case")
}

// TestLoad_range covers the optional per-entry range: [min, max].
func TestLoad_range(t *testing.T) {
	entry := func(extra string) string {
		return "schema: 1\nregisters:\n  - name: foo\n    address: 0\n    kind: hr\n    type: U16\n" + extra
	}
	valid := []struct {
		name string
		src  string
		want *[2]float64
	}{
		{"absent", entry(""), nil},
		{"integers", entry("    range: [0, 100]\n"), &[2]float64{0, 100}},
		{"negative floats", entry("    range: [-40.5, 85.25]\n"), &[2]float64{-40.5, 85.25}},
	}
	for _, tc := range valid {
		t.Run(tc.name, func(t *testing.T) {
			doc, diags, err := modbusmap.Load(writeMap(t, tc.src))
			require.NoError(t, err)
			assert.Empty(t, diags)
			require.Len(t, doc.Registers, 1)
			assert.Equal(t, tc.want, doc.Registers[0].Range)
		})
	}

	// All bad ranges are pinned to the range value's line (7).
	bad := map[string]string{
		"min above max":  "    range: [5, 1]\n",
		"min equals max": "    range: [3, 3]\n",
		"one number":     "    range: [5]\n",
		"three numbers":  "    range: [1, 2, 3]\n",
		"scalar":         "    range: 5\n",
		"mapping":        "    range: {min: 1, max: 2}\n",
		"non-numeric":    "    range: [a, 2]\n",
		"not finite":     "    range: [.nan, 2]\n",
		"empty":          "    range: []\n",
	}
	for name, extra := range bad {
		t.Run("bad "+name, func(t *testing.T) {
			onlyError(t, writeMap(t, entry(extra)), 7)
		})
	}
}
