package index

import (
	"context"
	"database/sql"

	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
)

const schema = `
CREATE TABLE items (
  id TEXT PRIMARY KEY, kind TEXT NOT NULL, title TEXT NOT NULL, summary TEXT NOT NULL,
  status TEXT NOT NULL, priority TEXT NOT NULL, parent TEXT NOT NULL, rank TEXT NOT NULL,
  body TEXT NOT NULL, filepath TEXT NOT NULL, class TEXT NOT NULL, effort TEXT NOT NULL
);
CREATE TABLE tags (id TEXT NOT NULL, tag TEXT NOT NULL, PRIMARY KEY (id, tag));
CREATE INDEX tags_tag ON tags (tag);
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
	for _, it := range m.Items {
		x.tagCount += len(it.Tags)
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
	if _, err := tx.ExecContext(ctx, `INSERT INTO items VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`,
		it.ID, it.Kind, it.Title, it.Summary, it.Status, it.Priority, it.Parent, it.Rank, it.Body, it.Path, it.Class, it.Effort); err != nil {
		return err
	}
	return insertRelations(ctx, tx, it)
}

// insertRelations adds the tags, the former IDs, the links and the references of an item.
func insertRelations(ctx context.Context, tx *sql.Tx, it *store.Item) error {
	var stmts []struct {
		sql  string
		args []any
	}
	add := func(q string, args ...any) {
		stmts = append(stmts, struct {
			sql  string
			args []any
		}{q, args})
	}
	for _, t := range it.Tags {
		add(`INSERT OR IGNORE INTO tags VALUES (?,?)`, it.ID, t)
	}
	for _, w := range it.Was {
		add(`INSERT OR IGNORE INTO former VALUES (?,?)`, it.ID, w)
	}
	for _, l := range it.Links {
		add(`INSERT OR IGNORE INTO links VALUES (?,?,?)`, it.ID, l.Type, l.Target)
	}
	for _, dst := range store.Refs(it.Body) {
		add(`INSERT OR IGNORE INTO refs VALUES (?,?)`, it.ID, dst)
	}
	for _, s := range stmts {
		if _, err := tx.ExecContext(ctx, s.sql, s.args...); err != nil {
			return err
		}
	}
	return nil
}
