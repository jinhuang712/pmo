package views

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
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

// search makes the tables that the query needs and asks them for the best first. The items get a number in the
// order of their IDs, so that items of the same rank come in that order.
func search(rows []index.Row, bodies map[string]string, q query) ([]string, error) {
	ids := make([]string, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	slices.Sort(ids)
	byID := make(map[string]index.Row, len(rows))
	for _, r := range rows {
		byID[r.ID] = r
	}
	db, err := openSearch(searched{ids: ids, byID: byID, bodies: bodies, q: q})
	if err != nil {
		return nil, err
	}
	defer func() { _ = db.Close() }()
	nums, err := rankedNums(db, q)
	if err != nil {
		return nil, err
	}
	out := make([]string, len(nums))
	for i, n := range nums {
		out[i] = ids[n-1]
	}
	return out, nil
}

// openSearch makes the tables that the query needs: the full-text table for its words, and a plain one for the
// languages that the full-text table cannot part. The full-text table keeps no copy of the text, since the
// snippets are made from the items.
func openSearch(in searched) (*sql.DB, error) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := in.fill(db); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

// searched is what a search goes through: the items, numbered in the order of their IDs, and the query.
type searched struct {
	ids    []string
	byID   map[string]index.Row
	bodies map[string]string
	q      query
}

// fill makes the tables and puts the items in them.
func (in searched) fill(db *sql.DB) error {
	ctx := context.Background()
	if _, err := db.ExecContext(ctx, `
	  CREATE VIRTUAL TABLE fts USING fts5(title, summary, body, content='');
	  CREATE TABLE plain (num INTEGER PRIMARY KEY, text TEXT NOT NULL, title TEXT NOT NULL, summary TEXT NOT NULL)`); err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	for i := range in.ids {
		if err := in.insert(ctx, tx, i); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

// insert puts item i in the tables that the query needs, by its number.
func (in searched) insert(ctx context.Context, tx *sql.Tx, i int) error {
	num, r, body, q := i+1, in.byID[in.ids[i]], in.bodies[in.ids[i]], in.q
	if len(q.words) > 0 {
		if _, err := tx.ExecContext(ctx, `INSERT INTO fts (rowid, title, summary, body) VALUES (?,?,?,?)`, num, r.Title, r.Summary, body); err != nil {
			return err
		}
	}
	if len(q.runs) == 0 {
		return nil
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO plain VALUES (?,?,?,?)`, num,
		strings.ToLower(r.Title+"\n"+r.Summary+"\n"+body), strings.ToLower(r.Title), strings.ToLower(r.Summary))
	return err
}

// rankedNums finds the items that hold every word and every run, best first, by their numbers. The words go to the
// full-text table, which ranks them by bm25 with the title above the summary above the body; the runs are looked for
// as pieces of the text, and an item with a run in its title comes before one with it in its summary, and before one
// with it in its body.
func rankedNums(db *sql.DB, q query) ([]int, error) {
	var args []any
	sqlText, num := `SELECT p.num FROM plain p`, `p.num`
	var where []string
	order := num
	if len(q.words) > 0 {
		sqlText, num = `SELECT fts.rowid FROM fts`, `fts.rowid`
		if len(q.runs) > 0 {
			sqlText += ` JOIN plain p ON p.num = fts.rowid`
		}
		where = append(where, `fts MATCH ?`)
		args = append(args, q.match())
		order = `bm25(fts, ` + weight(titleWeight) + `, ` + weight(summaryWeight) + `, ` + weight(bodyWeight) + `), ` + num
	}
	var runScore []string
	for _, run := range q.runs {
		where = append(where, `instr(p.text, ?) > 0`)
		args = append(args, run)
		runScore = append(runScore, `(instr(p.title, ?) > 0) * 2 + (instr(p.summary, ?) > 0)`)
	}
	if len(q.words) == 0 {
		order = `(` + strings.Join(runScore, ` + `) + `) DESC, p.num`
		for _, run := range q.runs {
			args = append(args, run, run)
		}
	}
	rs, err := db.QueryContext(context.Background(), sqlText+` WHERE `+strings.Join(where, ` AND `)+` ORDER BY `+order, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rs.Close() }()
	var nums []int
	for rs.Next() {
		var n int
		if err := rs.Scan(&n); err != nil {
			return nil, err
		}
		nums = append(nums, n)
	}
	return nums, rs.Err()
}

func weight(w float64) string { return fmt.Sprintf("%g", w) }
