package index

// The checker in SQL that the checker in Go replaces, kept for the differential test only.

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
)

type legacy struct {
	*Index
	db *sql.DB
}

func (x legacy) sqlDB() (*sql.DB, error) { return x.db, x.db.PingContext(context.Background()) }

func (x legacy) checkItem(f itemFacts) []Problem { return checker{x.Index}.checkItem(f) }

func (x legacy) legacyPaths() ([]Problem, error) {
	items, err := x.heldPaths()
	return checker{x.Index}.pathProblemsOf(items), err
}

func legacyProblems(ix *Index) ([]Problem, error) {
	if err := ix.ensureRefs(); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return nil, err
	}
	defer func() { _ = db.Close() }()
	db.SetMaxOpenConns(1)
	if err := ix.fill(context.Background(), db); err != nil {
		return nil, err
	}
	x := legacy{ix, db}
	var out []Problem
	for _, f := range []func() ([]Problem, error){x.fileProblems, x.loopProblems, x.itemProblems, x.oneProblems, x.linkProblems} {
		ps, err := f()
		if err != nil {
			return nil, err
		}
		out = append(out, ps...)
	}
	out = append(out, checker{ix}.settingProblems()...)
	slices.SortFunc(out, func(a, b Problem) int { return strings.Compare(a.Key(), b.Key()) })
	return out, nil
}

// The tables that the questions in SQL ask. They are made the first time such a question comes.
const schema = `
CREATE TABLE items (
  id TEXT PRIMARY KEY, kind TEXT NOT NULL, title TEXT NOT NULL, summary TEXT NOT NULL,
  status TEXT NOT NULL, priority TEXT NOT NULL, parent TEXT NOT NULL, rank TEXT NOT NULL,
  filepath TEXT NOT NULL, class TEXT NOT NULL, effort TEXT NOT NULL, stage TEXT NOT NULL, proof TEXT NOT NULL,
  target TEXT NOT NULL, value TEXT NOT NULL, result TEXT NOT NULL
);
CREATE TABLE layout (id TEXT PRIMARY KEY, kdepth INTEGER NOT NULL);
CREATE TABLE links (src TEXT NOT NULL, type TEXT NOT NULL, dst TEXT NOT NULL, PRIMARY KEY (src, type, dst));
CREATE TABLE refs (src TEXT NOT NULL, dst TEXT NOT NULL, PRIMARY KEY (src, dst));
CREATE TABLE former (id TEXT NOT NULL, was TEXT NOT NULL, PRIMARY KEY (id, was));
CREATE INDEX former_was ON former (was);
CREATE INDEX links_dst ON links (dst);
CREATE INDEX refs_dst ON refs (dst);
CREATE INDEX items_parent ON items (parent);
`

// pairs runs a query that gives rows of strings and calls fn on each.
func (x legacy) pairs(q string, n int, fn func(v []string)) error {
	return x.pairsArgs(q, n, nil, fn)
}

// pairsArgs is pairs with arguments for the query.
func (x legacy) pairsArgs(q string, n int, args []any, fn func(v []string)) error {
	db, err := x.sqlDB()
	if err != nil {
		return err
	}
	rs, err := db.QueryContext(context.Background(), q, args...)
	if err != nil {
		return err
	}
	defer func() { _ = rs.Close() }()
	for rs.Next() {
		vals := make([]string, n)
		ptrs := make([]any, n)
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rs.Scan(ptrs...); err != nil {
			return err
		}
		fn(vals)
	}
	return rs.Err()
}

