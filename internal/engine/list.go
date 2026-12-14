package engine

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
	"github.com/jinhuang712/pmo/internal/views"
)

// checkValues refuses a filter value that the preset does not know.
func checkValues(what string, vals, known []string) error {
	for _, v := range vals {
		if !slices.Contains(known, v) {
			return fail("%s %q is not one of: %s", what, v, strings.Join(known, ", "))
		}
	}
	return nil
}

// ListRequest says which items to list. An empty field keeps every item.
type ListRequest struct {
	Kinds, Statuses, Priorities []string
	Classes, Efforts, Tags      []string
	// In keeps the descendants of this item.
	In string
	// Checkpoint keeps what this checkpoint delivers, in the order of its work.
	Checkpoint string
	// Subwork adds to what Checkpoint delivers its subwork, each item after the item it comes through.
	Subwork bool
	// Unplanned keeps schedulable leaf work items that no checkpoint delivers.
	Unplanned bool
	// Open keeps the items that are not done and not put away.
	Open bool
	// Uncovered keeps the must-have features that carry no evidence. A design rule never owes evidence.
	Uncovered bool
	// Missing keeps the items that lack any of these fields, as views.MissingSet says.
	Missing []string
	// For keeps items matching this relative path prefix (plus global unscoped items).
	For string
	// Full fills each returned row's Body.
	Full bool
	// Facts keeps the items whose derived facts pass every one of these filters.
	Facts []views.FactFilter
	// Derive names more derived facts to give each row, beside those that the filters name.
	Derive []string
}

// factNames are the derived facts that a request reads: those its filters name, then those it asks to give.
func (q ListRequest) factNames() []string {
	var names []string
	for _, f := range q.Facts {
		names = append(names, f.Name)
	}
	return slices.Compact(append(names, q.Derive...))
}

func (q ListRequest) validate(e *Engine) error {
	if err := checkFacts(q.Facts, q.Derive); err != nil {
		return err
	}
	if q.Unplanned && q.Checkpoint != "" {
		return usageErr("--unplanned and --checkpoint cannot go together")
	}
	if q.Subwork && q.Checkpoint == "" {
		return usageErr("--subwork goes with --checkpoint")
	}
	if _, err := cleanForPath(q.For); err != nil {
		return err
	}
	p := e.p
	for _, chk := range []error{
		checkValues("kind", q.Kinds, p.KindNames()),
		checkValues("status", q.Statuses, p.StatusNames()),
		checkValues("priority", q.Priorities, p.Priorities),
		checkValues("class", q.Classes, p.AllClasses()),
		checkValues("effort", q.Efforts, p.Efforts),
		checkValues("--missing: field", q.Missing, views.MissingFields),
	} {
		if chk != nil {
			return chk
		}
	}
	return nil
}

// List gives one row for each item that the request keeps, in tree order.
func (e *Engine) List(q ListRequest) ([]Row, error) {
	if err := q.validate(e); err != nil {
		return nil, err
	}
	var rows []Row
	err := e.read(func(path string, x *index.Index) error {
		var err error
		rows, err = e.list(x, q, filepath.Dir(path))
		return err
	})
	return rows, err
}

func (e *Engine) list(x *index.Index, q ListRequest, dir string) ([]Row, error) {
	f, err := listFilter(x, q)
	if err != nil {
		return nil, err
	}
	rows, err := x.List(f)
	if err != nil {
		return nil, err
	}
	if rows, err = e.filterListRows(x, rows, q, dir); err != nil {
		return nil, err
	}
	if rows, err = e.filterFacts(x, rows, q.Facts, q.factNames()); err != nil {
		return nil, err
	}
	if q.Full {
		if err := fillRowBodies(x, rows); err != nil {
			return nil, err
		}
	}
	return nonNil(rows), e.markReplaced(x, rows)
}

func (e *Engine) filterListRows(x *index.Index, rows []index.Row, q ListRequest, dir string) ([]index.Row, error) {
	if q.Open {
		rows = slices.DeleteFunc(rows, func(r index.Row) bool { return r.Status == "" || e.p.IsClosed(r.Status) })
	}
	// each filter that reads more of the store than a row, in turn, when it is asked for
	for _, f := range []struct {
		on   bool
		keep func([]index.Row) ([]index.Row, error)
	}{
		{q.Checkpoint != "", func(rows []index.Row) ([]index.Row, error) { return e.workAmong(x, rows, q) }},
		{q.Unplanned, func(rows []index.Row) ([]index.Row, error) { return e.listUnplanned(x, rows) }},
		{q.Uncovered, func(rows []index.Row) ([]index.Row, error) { return listUncovered(x, e.p, rows, dir) }},
		{len(q.Missing) > 0, func(rows []index.Row) ([]index.Row, error) { return e.listMissing(x, rows, q.Missing) }},
	} {
		if !f.on {
			continue
		}
		var err error
		if rows, err = f.keep(rows); err != nil {
			return nil, err
		}
	}
	return e.filterByFor(x, rows, q.For)
}

