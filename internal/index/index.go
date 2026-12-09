// Package index loads a model into an in-memory SQLite database and answers
// the read commands from SQL. The schema is private to this package: it is not
// a contract, and nothing outside reads the tables.
package index

import (
	"context"
	"database/sql"
	"strings"
	"sync"

	// the pure-Go SQLite driver
	_ "modernc.org/sqlite"

	"github.com/jinhuang712/pmo/internal/preset"
)

// Index is a model loaded into memory. It is read-only after Build.
type Index struct {
	db       *sql.DB
	p        *preset.Preset
	tagCount int
	bodies   map[string]string // the body of each item that has one, by ID
	files    map[string][]string
	refsOnce sync.Once
	refsErr  error
	version  int      // the version of the format of the store
	writes   []string // the docs of the plan that the project asked to have written, in order
}

// Version is the version of the format of the store.
func (x *Index) Version() int { return x.version }

// Writes lists the docs of the plan that the settings of the project ask to have written as files, in order.
func (x *Index) Writes() []string { return x.writes }

// Row is an item as the read commands show it.
type Row struct {
	ID      string `json:"id"`
	Number  string `json:"number"`
	Kind    string `json:"kind"`
	Title   string `json:"title"`
	Summary string `json:"summary,omitempty"`
	Status  string `json:"status,omitempty"`
	// From is the stage the item left, while its status lies beside the main line.
	From string `json:"from,omitempty"`
	// Proof says what proved the item.
	Proof    string `json:"proof,omitempty"`
	Priority string `json:"priority,omitempty"`
	Class    string `json:"class,omitempty"`
	Effort   string `json:"effort,omitempty"`
	// Target is what a check must come to, Value what it last came to, and Result whether that passes.
	Target string `json:"target,omitempty"`
	Value  string `json:"value,omitempty"`
	Result string `json:"result,omitempty"`
	// Tags are the labels of the item, in order. List fills them.
	Tags []string `json:"tags,omitempty"`
	// Files are the paths of the files that hang on the item, in order.
	Files  []string `json:"files,omitempty"`
	Parent string   `json:"parent,omitempty"`
	Rank   string   `json:"rank"`
	// Step is the place of the item in the work of the checkpoint that delivers it, and empty when it has none.
	Step string `json:"step,omitempty"`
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

// NoNumber stands for the number of an item whose kind has none.
const NoNumber = "-"

// Label names the item for a reader: its number and its title, or the title alone for a kind with no numbers.
func (r Row) Label() string {
	if r.Number == NoNumber {
		return r.Title
	}
	return r.NumberOrMark() + " " + r.Title
}

// Mark is what stands before the item in a line: the mark of its stage, or of its result for a check, and "" for an item that has neither.
func (r Row) Mark(p *preset.Preset) string {
	if k, ok := p.Kind(r.Kind); ok && k.Eval {
		return p.EvalState(r.Value, r.Result).Mark
	}
	if r.Status == "" {
		return ""
	}
	return p.Mark(r.Status)
}

// unnumber takes the number off an item whose kind has none.
func (x *Index) unnumber(r *Row) {
	if k, ok := x.p.Kind(r.Kind); ok && k.Unnumbered {
		r.Number = NoNumber
	}
}

// NumberOrMark is the number of the item, or "?" when it is on a parent loop.
func (r Row) NumberOrMark() string {
	if r.Number == "" {
		return "?"
	}
	return r.Number
}

// targets lists where a query puts the columns of rowCols.
func (r *Row) targets() []any {
	return []any{&r.ID, &r.Number, &r.Kind, &r.Title, &r.Summary, &r.Status, &r.From, &r.Proof, &r.Priority, &r.Class, &r.Effort, &r.Target, &r.Value, &r.Result, &r.Parent, &r.Rank, &r.Step, &r.Path,
		&r.EParent, &r.Depth, &r.Module, &r.KDepth, &r.Order}
}

const rowCols = `i.id, COALESCE(l.num,''), i.kind, i.title, i.summary, i.status, i.stage, i.proof, i.priority, i.class, i.effort, i.target, i.value, i.result, i.parent, i.rank, i.step, i.filepath,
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
		r.Files = x.files[r.ID]
		x.unnumber(&r)
		out = append(out, r)
	}
	if err := rs.Err(); err != nil {
		return nil, err
	}
	return out, x.fillTags(out)
}

// fillTags gives each row its tags.
func (x *Index) fillTags(rows []Row) error {
	if x.tagCount == 0 || len(rows) == 0 {
		return nil
	}
	rs, err := x.db.QueryContext(context.Background(), `SELECT id, tag FROM tags ORDER BY id, tag`)
	if err != nil {
		return err
	}
	defer func() { _ = rs.Close() }()
	byID := map[string][]string{}
	for rs.Next() {
		var id, tag string
		if err := rs.Scan(&id, &tag); err != nil {
			return err
		}
		byID[id] = append(byID[id], tag)
	}
	for i := range rows {
		rows[i].Tags = byID[rows[i].ID]
	}
	return rs.Err()
}

// TagCount is how many items have a tag.
type TagCount struct {
	Tag   string
	Items int
}

// Tags lists the tags of the project with how many items have each, by tag.
func (x *Index) Tags() ([]TagCount, error) {
	rs, err := x.db.QueryContext(context.Background(), `SELECT tag, count(*) FROM tags GROUP BY tag ORDER BY tag`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rs.Close() }()
	var out []TagCount
	for rs.Next() {
		var t TagCount
		if err := rs.Scan(&t.Tag, &t.Items); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rs.Err()
}

// Filter narrows List. An empty field keeps everything.
type Filter struct {
	Kinds      []string
	Statuses   []string
	Priorities []string
	Classes    []string
	Efforts    []string
	// Tags keeps the items that have any of these tags.
	Tags []string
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

func tagClause(tags []string, args *[]any) string {
	if len(tags) == 0 {
		return ""
	}
	for _, t := range tags {
		*args = append(*args, t)
	}
	return " AND EXISTS (SELECT 1 FROM tags t WHERE t.id = i.id AND t.tag IN (" + strings.TrimSuffix(strings.Repeat("?,", len(tags)), ",") + "))"
}

// List returns the items that pass the filter, in tree order.
func (x *Index) List(f Filter) ([]Row, error) {
	var args []any
	where := " WHERE 1=1" + inClause("i.kind", f.Kinds, &args) + inClause("i.status", f.Statuses, &args) +
		inClause("i.priority", f.Priorities, &args) + inClause("i.class", f.Classes, &args) + inClause("i.effort", f.Efforts, &args) +
		tagClause(f.Tags, &args)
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
func (x *Index) Body(id string) (string, error) { return x.bodies[id], nil }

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
		x.unnumber(&r)
		e.Other = r
		out = append(out, e)
	}
	return out, rs.Err()
}

// edgeCols are the columns of the item at the other end of a link. step is the column that gives its step.
func edgeCols(step string) string {
	return `COALESCE(i.id,''), COALESCE(l.num,''), COALESCE(i.kind,''), COALESCE(i.title,''), COALESCE(i.summary,''),
 COALESCE(i.status,''), COALESCE(i.stage,''), COALESCE(i.proof,''), COALESCE(i.priority,''), COALESCE(i.class,''), COALESCE(i.effort,''), COALESCE(i.target,''), COALESCE(i.value,''), COALESCE(i.result,''), COALESCE(i.parent,''), COALESCE(i.rank,''), ` + step + `, COALESCE(i.filepath,''),
 COALESCE(l.parent,''), COALESCE(l.depth,0), COALESCE(l.module,''), COALESCE(l.kdepth,0), COALESCE(l.path,'')`
}

// LinksOut returns the links that start at id, in tree order of their targets. What a checkpoint delivers comes in
// the order of its work. The step of the item at the other end is its place in the work of id, which the link holds.
func (x *Index) LinksOut(id string) ([]Edge, error) {
	out, err := x.edges(`SELECT k.type, k.dst, `+edgeCols("k.step")+` FROM links k
	  LEFT JOIN items i ON i.id = k.dst LEFT JOIN layout l ON l.id = i.id
	  WHERE k.src = ? ORDER BY k.type, (l.path IS NULL), l.path, k.dst`, id)
	x.sortWork(out)
	return out, err
}

// LinksIn returns the links that end at id, in tree order of their sources.
func (x *Index) LinksIn(id string) ([]Edge, error) {
	return x.edges(`SELECT k.type, k.src, `+edgeCols("i.step")+` FROM links k
	  JOIN items i ON i.id = k.src LEFT JOIN layout l ON l.id = i.id
	  WHERE k.dst = ? ORDER BY k.type, (l.path IS NULL), l.path, k.src`, id)
}

// ReferredBy returns the items whose body refers to id.
func (x *Index) ReferredBy(id string) ([]Row, error) {
	if err := x.ensureRefs(); err != nil {
		return nil, err
	}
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
	if err := x.ensureRefs(); err != nil {
		return b, err
	}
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