func (x legacy) fileProblems() ([]Problem, error) {
	var out []Problem
	add := func(id, code, msg string) { out = append(out, Problem{ID: id, Code: code, Message: msg}) }
	err := x.pairs(`SELECT id, parent FROM items WHERE parent <> '' AND parent NOT IN (SELECT id FROM items)`, 2,
		func(v []string) {
			add(v[0], CodeMissingParent, fmt.Sprintf("parent %s names no item; shown at the root", v[1]))
		})
	if err != nil {
		return nil, err
	}
	err = x.pairs(`SELECT src, type, dst FROM links WHERE dst NOT IN (SELECT id FROM items)`, 3,
		func(v []string) { add(v[0], CodeMissingLink, fmt.Sprintf("link %s %s names no item", v[1], v[2])) })
	if err != nil {
		return nil, err
	}
	err = x.pairs(`SELECT src, dst FROM refs WHERE dst NOT IN (SELECT id FROM items)`, 2,
		func(v []string) {
			add(v[0], CodeMissingRef, fmt.Sprintf("the body refers to %s, which is no item", v[1]))
		})
	if err != nil {
		return nil, err
	}
	err = x.pairs(`SELECT f.id, f.was FROM former f JOIN items i ON i.id = f.was ORDER BY f.id, f.was`, 2,
		func(v []string) {
			add(v[0], CodeFormerTaken, fmt.Sprintf("former ID %s is also the ID of another item", v[1]))
		})
	if err != nil {
		return nil, err
	}
	for id, body := range x.raw {
		if hasMergeMarkers(body) {
			add(id, CodeMergeMarkers, "the body holds merge markers")
		}
	}
	return out, err
}

// loopProblems finds the items that sit on a loop of parents.
func (x legacy) loopProblems() ([]Problem, error) {
	db, err := x.sqlDB()
	if err != nil {
		return nil, err
	}
	var unreached int
	err = db.QueryRowContext(context.Background(), `SELECT count(*) FROM items i WHERE NOT EXISTS (SELECT 1 FROM layout l WHERE l.id = i.id)`).Scan(&unreached)
	if err != nil || unreached == 0 {
		return nil, err // every item is reached from the root, so none is on a loop
	}
	var out []Problem
	err = x.pairs(`WITH RECURSIVE
	  walk(start, cur) AS (
	    SELECT id, parent FROM items WHERE parent <> '' AND parent IN (SELECT id FROM items)
	    UNION
	    SELECT w.start, i.parent FROM walk w JOIN items i ON i.id = w.cur
	    WHERE i.parent <> '' AND i.parent IN (SELECT id FROM items))
	  SELECT DISTINCT start, '' FROM walk WHERE start = cur ORDER BY start`, 2,
		func(v []string) {
			out = append(out, Problem{ID: v[0], Code: CodeParentLoop, Message: "the item is its own ancestor"})
		})
	return out, err
}

