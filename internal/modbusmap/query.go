package modbusmap

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Query is a parsed search query over a Document's entries, as issued by
// the map browser's query input (see PRD "Search & filtering" and
// CONTEXT.md's Browser entry). A Query is an implicit AND of every free
// word and qualifier it was built from; ParseQuery is the only way to
// build one.
type Query struct {
	raw     string
	words   []string // free words, lower-cased; also drive Rank's name score
	clauses []clause
}

// clause is one qualifier or /regex/ term in a Query.
type clause interface {
	match(e Entry) bool
}

// String returns the query text ParseQuery was given, for use as a view
// title.
func (q Query) String() string {
	return q.raw
}

// Match reports whether e satisfies every free word and qualifier in q. A
// Query with no clauses (an empty query) matches every entry. A verdict:
// term is not judged here (Match has no verdicts to consult) and accepts
// every entry, so Match yields the candidate set a verdict query reads;
// MatchWith applies the verdict.
func (q Query) Match(e Entry) bool {
	return q.MatchWith(e, nil)
}

// VerdictLookup returns the verdict status ("flag", "unconfirmed" or "ok")
// of the entry called name, or false while it has none (a pending entry).
// The status is a plain string so this package need not import
// internal/verify, which imports it.
type VerdictLookup func(name string) (status string, ok bool)

// MatchWith is Match with verdict: terms judged against lookup. An entry
// with no verdict (lookup reports false) fails a verdict: term. A nil lookup
// skips verdict: terms, as Match does.
func (q Query) MatchWith(e Entry, lookup VerdictLookup) bool {
	for _, c := range q.clauses {
		if vc, ok := c.(verdictClause); ok {
			if lookup == nil {
				continue
			}
			if !vc.matchWith(e, lookup) {
				return false
			}
			continue
		}
		if !c.match(e) {
			return false
		}
	}
	return true
}

// UsesVerdict reports whether q has a verdict: term, so that which entries
// it selects depends on what has been read.
func (q Query) UsesVerdict() bool {
	for _, c := range q.clauses {
		if _, ok := c.(verdictClause); ok {
			return true
		}
	}
	return false
}

// ParseQuery parses the map browser's query grammar: free words (case-
// insensitive substring over name, description, enum and bit labels;
// space-separated words are ANDed), the qualifiers unit: (exact, case-
// sensitive), kind:, type:, addr:N or addr:A-B, name:sub and name:^prefix
// (both case-insensitive, name only), verdict:flag, verdict:unconfirmed or
// verdict:ok (entries whose latest verify verdict is that status; see
// MatchWith), and /regex/ (RE2, over name and
// description). An unrecognised qualifier or a malformed value is a parse
// error naming the offending token.
func ParseQuery(text string) (Query, error) {
	tokens, err := tokenizeQuery(text)
	if err != nil {
		return Query{}, err
	}

	q := Query{raw: text}
	for _, tok := range tokens {
		if isRegexToken(tok) {
			c, err := newRegexClause(tok)
			if err != nil {
				return Query{}, err
			}
			q.clauses = append(q.clauses, c)
			continue
		}

		qualifier, value, isQualifier := splitQualifier(tok)
		if !isQualifier {
			word := strings.ToLower(tok)
			q.words = append(q.words, word)
			q.clauses = append(q.clauses, wordClause{value: word})
			continue
		}

		c, err := newQualifierClause(qualifier, value, tok)
		if err != nil {
			return Query{}, err
		}
		q.clauses = append(q.clauses, c)
	}
	return q, nil
}

// tokenizeQuery splits s on whitespace, except that a token starting with
// '/' runs to the next unescaped '/' so a regex term can contain spaces.
// An unterminated /regex/ token is a parse error.
func tokenizeQuery(s string) ([]string, error) {
	var tokens []string
	i, n := 0, len(s)
	for i < n {
		for i < n && isQuerySpace(s[i]) {
			i++
		}
		if i >= n {
			break
		}
		if s[i] == '/' {
			j := i + 1
			for j < n && s[j] != '/' {
				j++
			}
			if j >= n {
				return nil, fmt.Errorf("query: unterminated regex %q", s[i:])
			}
			tokens = append(tokens, s[i:j+1])
			i = j + 1
			continue
		}
		j := i
		for j < n && !isQuerySpace(s[j]) {
			j++
		}
		tokens = append(tokens, s[i:j])
		i = j
	}
	return tokens, nil
}

func isQuerySpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r'
}

// isRegexToken reports whether tok is a /regex/ term: at least two
// characters, delimited by '/' at both ends.
func isRegexToken(tok string) bool {
	return len(tok) >= 2 && tok[0] == '/' && tok[len(tok)-1] == '/'
}

func newRegexClause(tok string) (regexClause, error) {
	re, err := regexp.Compile(tok[1 : len(tok)-1])
	if err != nil {
		return regexClause{}, fmt.Errorf("query: invalid regex %q: %w", tok, err)
	}
	return regexClause{re: re}, nil
}

// splitQualifier splits tok into a qualifier name and value on its first
// ':'. isQualifier is false when tok has no ':', in which case tok is a
// free word rather than a qualifier attempt.
func splitQualifier(tok string) (qualifier, value string, isQualifier bool) {
	i := strings.IndexByte(tok, ':')
	if i < 0 {
		return "", "", false
	}
	return tok[:i], tok[i+1:], true
}

