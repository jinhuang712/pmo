package index

import (
	"cmp"
	"context"
	"database/sql"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
)

// Build loads the model. A pointer that uses a former ID is loaded as the current ID of the item it means; the
// model itself is not changed, and a body is rewritten so when it is read. Build lays the items out in Go and opens no database: the tables are made the first
// time a question needs SQL, and the bodies are read the first time a question needs them.
func Build(m *store.Model, p *preset.Preset) (*Index, error) {
	n, rewrite := m.NormalizedHeads()
	x := &Index{p: p, m: n, version: m.Version, writes: m.Setting(store.WriteSetting), fetch: m.Bodies, rewrite: rewrite}
	x.rows = layOut(n, p)
	x.at = make(map[string]int, len(x.rows))
	for i, r := range x.rows {
		x.at[r.ID] = i
		x.tagCount += len(n.Items[r.ID].Tags)
	}
	x.loadLinks()
	x.loadFormer()
	return x, nil
}

// Close frees the database, when one was made.
func (x *Index) Close() {
	if x.db != nil {
		_ = x.db.Close()
	}
}

// loadLinks gathers every link, in the order of its source, its type and its target, with the place of the target
// in the work of the source when the source delivers it. A link that is given twice counts once.
func (x *Index) loadLinks() {
	m := x.m
	for _, it := range m.Items {
		for _, l := range it.Links {
			step := ""
			if dst, ok := m.Items[l.Target]; ok {
				step = m.Step(it, l, dst) // the place of dst in the work of it, when it delivers dst
			}
			x.links = append(x.links, LinkRow{Src: it.ID, Type: l.Type, Dst: l.Target, Step: step})
		}
	}
	slices.SortFunc(x.links, func(a, b LinkRow) int {
		return cmp.Or(strings.Compare(a.Src, b.Src), strings.Compare(a.Type, b.Type), strings.Compare(a.Dst, b.Dst))
	})
	x.links = slices.CompactFunc(x.links, func(a, b LinkRow) bool { return a.Src == b.Src && a.Type == b.Type && a.Dst == b.Dst })
	x.linksOut, x.linksIn = map[string][]int{}, map[string][]int{}
	for i, l := range x.links {
		x.linksOut[l.Src] = append(x.linksOut[l.Src], i)
		x.linksIn[l.Dst] = append(x.linksIn[l.Dst], i)
	}
}

// loadFormer gathers the former IDs of each item, and the items that had each former ID.
func (x *Index) loadFormer() {
	x.was, x.heldBy = map[string][]string{}, map[string][]string{}
	for id, it := range x.m.Items { // the order does not matter: a question gives the items in tree order
		if len(it.Was) == 0 {
			continue
		}
		was := slices.Compact(slices.Sorted(slices.Values(it.Was)))
		if len(was) > 0 {
			x.was[id] = was
		}
		for _, w := range was {
			x.heldBy[w] = append(x.heldBy[w], id)
		}
	}
}

// ensureBodies reads the bodies the first time a question needs them, as the model holds them. A model that
// holds its bodies gives them at once, and a model read without them reads them now.
func (x *Index) ensureBodies() error {
	x.bodiesOnce.Do(func() {
		fetched, err := x.fetch()
		if err != nil {
			x.bodiesErr = err
			return
		}
		x.raw = make(map[string]string, len(fetched))
		for id, body := range fetched {
			if body != "" && x.m.Items[id] != nil {
				x.raw[id] = body
			}
		}
	})
	return x.bodiesErr
}

// current gives a body with every reference at the current ID of the item it means. A body that names no former
// ID is given as it is.
func (x *Index) current(body string) string {
	if x.rewrite == nil || !slices.ContainsFunc(store.Mentions(body), func(ptr string) bool { return x.rewrite(ptr) != ptr }) {
		return body
	}
	return store.MapRefs(body, func(ptr string) string { return "[[" + x.rewrite(ptr) + "]]" })
}

// ensureRefs gathers the references of every body the first time something asks for them.
func (x *Index) ensureRefs() error {
	x.refsOnce.Do(func() {
		if x.refsErr = x.ensureBodies(); x.refsErr != nil {
			return
		}
		x.refsTo = map[string][]string{}
		for id, body := range x.raw { // the order does not matter: a question gives the items in tree order
			for _, dst := range x.refsOf(body) {
				x.refsTo[dst] = append(x.refsTo[dst], id)
			}
		}
	})
	return x.refsErr
}

// refsOf gives the distinct items a body refers to, each by its current ID.
func (x *Index) refsOf(body string) []string {
	refs := store.Refs(body)
	if x.rewrite == nil {
		return refs
	}
	for i, ptr := range refs {
		refs[i] = x.rewrite(ptr)
	}
	slices.Sort(refs)
	return slices.Compact(refs)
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

// sqlDB gives the database, and makes it with every table the first time.
func (x *Index) sqlDB() (*sql.DB, error) {
	x.dbOnce.Do(func() {
		if x.dbErr = x.ensureRefs(); x.dbErr != nil {
			return
		}
		db, err := sql.Open("sqlite", ":memory:")
		if err != nil {
			x.dbErr = err
			return
		}
		db.SetMaxOpenConns(1) // every connection to :memory: is a database of its own
		if x.dbErr = x.fill(context.Background(), db); x.dbErr != nil {
			_ = db.Close()
			return
		}
		x.db = db
	})
	return x.db, x.dbErr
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