func (x legacy) itemProblems() ([]Problem, error) {
	db, err := x.sqlDB()
	if err != nil {
		return nil, err
	}
	rs, err := db.QueryContext(context.Background(), `SELECT i.id, i.kind, i.title, i.status, i.stage, i.proof, i.priority, i.class, i.effort, i.target, i.value, i.result, i.rank, i.filepath,
	  COALESCE(p.kind, ''), COALESCE(l.kdepth, 0), p.id IS NOT NULL
	  FROM items i LEFT JOIN items p ON p.id = i.parent LEFT JOIN layout l ON l.id = i.id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rs.Close() }()
	var out []Problem
	for rs.Next() {
		var f itemFacts
		if err := rs.Scan(&f.id, &f.kind, &f.title, &f.status, &f.from, &f.proof, &f.priority, &f.class, &f.effort, &f.target, &f.value, &f.result, &f.rank, &f.path, &f.parentKind, &f.kdepth, &f.hasParent); err != nil {
			return nil, err
		}
		out = append(out, x.checkItem(f)...)
	}
	if err := rs.Err(); err != nil {
		return nil, err
	}
	paths, err := x.legacyPaths()
	return append(out, paths...), err
}

func (x legacy) linkProblems() ([]Problem, error) {
	db, err := x.sqlDB()
	if err != nil {
		return nil, err
	}
	rs, err := db.QueryContext(context.Background(), `SELECT k.src, k.type, k.dst, s.kind, d.kind
	  FROM links k JOIN items s ON s.id = k.src LEFT JOIN items d ON d.id = k.dst`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rs.Close() }()
	var out []Problem
	for rs.Next() {
		var src, typ, dst, from string
		var to sql.NullString
		if err := rs.Scan(&src, &typ, &dst, &from, &to); err != nil {
			return nil, err
		}
		if rule := x.p.CheckLink(typ, from, to.String); rule != "" {
			out = append(out, Problem{ID: src, Code: CodeLink, Message: fmt.Sprintf("link %s %s: %s", typ, dst, rule), Preset: true})
		}
	}
	return out, rs.Err()
}

// oneProblems finds the second item of a kind that a parent may have only one of.
func (x legacy) oneProblems() ([]Problem, error) {
	var out []Problem
	for _, k := range x.p.Kinds {
		if !k.OnePerParent {
			continue
		}
		first := map[string]string{}
		err := x.pairsArgs(`SELECT id, parent FROM items WHERE kind = ? AND parent <> '' ORDER BY parent, rank, id`, 2, []any{k.Name},
			func(v []string) {
				if f, ok := first[v[1]]; ok {
					out = append(out, Problem{ID: v[0], Code: CodeOnePerParent, Preset: true,
						Message: fmt.Sprintf("%s has one %s, and %s is the first", v[1], k.Name, f)})
					return
				}
				first[v[1]] = v[0]
			})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (x legacy) heldPaths() ([]heldPath, error) {
	var items []heldPath
	err := x.pairs(`SELECT id, filepath, kind FROM items WHERE filepath <> '' ORDER BY id`, 3, func(v []string) {
		items = append(items, heldPath{v[0], v[1], v[2]})
	})
	return items, err
}

// fill makes the tables and puts every row in them in one transaction.
func (x *Index) fill(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx, schema); err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := x.insertAll(ctx, tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// insertAll fills the tables from the rows, the links, the former IDs and the references.
func (x *Index) insertAll(ctx context.Context, tx *sql.Tx) error {
	ins := inserter{ctx: ctx, tx: tx}
	for _, r := range x.rows {
		ins.exec(`INSERT INTO items VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, r.ID, r.Kind, r.Title, r.Summary, r.Status,
			r.Priority, r.Parent, r.Rank, r.Path, r.Class, r.Effort, r.From, r.Proof, r.Target, r.Value, r.Result)
		if r.Placed() {
			ins.exec(`INSERT INTO layout VALUES (?,?)`, r.ID, r.KDepth)
		}
	}
	for _, l := range x.links {
		ins.exec(`INSERT INTO links VALUES (?,?,?)`, l.Src, l.Type, l.Dst)
	}
	for id, was := range x.was {
		for _, w := range was {
			ins.exec(`INSERT INTO former VALUES (?,?)`, id, w)
		}
	}
	for dst, srcs := range x.refsTo {
		for _, src := range srcs {
			ins.exec(`INSERT OR IGNORE INTO refs VALUES (?,?)`, src, dst)
		}
	}
	return ins.close()
}

// inserter runs the statements of one transaction, each prepared once. The first error sticks.
type inserter struct {
	ctx   context.Context
	tx    *sql.Tx
	stmts map[string]*sql.Stmt
	err   error
}

func (in *inserter) exec(q string, args ...any) {
	if in.err != nil {
		return
	}
	st := in.stmts[q]
	if st == nil {
		if st, in.err = in.tx.PrepareContext(in.ctx, q); in.err != nil {
			return
		}
		if in.stmts == nil {
			in.stmts = map[string]*sql.Stmt{}
		}
		in.stmts[q] = st
	}
	_, in.err = st.ExecContext(in.ctx, args...)
}

func (in *inserter) close() error {
	for _, st := range in.stmts {
		_ = st.Close()
	}
	return in.err
}
