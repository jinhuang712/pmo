package views

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/jinhuang712/pmo/internal/index"
)

// FindOpts says what to search for and where.
type FindOpts struct {
	Text  string
	Kinds []string
	In    string
	Limit int
	// Tables are the tables of the search, made ahead by StartSearch, or nil to make them now.
	Tables *Tables
}

// Hit is an item that holds the words searched for.
type Hit struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Title   string `json:"title"`
	Snippet string `json:"snippet"`
}

// DefaultLimit is how many hits a search returns when it is not told.
const DefaultLimit = 20

// The weights of the title, the summary and the body in the rank of a hit.
const (
	titleWeight   = 10.0
	summaryWeight = 5.0
	bodyWeight    = 1.0
)

// query is the words of the text searched for, apart by what finds them: the words of the languages that a
// space parts, which the full-text table finds as prefixes, and the words of the languages that it does not part,
// such as Chinese, which are found as pieces of the text.
type query struct {
	words []string // lowercase words of letters and digits
	runs  []string // lowercase runs of characters of a language with no spaces
}

// parseQuery reads the text as plain words. A quote, an operator or any other mark only parts words, so that no
// text can be a syntax error of the search.
func parseQuery(text string) query {
	var b queryBuilder
	for _, r := range strings.ToLower(text) {
		switch {
		case isUnspaced(r):
			b.take(&b.word, &b.q.words)
			b.run.WriteRune(r)
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.take(&b.run, &b.q.runs)
			b.word.WriteRune(r)
		default:
			b.take(&b.word, &b.q.words)
			b.take(&b.run, &b.q.runs)
		}
	}
	b.take(&b.word, &b.q.words)
	b.take(&b.run, &b.q.runs)
	return b.q
}

// queryBuilder collects the word and the run that are being read.
type queryBuilder struct {
	q         query
	word, run strings.Builder
}

// take ends what is being read, and keeps it in the list when it is not empty.
func (b *queryBuilder) take(cur *strings.Builder, list *[]string) {
	if cur.Len() > 0 {
		*list = append(*list, cur.String())
		cur.Reset()
	}
}

// isUnspaced reports whether a character is of a script whose words are not parted by spaces.
func isUnspaced(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul, unicode.Thai)
}

func (q query) empty() bool { return len(q.words) == 0 && len(q.runs) == 0 }

// match writes the words as the match expression of the full-text table: each word a quoted prefix, all of them required.
func (q query) match() string {
	parts := make([]string, len(q.words))
	for i, w := range q.words {
		parts[i] = `"` + w + `"*`
	}
	return strings.Join(parts, " ")
}

// Find searches the titles, the summaries and the bodies. The full-text table is made now, in memory, from the
// items, and thrown away after.
func Find(x *index.Index, o FindOpts) ([]Hit, error) {
	q := parseQuery(o.Text)
	if q.empty() {
		return nil, nil
	}
	rows, err := x.List(index.Filter{Kinds: o.Kinds, In: o.In})
	if err != nil {
		return nil, err
	}
	bodies, err := x.Bodies()
	if err != nil {
		return nil, err
	}
	ids, err := search(rows, bodies, q, o.Tables)
	if err != nil {
		return nil, err
	}
	byID := map[string]index.Row{}
	for _, r := range rows {
		byID[r.ID] = r
	}
	limit := o.Limit
	if limit <= 0 {
		limit = DefaultLimit
	}
	var hits []Hit
	for _, id := range ids {
		if r, ok := byID[id]; ok && len(hits) < limit {
			hits = append(hits, Hit{ID: r.ID, Kind: r.Kind, Title: r.Title, Snippet: snippet(q, r, bodies[r.ID])})
		}
	}
	return hits, nil
}

func weight(w float64) string { return fmt.Sprintf("%g", w) }
