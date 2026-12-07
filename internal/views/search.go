package views

import (
	"context"
	"database/sql"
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
	ids, err := search(rows, bodies, q)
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

// search makes the table of the items and asks it for the best first.
func search(rows []index.Row, bodies map[string]string, q query) ([]string, error) {
	db, err := openSearch(rows, bodies)
	if err != nil {
		return nil, err
	}
	defer func() { _ = db.Close() }()
	return rankedIDs(db, q)
}

// openSearch makes the table that is searched: the full-text table, and a plain one for the languages it cannot part.
func openSearch(rows []index.Row, bodies map[string]string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	ctx := context.Background()
	if _, err := db.ExecContext(ctx, `
	  CREATE VIRTUAL TABLE fts USING fts5(id UNINDEXED, title, summary, body);
	  CREATE TABLE plain (id TEXT PRIMARY KEY, text TEXT NOT NULL, title TEXT NOT NULL, summary TEXT NOT NULL)`); err != nil {
		_ = db.Close()
		return nil, err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	for _, r := range rows {
		body := bodies[r.ID]
		if _, err := tx.ExecContext(ctx, `INSERT INTO fts VALUES (?,?,?,?)`, r.ID, r.Title, r.Summary, body); err != nil {
			_ = tx.Rollback()
			_ = db.Close()
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO plain VALUES (?,?,?,?)`, r.ID,
			strings.ToLower(r.Title+"\n"+r.Summary+"\n"+body), strings.ToLower(r.Title), strings.ToLower(r.Summary)); err != nil {
			_ = tx.Rollback()
			_ = db.Close()
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

// rankedIDs finds the items that hold every word and every run, best first. The words go to the full-text table,
// which ranks them by bm25 with the title above the summary above the body; the runs are looked for as pieces of
// the text, and an item with a run in its title comes before one with it in its summary, and before one with it in its body.
func rankedIDs(db *sql.DB, q query) ([]string, error) {
	var args []any
	sqlText := `SELECT p.id FROM plain p`
	var where []string
	order := `p.id`
	if len(q.words) > 0 {
		sqlText = `SELECT p.id FROM fts JOIN plain p ON p.id = fts.id`
		where = append(where, `fts MATCH ?`)
		args = append(args, q.match())
		order = `bm25(fts, 0.0, ` + weight(titleWeight) + `, ` + weight(summaryWeight) + `, ` + weight(bodyWeight) + `), p.id`
	}
	var runScore []string
	for _, run := range q.runs {
		where = append(where, `instr(p.text, ?) > 0`)
		args = append(args, run)
		runScore = append(runScore, `(instr(p.title, ?) > 0) * 2 + (instr(p.summary, ?) > 0)`)
	}
	if len(q.words) == 0 {
		order = `(` + strings.Join(runScore, ` + `) + `) DESC, p.id`
		for _, run := range q.runs {
			args = append(args, run, run)
		}
	}
	rs, err := db.QueryContext(context.Background(), sqlText+` WHERE `+strings.Join(where, ` AND `)+` ORDER BY `+order, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rs.Close() }()
	var ids []string
	for rs.Next() {
		var id string
		if err := rs.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rs.Err()
}

func weight(w float64) string { return fmt.Sprintf("%g", w) }
