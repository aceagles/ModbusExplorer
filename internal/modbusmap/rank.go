package modbusmap

import (
	"sort"
	"strings"
	"unicode"
)

// Name-match tiers Rank scores an entry's name against a query's free
// words: an exact name beats a prefix, which beats a match at a word
// boundary inside the name, which beats a same-order subsequence match
// (every substring is trivially a subsequence, so this tier also covers a
// mid-word substring hit like "oltage" in "avg_voltage"). Zero (scoreNone)
// is a query with no free words, or an entry Query.Match let through only
// because a word matched its description or an enum/bitfield label rather
// than its name.
const (
	scoreNone = iota
	scoreSubsequence
	scoreWordBoundary
	scorePrefix
	scoreExact
)

// Scored pairs an Entry with its Rank score; higher sorts first.
type Scored struct {
	Entry Entry
	Score int
}

// Rank filters entries to those query matches, then orders them by name
// score (see the score* constants), and by ascending Address among equal
// scores. It does not mutate entries.
func Rank(query Query, entries []Entry) []Scored {
	scored := make([]Scored, 0, len(entries))
	for _, e := range entries {
		if !query.Match(e) {
			continue
		}
		scored = append(scored, Scored{Entry: e, Score: nameScore(e.Name, query.words)})
	}
	sort.SliceStable(scored, func(i, j int) bool {
		if scored[i].Score != scored[j].Score {
			return scored[i].Score > scored[j].Score
		}
		return scored[i].Entry.Address < scored[j].Entry.Address
	})
	return scored
}

// nameScore returns the best tier any of terms reaches against name, or
// scoreNone when terms is empty.
func nameScore(name string, terms []string) int {
	if len(terms) == 0 {
		return scoreNone
	}
	lower := strings.ToLower(name)
	best := scoreNone
	for _, term := range terms {
		if term == "" {
			continue
		}
		if s := termScore(lower, term); s > best {
			best = s
		}
	}
	return best
}

// termScore scores one lower-cased free word against lowerName, itself
// already lower-cased.
func termScore(lowerName, term string) int {
	switch {
	case lowerName == term:
		return scoreExact
	case strings.HasPrefix(lowerName, term):
		return scorePrefix
	case matchesWordBoundary(lowerName, term):
		return scoreWordBoundary
	case isSubsequence(lowerName, term):
		return scoreSubsequence
	default:
		return scoreNone
	}
}

// matchesWordBoundary reports whether term prefixes one of lowerName's
// words, where a word is a run of letters/digits split on everything
// else (_, -, ., space, ...). This catches "voltage" inside
// "grid_voltage_avg" that a whole-name prefix match would miss.
func matchesWordBoundary(lowerName, term string) bool {
	words := strings.FieldsFunc(lowerName, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	for _, word := range words {
		if strings.HasPrefix(word, term) {
			return true
		}
	}
	return false
}

// isSubsequence reports whether term's runes appear in name in order,
// not necessarily contiguously.
func isSubsequence(name, term string) bool {
	want := []rune(term)
	i := 0
	for _, r := range name {
		if i >= len(want) {
			break
		}
		if r == want[i] {
			i++
		}
	}
	return i == len(want)
}
