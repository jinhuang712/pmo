// Package index loads a model into an in-memory SQLite database and answers
// the read commands from SQL. The schema is private to this package: it is not
// a contract, and nothing outside reads the tables.
package index

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	// the pure-Go SQLite driver
	_ "modernc.org/sqlite"

	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
)

// Index is a model loaded into memory. It is read-only after Build.
type Index struct {
	db *sql.DB
	p  *preset.Preset
}

const schema = `
CREATE TABLE items (
  id TEXT PRIMARY KEY, kind TEXT NOT NULL, title TEXT NOT NULL, summary TEXT NOT NULL,
  status TEXT NOT NULL, priority TEXT NOT NULL, parent TEXT NOT NULL, rank TEXT NOT NULL,
  body TEXT NOT NULL, filepath TEXT NOT NULL
);
CREATE TABLE scope_kinds (kind TEXT PRIMARY KEY);
CREATE TABLE links (src TEXT NOT NULL, type TEXT NOT NULL, dst TEXT NOT NULL, PRIMARY KEY (src, type, dst));
CREATE TABLE refs (src TEXT NOT NULL, dst TEXT NOT NULL, PRIMARY KEY (src, dst));
CREATE TABLE former (id TEXT NOT NULL, was TEXT NOT NULL, PRIMARY KEY (id, was));
CREATE INDEX former_was ON former (was);
CREATE INDEX links_dst ON links (dst);
CREATE INDEX refs_dst ON refs (dst);
CREATE INDEX items_parent ON items (parent);
`

// layout gives each item its place in the tree. An item whose parent names no
// item sits at the root. Items on a parent loop are not reached from the root
// and get no row. path sorts in tree order: one fixed-width position per level,
// counted among all siblings. num counts only siblings of the same kind, and
// starts again under an item of a scope kind (a module). module is the scope
// item an item belongs to, and kdepth counts the chain of its own kind that it
// ends, counting the first as 1.
const layoutSQL = `
CREATE TABLE layout AS
WITH RECURSIVE
 eff(id, parent) AS (SELECT i.id, p.id FROM items i LEFT JOIN items p ON p.id = i.parent),
 sib(id, parent, kind, ord, kn) AS (
   SELECT i.id, e.parent, i.kind,
          row_number() OVER (PARTITION BY e.parent ORDER BY i.rank, i.id),
          row_number() OVER (PARTITION BY e.parent, i.kind ORDER BY i.rank, i.id)
   FROM items i JOIN eff e ON e.id = i.id),
 tree(id, parent, kind, num, path, depth, module, kdepth) AS (
   SELECT id, parent, kind, CAST(kn AS TEXT), printf('%07d', ord), 1, '', 1 FROM sib WHERE parent IS NULL
   UNION ALL
   SELECT s.id, s.parent, s.kind,
          CASE WHEN t.kind IN (SELECT kind FROM scope_kinds) THEN CAST(s.kn AS TEXT) ELSE t.num || '.' || s.kn END,
          t.path || printf('%07d', s.ord), t.depth + 1,
          CASE WHEN t.kind IN (SELECT kind FROM scope_kinds) THEN t.id ELSE t.module END,
          CASE WHEN t.kind = s.kind THEN t.kdepth + 1 ELSE 1 END
   FROM sib s JOIN tree t ON s.parent = t.id)
SELECT id, parent, num, path, depth, module, kdepth FROM tree;
CREATE UNIQUE INDEX layout_id ON layout (id);
`

// Build loads the model. A pointer that uses a former ID is loaded as the
// current ID of the item it means; the model itself is not changed.
func Build(m *store.Model, p *preset.Preset) (*Index, error) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // every connection to :memory: is a database of its own
	x := &Index{db: db, p: p}
	if err := x.load(m.Normalized()); err != nil {
		_ = db.Close()
		return nil, err
	}
	return x, nil
}

// Close frees the database.
func (x *Index) Close() { _ = x.db.Close() }

func (x *Index) load(m *store.Model) error {
	ctx := context.Background()
	if _, err := x.db.ExecContext(ctx, schema); err != nil {
		return err
	}
	if err := x.loadScopes(ctx); err != nil {
		return err
	}
	tx, err := x.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := insertAll(ctx, tx, m); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	_, err = x.db.ExecContext(ctx, layoutSQL)
	return err
}

