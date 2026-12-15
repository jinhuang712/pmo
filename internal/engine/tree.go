package engine

import (
	"slices"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/views"
)

// TreeNode is an item with the items under it.
type TreeNode struct {
	index.Row
	Body string      `json:"body,omitempty"` // when the body was asked for
	Work *views.Work `json:"work,omitempty"` // of a checkpoint
	// Via is, in a tree that follows relations, the relation the item was reached by; Shared says it was drawn in
	// full above, Loop that it leads back to an item above it, and Cut that more lies past the depth of the walk.
	Via string `json:"via,omitempty"`
	// Why is, for a wait that no link records, its reason: place for a milestone that waits by its place for a
	// checkpoint before it on its road, shipped for a release that waits for a stop it ships.
	Why      string      `json:"why,omitempty"`
	Shared   bool        `json:"shared,omitempty"`
	Loop     bool        `json:"loop,omitempty"`
	Cut      bool        `json:"cut,omitempty"`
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
	// Facts keeps the items whose derived facts pass every one of these filters.
	Facts []views.KeyFilter
	// Derive names more derived facts to give each item, beside those that the filters name.
	Derive []string
	// Walk draws the tree along relations instead of the parents.
	Walk Walk
	// Sort orders the roots and the children of every item by these keys, as a list sorts its rows.
	Sort []string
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
	if err := e.checkQueries(q.Facts, q.Derive, q.Walk); err != nil {
		return nil, err
	}
	keys, err := parseSort(q.Sort)
	if err != nil {
		return nil, err
	}
	var t *Tree
	err = e.read(func(path string, x *index.Index) error {
		roots, err := e.gatherTree(x, path, q)
		if err != nil {
			return err
		}
		e.sortTree(keys, roots)
		t = &Tree{Roots: nonNil(roots)}
		if len(q.Kinds) > 0 && !q.Walk.on() {
			t.Groups, err = byModule(x, roots)
		}
		return err
	})
	return t, err
}

// gatherTree arranges the items that were asked for under their parents.
func (e *Engine) gatherTree(x *index.Index, path string, q TreeRequest) ([]*TreeNode, error) {
	rows, err := treeRows(x, index.Filter{Kinds: q.Kinds}, q.In)
	if err != nil {
		return nil, err
	}
	if rows, err = e.filterTreeRows(x, rows, q); err != nil {
		return nil, err
	}
	if rows, err = e.filterFacts(x, path, rows, q.Facts, (ListRequest{Facts: q.Facts, Derive: q.Derive, Sort: q.Sort}).factNames()); err != nil {
		return nil, err
	}
	if err := e.markReplaced(x, rows); err != nil {
		return nil, err
	}
	roots, err := e.arrange(x, rows, q.Walk)
	if err != nil {
		return nil, err
	}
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
// arrange draws the rows as a tree: along the relations of the walk when there is one, else under their parents.
func (e *Engine) arrange(x *index.Index, rows []index.Row, w Walk) ([]*TreeNode, error) {
	if w.on() {
		return e.walkTree(x, rows, w)
	}
	return buildTree(rows), nil
}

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
