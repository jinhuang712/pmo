package engine

import (
	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/views"
)

// Walk says how a read follows the relations between items: from the items of From, along the relations of Follow,
// at most Depth steps, or with no limit for 0. A list keeps the items the walk reaches, in the order it reaches them;
// a tree draws the walk instead of the parents, from From or else from each kept item that no kept item leads to.
type Walk struct {
	From   []string
	Follow []string
	Depth  int
	// Reduce draws in a tree only the steps that no other path through the kept items gives.
	Reduce bool
}

func (w Walk) on() bool { return len(w.Follow) > 0 }

func (w Walk) validate(e *Engine) error {
	switch {
	case len(w.From) > 0 && !w.on():
		return usageErr("--from goes with --follow, which names the relations to follow from it")
	case w.Depth < 0:
		return usageErr("--depth takes a count of steps, or all")
	case w.Depth > 0 && !w.on():
		return usageErr("--depth goes with --follow")
	case w.Reduce && !w.on():
		return usageErr("--reduce goes with --follow")
	}
	return checkValues("--follow: relation", w.Follow, views.RelationNames(e.p))
}

// startless refuses a walk with no start in a read that cannot draw one.
func (w Walk) startless(read string) error {
	if w.on() && len(w.From) == 0 {
		return usageErr("%s: --follow needs --from, the items to follow the relations from", read)
	}
	return nil
}

// starts resolves the items a walk starts from.
func (w Walk) starts(x *index.Index) ([]string, error) {
	var out []string
	for _, ref := range w.From {
		id, err := x.Resolve(ref)
		if err != nil {
			return nil, fail("--from: %w", err)
		}
		out = append(out, id)
	}
	return out, nil
}

// followsWork reports whether every step stays within the work of the
// starting checkpoints, so their delivery positions apply to the rows.
func (w Walk) followsWork(delivery string) bool {
	for _, rel := range w.Follow {
		if rel != delivery && rel != views.RelOwns {
			return false
		}
	}
	return w.on()
}

// walkList keeps the rows that the walk reaches, in the order it reaches them.
func (e *Engine) walkList(x *index.Index, rows []index.Row, w Walk) ([]index.Row, error) {
	if !w.on() {
		return rows, nil
	}
	starts, err := w.starts(x)
	if err != nil {
		return nil, err
	}
	rs, _, err := views.ReadRelations(x, e.p)
	if err != nil {
		return nil, err
	}
	kept := make(map[string]index.Row, len(rows))
	for _, r := range rows {
		kept[r.ID] = r
	}
	scoped := w.followsWork(e.p.DeliveryLink)
	out := []index.Row{}
	for _, id := range rs.Reach(starts, w.Follow, w.Depth) {
		if r, ok := kept[id]; ok {
			// When deliveries disagree the row has no single step. A walk
			// from a checkpoint can still name its own placement.
			if scoped && r.Step == "" {
				r.Step = x.DeliveryStep(id, starts...)
			}
			out = append(out, r)
		}
	}
	return out, nil
}

// walkTree draws the walk through the kept rows, as a tree whose nodes say the relation each was reached by.
func (e *Engine) walkTree(x *index.Index, rows []index.Row, w Walk) ([]*TreeNode, error) {
	starts, err := w.starts(x)
	if err != nil {
		return nil, err
	}
	rs, byID, err := views.ReadRelations(x, e.p)
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(rows))
	for i, r := range rows {
		ids[i], byID[r.ID] = r.ID, r
	}
	var node func(b *views.Branch, parent string) *TreeNode
	node = func(b *views.Branch, parent string) *TreeNode {
		n := &TreeNode{Row: byID[b.ID], Via: b.Rel, Why: b.Why, Shared: b.Shared, Loop: b.Loop, Cut: b.Cut, Children: []*TreeNode{}}
		if b.Rel == e.p.DeliveryLink || b.Rel == views.RelOwns {
			n.Step = x.DeliveryStep(b.ID, parent)
		}
		for _, c := range b.Children {
			n.Children = append(n.Children, node(c, b.ID))
		}
		return n
	}
	if w.Reduce {
		rs = rs.Reduced(ids, starts, w.Follow)
	}
	roots := []*TreeNode{}
	for _, b := range rs.Forest(ids, starts, w.Follow, w.Depth) {
		roots = append(roots, node(b, ""))
	}
	return roots, nil
}
