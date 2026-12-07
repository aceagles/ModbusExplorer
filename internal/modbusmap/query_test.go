package modbusmap_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"ModbusExplorer/internal/modbusmap"
)

// fixtureDoc mirrors the mbtest fixture device's HR10-12 layout (see
// internal/mbtest/fixture.go's doc comment) as a Document, for tests that
// don't need the full cmd/modbustui/testdata/maps/fixture.yaml: HR10
// grid_v (U16, unit V), HR11 power (I16, scaled by HR12's SF), HR12 the
// scale factor for power.
func fixtureDoc(t *testing.T) modbusmap.Document {
	t.Helper()
	path := writeMap(t, `schema: 1
registers:
  - {name: grid_v, address: 10, kind: hr, type: U16, multiplier: 0.1, unit: V, description: "Grid line voltage"}
  - {name: power, address: 11, kind: hr, type: I16, scale_register: power_sf, unit: kW, description: "Active power output"}
  - {name: power_sf, address: 12, kind: hr, type: I16, description: "Scale factor for power"}
`)
	doc, diags, err := modbusmap.Load(path)
	require.NoError(t, err)
	require.Empty(t, diags)
	return doc
}

// TestMatch covers Query.Match's qualifiers and free words against the
// fixtureDoc entries: grid_v (HR10), power (HR11), power_sf (HR12).
func TestMatch(t *testing.T) {
	doc := fixtureDoc(t)
	grid, power, powerSF := doc.Registers[0], doc.Registers[1], doc.Registers[2]

	cases := []struct {
		name  string
		query string
		want  map[string]bool // entry name -> expected Match result; entries omitted are not checked
	}{
		{
			name:  "free words AND across name and description",
			query: "grid volt",
			want:  map[string]bool{"grid_v": true, "power": false, "power_sf": false},
		},
		{
			name:  "unit is exact and case-sensitive: unit:v does not match V",
			query: "unit:v",
			want:  map[string]bool{"grid_v": false},
		},
		{
			name:  "unit matches on exact case",
			query: "unit:V",
			want:  map[string]bool{"grid_v": true},
		},
		{
			name:  "addr:10-12 kind:hr returns the fixture's three entries",
			query: "addr:10-12 kind:hr",
			want:  map[string]bool{"grid_v": true, "power": true, "power_sf": true},
		},
		{
			name:  "addr:N is a single address",
			query: "addr:11",
			want:  map[string]bool{"grid_v": false, "power": true, "power_sf": false},
		},
		{
			name:  "kind excludes non-matching kind",
			query: "kind:ir",
			want:  map[string]bool{"grid_v": false, "power": false, "power_sf": false},
		},
		{
			name:  "type matches case-insensitively",
			query: "type:u16",
			want:  map[string]bool{"grid_v": true, "power": false},
		},
		{
			name:  "name:^prefix matches only a name prefix",
			query: "name:^power",
			want:  map[string]bool{"grid_v": false, "power": true, "power_sf": true},
		},
		{
			name:  "name:sub matches anywhere in the name",
			query: "name:_sf",
			want:  map[string]bool{"power": false, "power_sf": true},
		},
		{
			name:  "/regex/ over name: /grid_[vf]/ works",
			query: "/grid_[vf]/",
			want:  map[string]bool{"grid_v": true, "power": false, "power_sf": false},
		},
		{
			name:  "/regex/ over description",
			query: "/[Aa]ctive power/",
			want:  map[string]bool{"grid_v": false, "power": true},
		},
		{
			name:  "empty query matches everything",
			query: "",
			want:  map[string]bool{"grid_v": true, "power": true, "power_sf": true},
		},
	}

	byName := map[string]modbusmap.Entry{
		"grid_v": grid, "power": power, "power_sf": powerSF,
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			q, err := modbusmap.ParseQuery(tc.query)
			require.NoError(t, err)
			for name, want := range tc.want {
				assert.Equal(t, want, q.Match(byName[name]), "entry %s", name)
			}
		})
	}
}