// newQualifierClause builds the clause for one qualifier:value token. tok
// is the original token, kept only for error messages.
func newQualifierClause(qualifier, value, tok string) (clause, error) {
	if value == "" {
		return nil, fmt.Errorf("query: %s: needs a value", tok)
	}

	switch strings.ToLower(qualifier) {
	case "unit":
		return unitClause{value: value}, nil
	case "kind":
		k := Kind(strings.ToLower(value))
		switch k {
		case KindHR, KindIR, KindCO, KindDI:
			return kindClause{kind: k}, nil
		default:
			return nil, fmt.Errorf("query: %s: unknown kind %q", tok, value)
		}
	case "type":
		t := Type(strings.ToUpper(value))
		if !t.valid() {
			return nil, fmt.Errorf("query: %s: unknown type %q", tok, value)
		}
		return typeClause{typ: t}, nil
	case "addr":
		return newAddrClause(value, tok)
	case "verdict":
		switch v := strings.ToLower(value); v {
		case "flag", "unconfirmed", "ok":
			return verdictClause{status: v}, nil
		default:
			return nil, fmt.Errorf("query: %s: unknown verdict %q (want flag, unconfirmed or ok)", tok, value)
		}
	case "name":
		if prefix, ok := strings.CutPrefix(value, "^"); ok {
			return namePrefixClause{value: strings.ToLower(prefix)}, nil
		}
		return nameSubClause{value: strings.ToLower(value)}, nil
	default:
		return nil, fmt.Errorf("query: unknown qualifier %q", tok)
	}
}

// newAddrClause parses an addr: value of the form "N" or "A-B" into an
// inclusive address range.
func newAddrClause(value, tok string) (addrClause, error) {
	lo, hi, ok := strings.Cut(value, "-")
	loAddr, err := strconv.ParseUint(lo, 10, 16)
	if err != nil {
		return addrClause{}, fmt.Errorf("query: %s: invalid address %q", tok, lo)
	}
	hiAddr := loAddr
	if ok {
		hiAddr, err = strconv.ParseUint(hi, 10, 16)
		if err != nil {
			return addrClause{}, fmt.Errorf("query: %s: invalid address %q", tok, hi)
		}
	}
	if hiAddr < loAddr {
		return addrClause{}, fmt.Errorf("query: %s: range end before start", tok)
	}
	return addrClause{lo: uint16(loAddr), hi: uint16(hiAddr)}, nil
}

// wordClause is one free word: a case-insensitive substring match over an
// entry's name, description, and any enum or bitfield label it carries.
// value is already lower-cased.
type wordClause struct {
	value string
}

func (c wordClause) match(e Entry) bool {
	if strings.Contains(strings.ToLower(e.Name), c.value) {
		return true
	}
	if strings.Contains(strings.ToLower(e.Description), c.value) {
		return true
	}
	if e.Enum != nil {
		for _, label := range e.Enum.Labels {
			if strings.Contains(strings.ToLower(label), c.value) {
				return true
			}
		}
	}
	if e.Bitfield != nil {
		for _, label := range e.Bitfield.Labels {
			if strings.Contains(strings.ToLower(label), c.value) {
				return true
			}
		}
	}
	return false
}

// unitClause matches an entry's Unit exactly, case-sensitively: "unit:v"
// does not match a "V" entry.
type unitClause struct {
	value string
}

func (c unitClause) match(e Entry) bool { return e.Unit == c.value }

// kindClause matches an entry's Kind.
type kindClause struct {
	kind Kind
}

func (c kindClause) match(e Entry) bool { return e.Kind == c.kind }

// typeClause matches an entry's Type.
type typeClause struct {
	typ Type
}

func (c typeClause) match(e Entry) bool { return e.Type == c.typ }

// addrClause matches an entry whose register range [Address, Address+Words)
// overlaps the inclusive [lo, hi] range from addr:N or addr:A-B.
type addrClause struct {
	lo, hi uint16
}

func (c addrClause) match(e Entry) bool {
	words := e.Words()
	if words < 1 {
		words = 1
	}
	start := e.Address
	end := e.Address + uint16(words) - 1
	return start <= c.hi && end >= c.lo
}

// namePrefixClause matches name:^prefix: a case-insensitive prefix match
// over an entry's name only. value is already lower-cased.
type namePrefixClause struct {
	value string
}

func (c namePrefixClause) match(e Entry) bool {
	return strings.HasPrefix(strings.ToLower(e.Name), c.value)
}

// nameSubClause matches name:sub: a case-insensitive substring match over
// an entry's name only. value is already lower-cased.
type nameSubClause struct {
	value string
}

func (c nameSubClause) match(e Entry) bool {
	return strings.Contains(strings.ToLower(e.Name), c.value)
}

// regexClause matches a /regex/ term against an entry's name or
// description.
type regexClause struct {
	re *regexp.Regexp
}

func (c regexClause) match(e Entry) bool {
	return c.re.MatchString(e.Name) || c.re.MatchString(e.Description)
}

// verdictClause matches verdict:flag|unconfirmed|ok against a verdict
// lookup. status is already lower-cased.
type verdictClause struct {
	status string
}

// match accepts every entry: without a lookup there is no verdict to judge.
func (c verdictClause) match(Entry) bool { return true }

func (c verdictClause) matchWith(e Entry, lookup VerdictLookup) bool {
	status, ok := lookup(e.Name)
	return ok && status == c.status
}
