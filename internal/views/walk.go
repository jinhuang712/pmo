package views

import (
	"slices"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// The relations of containment, from the item above and from the item below, and of ownership, from a checkpoint
// and from an item it owns.
const (
	RelChildren = "children"
	RelParent   = "parent"
	RelOwns     = "owns"
	RelOwnedBy  = "owned-by"
)

// Relations are the relations of the items of a project, named from either end as show names them, such as
// waits-for and awaited-by, and the containment of the tree, as children and parent. Each leads to its items in the
// order that show lists them: the work of a checkpoint in the order of its work, the children in the order of the tree.
type Relations struct {
	next map[string]map[string][]string
	// why holds, by relation and its two ends, the reason of a wait that no link records: by place or by a release.
	why map[[3]string]string
}

// RelationNames are the relations of a project that a walk can follow: children and parent, owns and owned-by, then
// each link and its inverse.
func RelationNames(p *preset.Preset) []string {
	names := []string{RelChildren, RelParent, RelOwns, RelOwnedBy}
	for _, lt := range p.LinkTypes {
		names = append(names, lt.Name)
		if lt.Inverse != "" && lt.Inverse != lt.Name {
			names = append(names, lt.Inverse)
		}
	}
	return names
}

// ReadRelations reads the relations of a project, with its items by ID.
func ReadRelations(x *index.Index, p *preset.Preset) (Relations, map[string]index.Row, error) {
	rows, err := x.List(index.Filter{})
	if err != nil {
		return Relations{}, nil, err
	}
	rs := Relations{next: map[string]map[string][]string{}, why: map[[3]string]string{}}
	byID := make(map[string]index.Row, len(rows))
	for _, r := range rows {
		byID[r.ID] = r
		if r.EParent != "" {
			rs.add(RelChildren, r.EParent, r.ID)
			rs.add(RelParent, r.ID, r.EParent)
		}
		if err := rs.readLinks(x, p, r.ID); err != nil {
			return Relations{}, nil, err
		}
	}
	links, err := x.Links()
	if err != nil {
		return Relations{}, nil, err
	}
	r := newRoad(p, rows, links)
	rs.addWaits(p, rows, r)
	rs.addOwners(rows, r)
	return rs, byID, nil
}

// addWaits adds the waits that no link records, after the recorded ones, each with its reason: the place of a stop on
// its road, or what a release ships.
func (rs Relations) addWaits(p *preset.Preset, rows []index.Row, r *road) {
	lt, ok := p.LinkType(p.WaitLink)
	if !ok {
		return
	}
	for _, row := range rows {
		for _, to := range r.wait[row.ID] {
			why := r.why[[2]string{row.ID, to}]
			if slices.Contains(why, WaitRecorded) {
				continue
			}
			rs.add(lt.Name, row.ID, to)
			rs.why[[3]string{lt.Name, row.ID, to}] = why[0]
			rs.add(lt.Inverse, to, row.ID)
			rs.why[[3]string{lt.Inverse, to, row.ID}] = why[0]
		}
	}
}

// addOwners adds ownership: from a checkpoint, each item it delivers, in the order of its work, followed at once by
// the items it owns through that item, in tree order; from an item, the checkpoints that own it, as the fact owner
// gives them. Both read road.owner, so the two ends and the fact never disagree, and a stop of the road, which the
// fact gives no owner, is owned along neither.
func (rs Relations) addOwners(rows []index.Row, r *road) {
	through := r.ownedThrough(rows)
	for _, row := range rows {
		for _, d := range rs.next[r.p.DeliveryLink][row.ID] {
			rs.addOwned(r, row.ID, d, through[d])
		}
		if r.ownable(row.ID) {
			_, cps := r.owner(row.ID)
			for _, cp := range cps {
				rs.add(RelOwnedBy, row.ID, cp)
			}
		}
	}
}

// addOwned adds what a checkpoint owns through an item it delivers: the item, then what stands under it.
func (rs Relations) addOwned(r *road, checkpoint, delivered string, under []string) {
	if r.ownable(delivered) {
		rs.add(RelOwns, checkpoint, delivered)
	}
	for _, u := range under {
		rs.add(RelOwns, checkpoint, u)
	}
}

// UnrecordedWait gives why a stop waits for another when no link makes the wait: place for a
// milestone and what stands before it on its road and for a checkpoint and a milestone before it, shipped for a
// release and what it ships, or "" when only a link makes it, or nothing does.
func UnrecordedWait(x *index.Index, p *preset.Preset, from, to string) (string, error) {
	r, _, _, err := readRoad(x, p)
	if err != nil {
		return "", err
	}
	for _, why := range r.why[[2]string{from, to}] {
		if why != WaitRecorded {
			return why, nil
		}
	}
	return "", nil
}

// readLinks reads the links of an item from both ends, each in the order that show lists them.
func (rs Relations) readLinks(x *index.Index, p *preset.Preset, id string) error {
	out, err := x.LinksOut(id)
	if err != nil {
		return err
	}
	for _, e := range out {
		rs.add(e.Type, id, e.OtherID)
	}
	in, err := x.LinksIn(id)
	if err != nil {
		return err
	}
	for _, e := range in {
		if lt, _ := p.LinkType(e.Type); lt.Inverse != "" {
			rs.add(lt.Inverse, id, e.OtherID)
		}
	}
	return nil
}

func (rs Relations) add(rel, from, to string) {
	if to == "" {
		return
	}
	if rs.next[rel] == nil {
		rs.next[rel] = map[string][]string{}
	}
	if !slices.Contains(rs.next[rel][from], to) {
		rs.next[rel][from] = append(rs.next[rel][from], to)
	}
}

// Edge is a step from an item to another along a relation, and for a wait that no link records, its reason.
type Edge struct {
	To  string
	Rel string
	Why string
}

// Next lists the steps from an item along any of the relations, in the order the relations are given.
func (rs Relations) Next(id string, rels []string) []Edge {
	var out []Edge
	for _, rel := range rels {
		for _, to := range rs.next[rel][id] {
			out = append(out, Edge{To: to, Rel: rel, Why: rs.why[[3]string{rel, id, to}]})
		}
	}
	return out
}

// Reach lists the items that a walk from the starts reaches along the relations, each once, in the order a walk
// breadth first reaches them, within depth steps or with no limit for 0, and leaves out the starts.
func (rs Relations) Reach(starts, rels []string, depth int) []string {
	seen := map[string]bool{}
	for _, s := range starts {
		seen[s] = true
	}
	var out []string
	front := slices.Clone(starts)
	for step := 0; len(front) > 0 && (depth <= 0 || step < depth); step++ {
		front = rs.step(front, rels, seen)
		out = append(out, front...)
	}
	return out
}

// step lists the items that the relations lead to from the items of front in one step, each once, leaving out those
// seen, which it marks.
func (rs Relations) step(front, rels []string, seen map[string]bool) []string {
	var next []string
	for _, id := range front {
		for _, e := range rs.Next(id, rels) {
			if !seen[e.To] {
				seen[e.To] = true
				next = append(next, e.To)
			}
		}
	}
	return next
}

// Branch is an item in the tree that a walk draws: the relation it was reached by, and whether it was drawn before
// (Shared), closes a loop back to an item above it (Loop), or has more along the relations past the depth (Cut). A
// branch that is shared or closes a loop has no children of its own.
type Branch struct {
	ID       string    `json:"id"`
	Rel      string    `json:"via,omitempty"`
	Why      string    `json:"why,omitempty"`
	Shared   bool      `json:"shared,omitempty"`
	Loop     bool      `json:"loop,omitempty"`
	Cut      bool      `json:"cut,omitempty"`
	Children []*Branch `json:"children,omitempty"`
}

// Forest draws the walk along the relations through the kept items, which come in the order of the tree. With
// starts, the trees start there; without, at each kept item that no kept item leads to, and then at the first item
// of each loop that no such item reaches. Each item is drawn once in full, and depth counts the steps from a start,
// with no limit for 0.
func (rs Relations) Forest(kept, starts, rels []string, depth int) []*Branch {
	in := map[string]bool{}
	for _, id := range kept {
		in[id] = true
	}
	w := forestWalk{rs: rs, rels: rels, depth: depth, in: in, drawn: map[string]bool{}}
	if len(starts) > 0 {
		for _, s := range starts {
			w.roots = append(w.roots, w.draw(s, Edge{}, nil))
		}
		return w.roots
	}
	for _, id := range append(rs.unled(kept, rels), kept...) {
		if !w.drawn[id] {
			w.roots = append(w.roots, w.draw(id, Edge{}, nil))
		}
	}
	return w.roots
}

// unled lists the items of kept that no item of kept leads to along the relations.
func (rs Relations) unled(kept, rels []string) []string {
	led := map[string]bool{}
	for _, id := range kept {
		for _, e := range rs.Next(id, rels) {
			led[e.To] = true
		}
	}
	return slices.DeleteFunc(slices.Clone(kept), func(id string) bool { return led[id] })
}

// forestWalk is one drawing of a walk.
type forestWalk struct {
	rs    Relations
	rels  []string
	depth int
	in    map[string]bool
	drawn map[string]bool
	roots []*Branch
}

// draw draws an item reached by the edge, below the items of path, and what it leads to.
func (w *forestWalk) draw(id string, by Edge, path []string) *Branch {
	b := &Branch{ID: id, Rel: by.Rel, Why: by.Why}
	switch {
	case slices.Contains(path, id):
		b.Loop = true
		return b
	case w.drawn[id]:
		b.Shared = true
		return b
	}
	w.drawn[id] = true
	next := slices.DeleteFunc(w.rs.Next(id, w.rels), func(e Edge) bool { return !w.in[e.To] })
	if w.depth > 0 && len(path) >= w.depth {
		b.Cut = len(next) > 0
		return b
	}
	below := append(slices.Clone(path), id)
	for _, e := range next {
		b.Children = append(b.Children, w.draw(e.To, e, below))
	}
	return b
}