func TestParseQuery_unknownQualifierIsParseError(t *testing.T) {
	_, err := modbusmap.ParseQuery("foo:bar")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "foo:bar", "parse errors name the bad token")
}

func TestParseQuery_errors(t *testing.T) {
	cases := []struct {
		name  string
		query string
	}{
		{"unknown qualifier", "foo:bar"},
		{"empty qualifier value", "unit:"},
		{"unterminated regex", "/grid_v"},
		{"invalid regex", "/[grid/"},
		{"non-numeric addr", "addr:abc"},
		{"non-numeric addr range end", "addr:10-abc"},
		{"addr range end before start", "addr:12-10"},
		{"unknown kind", "kind:xx"},
		{"unknown type", "type:xx"},
		{"unknown verdict", "verdict:maybe"},
		{"empty verdict", "verdict:"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := modbusmap.ParseQuery(tc.query)
			require.Error(t, err)
		})
	}
}

func TestParseQuery_stringReturnsRawText(t *testing.T) {
	q, err := modbusmap.ParseQuery("name:^power")
	require.NoError(t, err)
	assert.Equal(t, "name:^power", q.String())
}

// TestMatchWith_verdict covers the verdict: term: judged against a lookup,
// pending (no verdict) matching nothing, combined with other terms, and
// accepting every entry when there is no lookup.
func TestMatchWith_verdict(t *testing.T) {
	doc := fixtureDoc(t)
	grid, power, powerSF := doc.Registers[0], doc.Registers[1], doc.Registers[2]
	status := map[string]string{"grid_v": "flag", "power": "ok"} // power_sf is pending
	lookup := func(name string) (string, bool) {
		s, ok := status[name]
		return s, ok
	}

	cases := []struct {
		name  string
		query string
		want  map[string]bool
	}{
		{"flag", "verdict:flag", map[string]bool{"grid_v": true, "power": false, "power_sf": false}},
		{"ok", "verdict:ok", map[string]bool{"grid_v": false, "power": true, "power_sf": false}},
		{"unconfirmed matches nothing here", "verdict:unconfirmed", map[string]bool{"grid_v": false, "power": false, "power_sf": false}},
		{"value is case-insensitive", "verdict:FLAG", map[string]bool{"grid_v": true, "power": false}},
		{"with kind and unit", "kind:hr unit:V verdict:flag", map[string]bool{"grid_v": true, "power": false}},
		{"with a word that excludes", "power verdict:flag", map[string]bool{"grid_v": false, "power": false}},
		{"with a word that includes", "grid verdict:flag", map[string]bool{"grid_v": true}},
		{"plain query unaffected", "unit:V", map[string]bool{"grid_v": true, "power": false}},
	}
	byName := map[string]modbusmap.Entry{"grid_v": grid, "power": power, "power_sf": powerSF}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			q, err := modbusmap.ParseQuery(tc.query)
			require.NoError(t, err)
			for name, want := range tc.want {
				assert.Equal(t, want, q.MatchWith(byName[name], lookup), name)
			}
		})
	}

	t.Run("uses verdict", func(t *testing.T) {
		q, err := modbusmap.ParseQuery("kind:hr verdict:ok")
		require.NoError(t, err)
		assert.True(t, q.UsesVerdict())
		q, err = modbusmap.ParseQuery("kind:hr")
		require.NoError(t, err)
		assert.False(t, q.UsesVerdict())
	})

	t.Run("nil lookup and Match skip the term but keep the rest", func(t *testing.T) {
		q, err := modbusmap.ParseQuery("unit:V verdict:flag")
		require.NoError(t, err)
		assert.True(t, q.Match(grid))
		assert.False(t, q.Match(power))
		assert.True(t, q.MatchWith(grid, nil))
		assert.False(t, q.MatchWith(power, nil))
	})
}