// loadScopes tells the layout which kinds start a scope of numbering and docs.
func (x *Index) loadScopes(ctx context.Context) error {
	for _, k := range x.p.Kinds {
		if k.Role != preset.RoleModule {
			continue
		}
		if _, err := x.db.ExecContext(ctx, `INSERT INTO scope_kinds VALUES (?)`, k.Name); err != nil {
			return err
		}
	}
	return nil
}

func insertAll(ctx context.Context, tx *sql.Tx, m *store.Model) error {
	for _, id := range m.IDs() {
		if err := insertItem(ctx, tx, m.Items[id]); err != nil {
			return err
		}
	}
	return nil
}

func insertItem(ctx context.Context, tx *sql.Tx, it *store.Item) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO items VALUES (?,?,?,?,?,?,?,?,?,?)`,
		it.ID, it.Kind, it.Title, it.Summary, it.Status, it.Priority, it.Parent, it.Rank, it.Body, it.Path); err != nil {
		return err
	}
	for _, w := range it.Was {
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO former VALUES (?,?)`, it.ID, w); err != nil {
			return err
		}
	}
	for _, l := range it.Links {
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO links VALUES (?,?,?)`, it.ID, l.Type, l.Target); err != nil {
			return err
		}
	}
	for _, dst := range store.Refs(it.Body) {
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO refs VALUES (?,?)`, it.ID, dst); err != nil {
			return err
		}
	}
	return nil
}

// Row is an item as the read commands show it.
type Row struct {
	ID       string `json:"id"`
	Number   string `json:"number"`
	Kind     string `json:"kind"`
	Title    string `json:"title"`
	Summary  string `json:"summary,omitempty"`
	Status   string `json:"status,omitempty"`
	Priority string `json:"priority,omitempty"`
	Parent   string `json:"parent,omitempty"`
	Rank     string `json:"rank"`
	// Path is where the item is written as a doc, for a kind that has a path.
	Path string `json:"path,omitempty"`
	// Module is the module the item belongs to, and empty for an item under none.
	Module string `json:"module,omitempty"`
	// EParent is the parent as laid out: empty for the root and for a parent that names no item.
	EParent string `json:"-"`
	Depth   int    `json:"-"`
	// KDepth counts the chain of the item's own kind that ends at it, counting the first as 1.
	KDepth int `json:"-"`
	// Order sorts items in tree order. It is empty for an item on a parent loop.
	Order string `json:"-"`
}

// Placed reports whether the item is reached from the root.
func (r Row) Placed() bool { return r.Order != "" }

// NumberOrMark is the number of the item, or "?" when it is on a parent loop.
func (r Row) NumberOrMark() string {
	if r.Number == "" {
		return "?"
	}
	return r.Number
}

// targets lists where a query puts the columns of rowCols.
func (r *Row) targets() []any {
	return []any{&r.ID, &r.Number, &r.Kind, &r.Title, &r.Summary, &r.Status, &r.Priority, &r.Parent, &r.Rank, &r.Path,
		&r.EParent, &r.Depth, &r.Module, &r.KDepth, &r.Order}
}

const rowCols = `i.id, COALESCE(l.num,''), i.kind, i.title, i.summary, i.status, i.priority, i.parent, i.rank, i.filepath,
 COALESCE(l.parent,''), COALESCE(l.depth,0), COALESCE(l.module,''), COALESCE(l.kdepth,0), COALESCE(l.path,'')`

const rowFrom = ` FROM items i LEFT JOIN layout l ON l.id = i.id`

const treeOrder = ` ORDER BY (l.path IS NULL), l.path, i.id`

func scanRow(s interface{ Scan(...any) error }) (Row, error) {
	var r Row
	err := s.Scan(r.targets()...)
	return r, err
}

