package views

import (
	"context"
	"database/sql"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
)

// search makes the tables that the query needs and asks them for the best first. The items get a number in the
// order of their IDs, so that items of the same rank come in that order.
func search(rows []index.Row, bodies map[string]string, q query, t *Tables) ([]string, error) {
	ids := make([]string, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	slices.Sort(ids)
	byID := make(map[string]index.Row, len(rows))
	for _, r := range rows {
		byID[r.ID] = r
	}
	if t == nil {
		t = StartSearch()
		defer t.Close()
	}
	db, err := t.take()
	if err != nil {
		return nil, err
	}
	if err := (searched{ids: ids, byID: byID, bodies: bodies, q: q}).fill(db); err != nil {
		return nil, err
	}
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

// Tables are the tables of one search, made on a goroutine of their own: the full-text table for the words of the
// languages that a space parts, and a plain one for the languages that the full-text table cannot part. The
// full-text table keeps no copy of the text, since the snippets are made from the items.
type Tables struct {
	ready chan struct{}
	db    *sql.DB
	err   error
}

// StartSearch begins to make the tables of a search, so that the work of SQLite overlaps the reading of the store.
// The caller gives them to Find in FindOpts, and closes them after.
func StartSearch() *Tables {
	t := &Tables{ready: make(chan struct{})}
	go func() {
		defer close(t.ready)
		t.db, t.err = newTables()
	}()
	return t
}

// take waits for the tables.
func (t *Tables) take() (*sql.DB, error) {
	<-t.ready
	return t.db, t.err
}

// Close frees the tables.
func (t *Tables) Close() {
	if db, _ := t.take(); db != nil {
		_ = db.Close()
	}
}

// newTables opens a database in memory and makes the tables in it.
func newTables() (*sql.DB, error) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.ExecContext(context.Background(), `
	  CREATE VIRTUAL TABLE fts USING fts5(title, summary, body, content='');
	  CREATE TABLE plain (num INTEGER PRIMARY KEY, text TEXT NOT NULL, title TEXT NOT NULL, summary TEXT NOT NULL)`); err != nil {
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

// fill puts the items in the tables, with statements prepared once.
func (in searched) fill(db *sql.DB) error {
	ctx := context.Background()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := in.insertAll(ctx, tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// insertAll puts every item in the tables that the query needs, by its number.
func (in searched) insertAll(ctx context.Context, tx *sql.Tx) error {
	var st inserts
	defer func() { st.close() }()
	var err error
	if st.words, err = tx.PrepareContext(ctx, `INSERT INTO fts (rowid, title, summary, body) VALUES (?,?,?,?)`); err != nil {
		return err
	}
	if st.plain, err = tx.PrepareContext(ctx, `INSERT INTO plain VALUES (?,?,?,?)`); err != nil {
		return err
	}
	for i := range in.ids {
		if err := in.insert(ctx, st, i); err != nil {
			return err
		}
	}
	return nil
}

// inserts are the statements that put an item in the tables, prepared once.
type inserts struct{ words, plain *sql.Stmt }

func (st inserts) close() {
	for _, s := range []*sql.Stmt{st.words, st.plain} {
		if s != nil {
			_ = s.Close()
		}
	}
}

// insert puts item i in the tables that the query needs.
func (in searched) insert(ctx context.Context, st inserts, i int) error {
	r, body := in.byID[in.ids[i]], in.bodies[in.ids[i]]
	if len(in.q.words) > 0 {
		if _, err := st.words.ExecContext(ctx, i+1, r.Title, r.Summary, body); err != nil {
			return err
		}
	}
	if len(in.q.runs) == 0 {
		return nil
	}
	text := strings.ToLower(r.Title + "\n" + r.Summary + "\n" + body)
	_, err := st.plain.ExecContext(ctx, i+1, text, strings.ToLower(r.Title), strings.ToLower(r.Summary))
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
