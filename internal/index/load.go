package index

import (
	"context"
	"database/sql"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
)

const schema = `
CREATE TABLE items (
  id TEXT PRIMARY KEY, kind TEXT NOT NULL, title TEXT NOT NULL, summary TEXT NOT NULL,
  status TEXT NOT NULL, priority TEXT NOT NULL, parent TEXT NOT NULL, rank TEXT NOT NULL,
  filepath TEXT NOT NULL, class TEXT NOT NULL, effort TEXT NOT NULL, stage TEXT NOT NULL, proof TEXT NOT NULL,
  target TEXT NOT NULL, value TEXT NOT NULL, result TEXT NOT NULL, step TEXT NOT NULL,
  eparent TEXT, ord INTEGER NOT NULL, kn INTEGER NOT NULL
);
CREATE TABLE tags (id TEXT NOT NULL, tag TEXT NOT NULL, PRIMARY KEY (id, tag));
CREATE INDEX tags_tag ON tags (tag);
CREATE TABLE scope_kinds (kind TEXT PRIMARY KEY);
CREATE TABLE links (src TEXT NOT NULL, type TEXT NOT NULL, dst TEXT NOT NULL, step TEXT NOT NULL, PRIMARY KEY (src, type, dst));
CREATE TABLE refs (src TEXT NOT NULL, dst TEXT NOT NULL, PRIMARY KEY (src, dst));
CREATE TABLE former (id TEXT NOT NULL, was TEXT NOT NULL, PRIMARY KEY (id, was));
CREATE INDEX former_was ON former (was);
CREATE INDEX links_dst ON links (dst);
CREATE INDEX refs_dst ON refs (dst);
`