func (e *Engine) listMissing(x *index.Index, rows []index.Row, fields []string) ([]index.Row, error) {
	missing, err := views.MissingSet(x, e.p, fields)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(rows, func(r index.Row) bool { return !missing[r.ID] }), nil
}

func listUncovered(x *index.Index, p *preset.Preset, rows []index.Row, dir string) ([]index.Row, error) {
	uncovered, err := views.UncoveredSet(x, p, folderOf(dir))
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(rows, func(r index.Row) bool { return !uncovered[r.ID] }), nil
}

func listFilter(x *index.Index, q ListRequest) (index.Filter, error) {
	f := index.Filter{Kinds: q.Kinds, Statuses: q.Statuses, Priorities: q.Priorities, Classes: q.Classes, Efforts: q.Efforts, Tags: q.Tags}
	if q.In != "" {
		id, err := x.Resolve(q.In)
		if err != nil {
			return f, fail("--in: %w", err)
		}
		f.In = id
	}
	return f, nil
}

// TreeNode is an item with the items under it.
type TreeNode struct {
	index.Row
	Body     string      `json:"body,omitempty"` // when the body was asked for
	Work     *views.Work `json:"work,omitempty"` // of a checkpoint
	Children []*TreeNode `json:"children"`
}

// TreeRequest says which items to arrange as a tree.
type TreeRequest struct {
	// Kinds holds the kinds to keep, or none for every kind.
	Kinds []string
	// Open keeps the items that are not done and not put away, as a list does.
	Open bool
	// Tags keeps items carrying any of these tags.
	Tags []string
	// For keeps items matching this relative path prefix (plus global unscoped items).
	For string
	// In keeps only this item and what is under it.
	In string
	// Full gives each item its body.
	Full bool
}

// Tree is the items under their parents. When one kind was asked for, Groups holds the roots again, the
// ones under no module first and then those of each module, since the numbers start again in each module.
type Tree struct {
	Roots  []*TreeNode
	Groups []TreeGroup
}

// TreeGroup is the roots of a tree that belong to one module, or to none when Module is nil.
type TreeGroup struct {
	Module *TreeNode
	Nodes  []*TreeNode
}

// Tree arranges the items that the request asks for under their parents.
func (e *Engine) Tree(q TreeRequest) (*Tree, error) {
	if err := checkValues("kind", q.Kinds, e.p.KindNames()); err != nil {
		return nil, err
	}
	if _, err := cleanForPath(q.For); err != nil {
		return nil, err
	}
	var t *Tree
	err := e.read(func(_ string, x *index.Index) error {
		roots, err := e.gatherTree(x, q)
		if err != nil {
			return err
		}
		t = &Tree{Roots: nonNil(roots)}
		if len(q.Kinds) > 0 {
			t.Groups, err = byModule(x, roots)
		}
		return err
	})
	return t, err
}

// gatherTree arranges the items that were asked for under their parents.
func (e *Engine) gatherTree(x *index.Index, q TreeRequest) ([]*TreeNode, error) {
	rows, err := treeRows(x, index.Filter{Kinds: q.Kinds}, q.In)
	if err != nil {
		return nil, err
	}
	if rows, err = e.filterTreeRows(x, rows, q); err != nil {
		return nil, err
	}
	if err := e.markReplaced(x, rows); err != nil {
		return nil, err
	}
	roots := buildTree(rows)
	if slices.ContainsFunc(rows, func(r index.Row) bool { return r.Kind == e.p.CheckpointKind() }) {
		work, err := views.WorkOf(x, e.p)
		if err != nil {
			return nil, err
		}
		fillWork(work, roots)
	}
	if !q.Full {
		return roots, nil
	}
	return roots, fillBodies(x, roots)
}

// byModule groups the roots of a tree of one kind by their module.
func byModule(x *index.Index, roots []*TreeNode) ([]TreeGroup, error) {
	order := []string{""}
	groups := map[string][]*TreeNode{}
	for _, n := range roots {
		if _, ok := groups[n.Module]; !ok && n.Module != "" {
			order = append(order, n.Module)
		}
		groups[n.Module] = append(groups[n.Module], n)
	}
	out := make([]TreeGroup, 0, len(order))
	for _, module := range order {
		g := TreeGroup{Nodes: groups[module]}
		if module != "" {
			m, ok, err := x.Get(module)
			if err != nil || !ok {
				return nil, fail("module %s vanished", module)
			}
			g.Module = &TreeNode{Row: m}
		}
		out = append(out, g)
	}
	return out, nil
}

