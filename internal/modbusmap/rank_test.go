package modbusmap_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"ModbusExplorer/internal/modbusmap"
)

// TestRank_addrKindOrdersByAddress covers the fixture case with no free
// words: addr:10-12 kind:hr returns the fixture's three entries, and
// since Rank has nothing to name-score them by, they come back in
// address order.
func TestRank_addrKindOrdersByAddress(t *testing.T) {
	doc := fixtureDoc(t)
	q, err := modbusmap.ParseQuery("addr:10-12 kind:hr")
	require.NoError(t, err)

	scored := modbusmap.Rank(q, doc.Registers)
	require.Len(t, scored, 3)
	var names []string
	for _, s := range scored {
		names = append(names, s.Entry.Name)
		assert.Equal(t, 0, s.Score, "no free words: no name score")
	}
	assert.Equal(t, []string{"grid_v", "power", "power_sf"}, names)
}

// TestRank_nameScoreTiers checks the ranker orders matches by name score
// -- exact > prefix > word boundary > subsequence -- then by address.
func TestRank_nameScoreTiers(t *testing.T) {
	path := writeMap(t, `schema: 1
registers:
  - {name: grid_voltage_avg, address: 3, kind: hr, type: U16}
  - {name: gtv, address: 2, kind: hr, type: U16}
  - {name: voltage, address: 1, kind: hr, type: U16}
  - {name: voltagex, address: 0, kind: hr, type: U16}
`)
	doc, diags, err := modbusmap.Load(path)
	require.NoError(t, err)
	require.Empty(t, diags)

	q, err := modbusmap.ParseQuery("voltage")
	require.NoError(t, err)

	scored := modbusmap.Rank(q, doc.Registers)
	require.Len(t, scored, 3, "gtv has no 'voltage' substring, so Match excludes it")

	var names []string
	for _, s := range scored {
		names = append(names, s.Entry.Name)
	}
	// exact ("voltage") > prefix ("voltagex") > word boundary
	// ("grid_voltage_avg", term prefixes the middle word).
	assert.Equal(t, []string{"voltage", "voltagex", "grid_voltage_avg"}, names)
	assert.Equal(t, 4, scored[0].Score, "exact")
	assert.Equal(t, 3, scored[1].Score, "prefix")
	assert.Equal(t, 2, scored[2].Score, "word boundary")
}

// TestRank_subsequenceTier checks a name that matches the query term only
// mid-word -- neither at the name's start (prefix) nor at a word boundary
// inside it -- still scores as a (trivial) subsequence match, the lowest
// tier above no match.
func TestRank_subsequenceTier(t *testing.T) {
	path := writeMap(t, `schema: 1
registers:
  - {name: avg_voltage, address: 0, kind: hr, type: U16}
  - {name: current, address: 1, kind: hr, type: U16}
`)
	doc, diags, err := modbusmap.Load(path)
	require.NoError(t, err)
	require.Empty(t, diags)

	// "oltage" sits inside the word "voltage", not at its start, so it
	// misses the exact, prefix and word-boundary tiers but still matches
	// (and scores) as a subsequence.
	q, err := modbusmap.ParseQuery("oltage")
	require.NoError(t, err)
	scored := modbusmap.Rank(q, doc.Registers)
	require.Len(t, scored, 1, "current has no 'oltage' substring, so Match excludes it")
	assert.Equal(t, "avg_voltage", scored[0].Entry.Name)
	assert.Equal(t, 1, scored[0].Score, "subsequence")
}

// TestRank_filtersNonMatches checks Rank excludes entries Query.Match
// rejects, not just re-orders every entry it was given.
func TestRank_filtersNonMatches(t *testing.T) {
	doc := fixtureDoc(t)
	q, err := modbusmap.ParseQuery("unit:V")
	require.NoError(t, err)

	scored := modbusmap.Rank(q, doc.Registers)
	require.Len(t, scored, 1)
	assert.Equal(t, "grid_v", scored[0].Entry.Name)
}