// layout gives each item its place in the tree. An item whose parent names no
// item sits at the root. Items on a parent loop are not reached from the root
// and get no row. path sorts in tree order: one fixed-width position per level,
// counted among all siblings. num counts only siblings of the same kind, and
// starts again under an item of a scope kind (a module). module is the scope
// item an item belongs to, and kdepth counts the chain of its own kind that it
// ends, counting the first as 1.
const layoutSQL = `
CREATE INDEX items_parent ON items (parent);
CREATE INDEX items_eparent ON items (eparent);
CREATE TABLE layout AS
WITH RECURSIVE
 tree(id, parent, kind, num, path, depth, module, kdepth) AS (
   SELECT id, eparent, kind, CAST(kn AS TEXT), printf('%07d', ord), 1, '', 1 FROM items WHERE eparent IS NULL
   UNION ALL
   SELECT s.id, s.eparent, s.kind,
          CASE WHEN t.kind IN (SELECT kind FROM scope_kinds) THEN CAST(s.kn AS TEXT) ELSE t.num || '.' || s.kn END,
          t.path || printf('%07d', s.ord), t.depth + 1,
          CASE WHEN t.kind IN (SELECT kind FROM scope_kinds) THEN t.id ELSE t.module END,
          CASE WHEN t.kind = s.kind THEN t.kdepth + 1 ELSE 1 END
   FROM tree t JOIN items s ON s.eparent = t.id)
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
	x := &Index{db: db, p: p, version: m.Version, writes: m.Setting(store.WriteSetting)}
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
	for _, it := range m.Items {
		x.tagCount += len(it.Tags)
	}
	if err := x.insertAll(ctx, m); err != nil {
		return err
	}
	_, err := x.db.ExecContext(ctx, layoutSQL)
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

// inserter holds the statements that fill the tables, prepared once.
type inserter struct {
	ctx                            context.Context
	m                              *store.Model
	item, items, tag, former, link *sql.Stmt
	pending                        []any // the columns of the items that wait for a batch to fill
	bodies                         map[string]string
	files                          map[string][]string
}

// The items go in many to a statement, which is much faster than one by one.
const (
	itemCols  = 20
	itemBatch = 64
)

func itemsInsert(rows int) string {
	row := "(" + strings.TrimSuffix(strings.Repeat("?,", itemCols), ",") + ")"
	return "INSERT INTO items VALUES " + strings.TrimSuffix(strings.Repeat(row+",", rows), ",")
}

func closeAll(stmts []*sql.Stmt) {
	for _, st := range stmts {
		_ = st.Close()
	}
}

func prepare(ctx context.Context, tx *sql.Tx, queries ...string) ([]*sql.Stmt, error) {
	var out []*sql.Stmt
	for _, q := range queries {
		st, err := tx.PrepareContext(ctx, q)
		if err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, nil
}

// insertAll fills the tables from the model. The references are left for ensureRefs, since most commands do not ask for them.
func (x *Index) insertAll(ctx context.Context, m *store.Model) error {
	tx, err := x.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	st, err := prepare(ctx, tx, itemsInsert(1), itemsInsert(itemBatch), `INSERT OR IGNORE INTO tags VALUES (?,?)`,
		`INSERT OR IGNORE INTO former VALUES (?,?)`, `INSERT OR IGNORE INTO links VALUES (?,?,?,?)`)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	defer closeAll(st)
	in := &inserter{ctx: ctx, m: m, item: st[0], items: st[1], tag: st[2], former: st[3], link: st[4], bodies: map[string]string{}, files: map[string][]string{}}
	pos := siblingPositions(m)
	for _, id := range m.IDs() {
		if err := in.insert(m.Items[id], pos[id]); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	if err := in.flush(); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	x.bodies, x.files = in.bodies, in.files
	return nil
}

// position is where an item stands among its siblings: its parent as laid out, its place among all of them, and
// its place among those of its own kind.
type position struct {
	parent *string // nil for the root, and for a parent that names no item
	ord    int
	kn     int
}

// siblingPositions orders the children of each item by rank and then by ID, and counts them, as the tree shows them.
func siblingPositions(m *store.Model) map[string]position {
	groups := map[string][]*store.Item{}
	for _, it := range m.Items {
		key := ""
		if _, ok := m.Items[it.Parent]; ok {
			key = it.Parent
		}
		groups[key] = append(groups[key], it)
	}
	out := make(map[string]position, len(m.Items))
	for parent, sibs := range groups {
		slices.SortFunc(sibs, func(a, b *store.Item) int {
			if c := strings.Compare(a.Rank, b.Rank); c != 0 {
				return c
			}
			return strings.Compare(a.ID, b.ID)
		})
		var p *string
		if parent != "" {
			p = &parent
		}
		byKind := map[string]int{}
		for i, it := range sibs {
			byKind[it.Kind]++
			out[it.ID] = position{parent: p, ord: i + 1, kn: byKind[it.Kind]}
		}
	}
	return out
}

func (in *inserter) insert(it *store.Item, pos position) error {
	if it.Body != "" {
		in.bodies[it.ID] = it.Body // bodies stay out of the tables: they are large and few queries ask for them
	}
	if len(it.Files) > 0 {
		in.files[it.ID] = it.Files
	}
	in.pending = append(in.pending, it.ID, it.Kind, it.Title, it.Summary, it.Status, it.Priority, it.Parent, it.Rank,
		it.Path, it.Class, it.Effort, it.From, it.Proof, it.Target, it.Value, it.Result, it.Step, pos.parent, pos.ord, pos.kn)
	if len(in.pending) == itemCols*itemBatch {
		if _, err := in.items.ExecContext(in.ctx, in.pending...); err != nil {
			return err
		}
		in.pending = in.pending[:0]
	}
	return in.relations(it)
}

// relations adds the tags, the former IDs and the links of an item.
func (in *inserter) relations(it *store.Item) error {
	for _, t := range it.Tags {
		if _, err := in.tag.ExecContext(in.ctx, it.ID, t); err != nil {
			return err
		}
	}
	for _, w := range it.Was {
		if _, err := in.former.ExecContext(in.ctx, it.ID, w); err != nil {
			return err
		}
	}
	for _, l := range it.Links {
		step := ""
		if dst, ok := in.m.Items[l.Target]; ok {
			step = in.m.Step(it, l, dst) // the place of dst in the work of it, when it delivers dst
		}
		if _, err := in.link.ExecContext(in.ctx, it.ID, l.Type, l.Target, step); err != nil {
			return err
		}
	}
	return nil
}

// flush writes the items that did not fill a batch.
func (in *inserter) flush() error {
	for i := 0; i < len(in.pending); i += itemCols {
		if _, err := in.item.ExecContext(in.ctx, in.pending[i:i+itemCols]...); err != nil {
			return err
		}
	}
	in.pending = nil
	return nil
}

// ensureRefs fills the table of references, from the bodies in the index, the first time something asks for it.
func (x *Index) ensureRefs() error {
	x.refsOnce.Do(func() { x.refsErr = x.loadRefs(context.Background()) })
	return x.refsErr
}

func (x *Index) loadRefs(ctx context.Context) error {
	tx, err := x.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	st, err := tx.PrepareContext(ctx, `INSERT OR IGNORE INTO refs VALUES (?,?)`)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	defer func() { _ = st.Close() }()
	for id, body := range x.bodies {
		for _, dst := range store.Refs(body) {
			if _, err := st.ExecContext(ctx, id, dst); err != nil {
				_ = tx.Rollback()
				return err
			}
		}
	}
	return tx.Commit()
}