func (x *Index) query(q string, args ...any) ([]Row, error) {
	rs, err := x.db.QueryContext(context.Background(), q, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rs.Close() }()
	var out []Row
	for rs.Next() {
		r, err := scanRow(rs)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rs.Err()
}

// Filter narrows List. An empty field keeps everything.
type Filter struct {
	Kinds      []string
	Statuses   []string
	Priorities []string
	// In keeps the descendants of this item (a full ID).
	In string
}

func inClause(col string, vals []string, args *[]any) string {
	if len(vals) == 0 {
		return ""
	}
	for _, v := range vals {
		*args = append(*args, v)
	}
	return " AND " + col + " IN (" + strings.TrimSuffix(strings.Repeat("?,", len(vals)), ",") + ")"
}

// List returns the items that pass the filter, in tree order.
func (x *Index) List(f Filter) ([]Row, error) {
	var args []any
	where := " WHERE 1=1" + inClause("i.kind", f.Kinds, &args) + inClause("i.status", f.Statuses, &args) +
		inClause("i.priority", f.Priorities, &args)
	if f.In != "" {
		where += ` AND EXISTS (SELECT 1 FROM layout a WHERE a.id = ? AND length(l.path) > length(a.path)
		  AND substr(l.path, 1, length(a.path)) = a.path)`
		args = append(args, f.In)
	}
	return x.query(`SELECT `+rowCols+rowFrom+where+treeOrder, args...)
}

// Get returns one item.
func (x *Index) Get(id string) (Row, bool, error) {
	rows, err := x.query(`SELECT `+rowCols+rowFrom+` WHERE i.id = ?`, id)
	if err != nil || len(rows) == 0 {
		return Row{}, false, err
	}
	return rows[0], true, nil
}

// Body returns the body of an item.
func (x *Index) Body(id string) (string, error) {
	var b string
	err := x.db.QueryRowContext(context.Background(), `SELECT body FROM items WHERE id = ?`, id).Scan(&b)
	return b, err
}

// Children returns the items whose parent is id, in order.
func (x *Index) Children(id string) ([]Row, error) {
	return x.query(`SELECT `+rowCols+rowFrom+` WHERE i.parent = ? ORDER BY i.rank, i.id`, id)
}

// Edge is a link as seen from one end.
type Edge struct {
	Type string
	// Other is the item at the other end; its ID is empty when the link names no item.
	Other   Row
	OtherID string
}

// Missing reports whether the other end names no item.
func (e Edge) Missing() bool { return e.Other.ID == "" }

func (x *Index) edges(q string, args ...any) ([]Edge, error) {
	rs, err := x.db.QueryContext(context.Background(), q, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rs.Close() }()
	var out []Edge
	for rs.Next() {
		var e Edge
		var r Row
		err := rs.Scan(append([]any{&e.Type, &e.OtherID}, r.targets()...)...)
		if err != nil {
			return nil, err
		}
		e.Other = r
		out = append(out, e)
	}
	return out, rs.Err()
}

const edgeCols = `COALESCE(i.id,''), COALESCE(l.num,''), COALESCE(i.kind,''), COALESCE(i.title,''), COALESCE(i.summary,''),
 COALESCE(i.status,''), COALESCE(i.priority,''), COALESCE(i.parent,''), COALESCE(i.rank,''), COALESCE(i.filepath,''),
 COALESCE(l.parent,''), COALESCE(l.depth,0), COALESCE(l.module,''), COALESCE(l.kdepth,0), COALESCE(l.path,'')`

// LinksOut returns the links that start at id, in tree order of their targets.
func (x *Index) LinksOut(id string) ([]Edge, error) {
	return x.edges(`SELECT k.type, k.dst, `+edgeCols+` FROM links k
	  LEFT JOIN items i ON i.id = k.dst LEFT JOIN layout l ON l.id = i.id
	  WHERE k.src = ? ORDER BY k.type, (l.path IS NULL), l.path, k.dst`, id)
}

// LinksIn returns the links that end at id, in tree order of their sources.
func (x *Index) LinksIn(id string) ([]Edge, error) {
	return x.edges(`SELECT k.type, k.src, `+edgeCols+` FROM links k
	  JOIN items i ON i.id = k.src LEFT JOIN layout l ON l.id = i.id
	  WHERE k.dst = ? ORDER BY k.type, (l.path IS NULL), l.path, k.src`, id)
}

// ReferredBy returns the items whose body refers to id.
func (x *Index) ReferredBy(id string) ([]Row, error) {
	return x.query(`SELECT `+rowCols+rowFrom+` WHERE i.id IN (SELECT src FROM refs WHERE dst = ?)`+treeOrder, id)
}

// Blockers lists what stops an item from being removed: its children, the other
// items that link to it, and the other items that refer to it in a body.
type Blockers struct {
	Children []Row
	LinkedBy []Row
	ReferBy  []Row
}

// Any reports whether there is anything.
func (b Blockers) Any() bool { return len(b.Children)+len(b.LinkedBy)+len(b.ReferBy) > 0 }

// RemovalBlockers finds what stops the removal of id.
func (x *Index) RemovalBlockers(id string) (Blockers, error) {
	var b Blockers
	var err error
	if b.Children, err = x.Children(id); err != nil {
		return b, err
	}
	if b.LinkedBy, err = x.query(`SELECT `+rowCols+rowFrom+
		` WHERE i.id <> ?1 AND i.id IN (SELECT src FROM links WHERE dst = ?1)`+treeOrder, id); err != nil {
		return b, err
	}
	b.ReferBy, err = x.query(`SELECT `+rowCols+rowFrom+
		` WHERE i.id <> ?1 AND i.id IN (SELECT src FROM refs WHERE dst = ?1)`+treeOrder, id)
	return b, err
}

// ResolveError says why an ID reference fits no single item.
type ResolveError struct {
	Ref       string
	Ambiguous bool
	Close     []Row // up to 3 items that are close
}

func (e *ResolveError) Error() string {
	var b strings.Builder
	if e.Ambiguous {
		fmt.Fprintf(&b, "%q fits several items; give more of the ID", e.Ref)
	} else {
		fmt.Fprintf(&b, "no item has the ID %q", e.Ref)
	}
	if len(e.Close) > 0 {
		b.WriteString("; close:")
	}
	for _, r := range e.Close {
		fmt.Fprintf(&b, "\n  %s  %s  %s", r.ID, r.NumberOrMark(), r.Title)
	}
	return b.String()
}

const maxClose = 3

// Was returns the former IDs of an item.
func (x *Index) Was(id string) ([]string, error) {
	rs, err := x.db.QueryContext(context.Background(), `SELECT was FROM former WHERE id = ? ORDER BY was`, id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rs.Close() }()
	var out []string
	for rs.Next() {
		var w string
		if err := rs.Scan(&w); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rs.Err()
}

// Holder says which item has an ID: as its ID, or as a former ID.
type Holder struct {
	Row    Row
	Former bool
}

// Holders returns the items that have id as their ID or as a former ID.
func (x *Index) Holders(id string) ([]Holder, error) {
	var out []Holder
	for _, q := range []struct {
		sql    string
		former bool
	}{
		{`SELECT ` + rowCols + rowFrom + ` WHERE i.id = ?`, false},
		{`SELECT ` + rowCols + rowFrom + ` WHERE i.id IN (SELECT id FROM former WHERE was = ?)` + treeOrder, true},
	} {
		rows, err := x.query(q.sql, id)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			out = append(out, Holder{Row: r, Former: q.former})
		}
	}
	return out, nil
}

// Resolve turns a reference into the ID of the one item it means: a full ID, a
// former ID, or the start of an ID that fits one item only. An exact ID always
// wins over a former ID, and a former ID over a start.
func (x *Index) Resolve(ref string) (string, error) {
	ref = strings.ToLower(strings.TrimSpace(ref))
	if ref != "" {
		if id, err, done := x.resolveExact(ref); done {
			return id, err
		}
		if id, err, done := x.resolveStart(ref); done {
			return id, err
		}
	}
	all, err := x.query(`SELECT ` + rowCols + rowFrom + treeOrder)
	if err != nil {
		return "", err
	}
	return "", &ResolveError{Ref: ref, Close: closest(ref, all)}
}

// resolveExact looks for the ID, then for a former ID. done is false when there is neither.
func (x *Index) resolveExact(ref string) (id string, err error, done bool) {
	held, err := x.Holders(ref)
	switch {
	case err != nil:
		return "", err, true
	case len(held) > 0 && !held[0].Former, len(held) == 1:
		return held[0].Row.ID, nil, true
	case len(held) > 1:
		return "", ambiguous(ref, held), true
	}
	return "", nil, false
}

// resolveStart looks for the one ID that starts with ref.
func (x *Index) resolveStart(ref string) (id string, err error, done bool) {
	rows, err := x.query(`SELECT `+rowCols+rowFrom+` WHERE substr(i.id, 1, ?) = ?`+treeOrder, len(ref), ref)
	switch {
	case err != nil:
		return "", err, true
	case len(rows) == 1:
		return rows[0].ID, nil, true
	case len(rows) > 1:
		return "", &ResolveError{Ref: ref, Ambiguous: true, Close: rows[:min(len(rows), maxClose)]}, true
	}
	return "", nil, false
}

func ambiguous(ref string, held []Holder) error {
	var rows []Row
	for _, h := range held[:min(len(held), maxClose)] {
		rows = append(rows, h.Row)
	}
	return &ResolveError{Ref: ref, Ambiguous: true, Close: rows}
}
