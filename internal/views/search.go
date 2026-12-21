package views

import (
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
	Whole bool
	Refs  *Refs
}

// Hit is an item that holds the words searched for.
type Hit struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Title   string `json:"title"`
	Snippet string `json:"snippet"`
	// Replaced says what replaced it, when it is a decision or a design rule that another replaces.
	Replaced *index.Replaced `json:"replaced,omitempty"`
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
// space parts, which are found as prefixes of tokens, and the words of the languages that a space does not part,
// such as Chinese, which are found as pieces of the text.
type query struct {
	words []string     // lowercase words of letters and digits
	runs  []string     // lowercase runs of characters of a language with no spaces
	names *index.Index // set only when displaying snippets without IDs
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

// Find searches the titles, the summaries and the bodies. It gives the first hits up to the limit, and how many items match in all.
func Find(x *index.Index, o FindOpts) ([]Hit, int, error) {
	q := parseQuery(o.Text)
	if q.empty() {
		return nil, 0, nil
	}
	rows, err := x.List(index.Filter{Kinds: o.Kinds, In: o.In})
	if err != nil {
		return nil, 0, err
	}
	bodies, err := x.Bodies()
	if err != nil {
		return nil, 0, err
	}
	ids := search(rows, bodies, q)
	if o.Refs.Hides() {
		q.names = x
	}
	limit := o.Limit
	switch {
	case o.Whole:
		limit = len(ids)
	case limit <= 0:
		limit = DefaultLimit
	}
	var hits []Hit
	for _, id := range ids[:min(limit, len(ids))] {
		r, _, err := x.Get(id)
		if err != nil {
			return nil, 0, err
		}
		hits = append(hits, Hit{ID: r.ID, Kind: r.Kind, Title: r.Title, Snippet: snippet(q, r, bodies[r.ID])})
	}
	return hits, len(ids), nil
}