// fillWork gives each checkpoint of the tree the count of its work.
func fillWork(work map[string]views.Work, ns []*TreeNode) {
	for _, n := range ns {
		if w, ok := work[n.ID]; ok {
			n.Work = &w
		}
		fillWork(work, n.Children)
	}
}

// fillBodies gives each item of the tree its body.
func fillBodies(x *index.Index, ns []*TreeNode) error {
	for _, n := range ns {
		var err error
		if n.Body, err = x.Body(n.ID); err != nil {
			return err
		}
		if err := fillBodies(x, n.Children); err != nil {
			return err
		}
	}
	return nil
}

// treeRows lists the rows to arrange, in tree order. With in, it is that item and what is under it.
func treeRows(x *index.Index, f index.Filter, in string) ([]index.Row, error) {
	if in == "" {
		return x.List(f)
	}
	id, err := x.Resolve(in)
	if err != nil {
		return nil, fail("--in: %w", err)
	}
	f.In = id
	rows, err := x.List(f)
	if err != nil {
		return nil, err
	}
	top, _, err := x.Get(id)
	if err != nil {
		return nil, err
	}
	if len(f.Kinds) == 0 || slices.Contains(f.Kinds, top.Kind) {
		rows = append([]index.Row{top}, rows...)
	}
	return rows, nil
}

// buildTree arranges rows, which are in tree order, under their parents. A row whose parent is not among them is a root.
func buildTree(rows []index.Row) []*TreeNode {
	nodes := map[string]*TreeNode{}
	for _, r := range rows {
		nodes[r.ID] = &TreeNode{Row: r, Children: []*TreeNode{}}
	}
	var roots []*TreeNode
	for _, r := range rows {
		n := nodes[r.ID]
		if p, ok := nodes[r.EParent]; ok && r.EParent != "" && r.EParent != r.ID {
			p.Children = append(p.Children, n)
		} else {
			roots = append(roots, n)
		}
	}
	return roots
}

// CheckKinds fails when a name is not a kind of the preset.
func (e *Engine) CheckKinds(kinds []string) error {
	return checkValues("kind", kinds, e.p.KindNames())
}

func cleanForPath(raw string) (string, error) {
	if raw == "" {
		return "", nil
	}
	clean, ok := store.CleanPath(raw)
	if !ok {
		return "", usageErr("--for %q: %s", raw, store.PathRules)
	}
	return clean, nil
}

func (e *Engine) filterTreeRows(x *index.Index, rows []index.Row, q TreeRequest) ([]index.Row, error) {
	if q.Open {
		rows = slices.DeleteFunc(rows, func(r index.Row) bool { return r.Status == "" || e.p.IsClosed(r.Status) })
	}
	if len(q.Tags) > 0 {
		rows = slices.DeleteFunc(rows, func(r index.Row) bool {
			return !slices.ContainsFunc(r.Tags, func(t string) bool { return slices.Contains(q.Tags, t) })
		})
	}
	return e.filterByFor(x, rows, q.For)
}

func (e *Engine) filterByFor(x *index.Index, rows []index.Row, rawFor string) ([]index.Row, error) {
	target, err := cleanForPath(rawFor)
	if err != nil || target == "" {
		return rows, err
	}
	modPaths, err := modulePaths(x, e.p)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(rows, func(r index.Row) bool {
		return !matchesForPath(r, e.p, modPaths, target)
	}), nil
}

func modulePaths(x *index.Index, p *preset.Preset) (map[string]string, error) {
	all, err := x.List(index.Filter{})
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, r := range all {
		if k, ok := p.Kind(r.Kind); ok && k.Role == preset.RoleModule && r.Path != "" {
			out[r.ID] = r.Path
		}
	}
	return out, nil
}

func matchesForPath(r index.Row, p *preset.Preset, modPaths map[string]string, target string) bool {
	if len(r.Scopes) > 0 {
		return slices.ContainsFunc(r.Scopes, func(s string) bool { return pathMatches(s, target) })
	}
	if r.Module != "" {
		if mp := modPaths[r.Module]; mp != "" {
			return pathMatches(mp, target)
		}
	}
	if k, ok := p.Kind(r.Kind); ok && k.Role == preset.RoleModule && r.Path != "" {
		return pathMatches(r.Path, target)
	}
	return true
}

func pathMatches(a, b string) bool {
	return a == b || strings.HasPrefix(b, a+"/") || strings.HasPrefix(a, b+"/")
}

func fillRowBodies(x *index.Index, rows []index.Row) error {
	for i := range rows {
		b, err := x.Body(rows[i].ID)
		if err != nil {
			return err
		}
		rows[i].Body = b
	}
	return nil
}
