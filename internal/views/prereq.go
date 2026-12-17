package views

import (
	"cmp"
	"slices"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// OpenWaits are the open stops that an open checkpoint, milestone or release waits for, directly or through others, in
// the order of the road, where none stands before one it waits for. Loop says that some of them wait for each other in a
// cycle: then there is no order, and they come as a walk back from the stop meets them.
type OpenWaits struct {
	Order []string `json:"order"`
	Loop  bool     `json:"loop,omitempty"`
}

// prereqs works out the open prerequisites of the stops of a project, from one reading of its relations.
type prereqs struct {
	rs   Relations
	rels []string
	// open are the checkpoints, milestones and releases that are not closed; order is the place of each item in the
	// order of the store, which breaks every tie.
	open  map[string]bool
	order map[string]int
}

func newPrereqs(p *preset.Preset, rows []index.Row, rs Relations) *prereqs {
	q := &prereqs{rs: rs, rels: []string{p.WaitLink}, open: map[string]bool{}, order: map[string]int{}}
	var stops []string
	if lt, ok := p.LinkType(p.WaitLink); ok {
		stops = lt.From
	}
	for i, r := range rows {
		q.order[r.ID] = i
		if slices.Contains(stops, r.Kind) && r.Status != "" && !p.IsClosed(r.Status) {
			q.open[r.ID] = true
		}
	}
	return q
}

// of gives what an open stop waits for, or nil when it waits for nothing open.
func (q *prereqs) of(id string) *OpenWaits {
	if !q.open[id] {
		return nil
	}
	before := q.reach(id)
	if len(before) == 1 {
		return nil
	}
	ids := q.sorted(before)
	t := tarjan{next: func(n string) []string { return before[n] }, index: map[string]int{}, low: map[string]int{}, on: map[string]bool{}, in: map[string]bool{}}
	for _, n := range ids {
		if _, seen := t.index[n]; !seen {
			t.visit(n)
		}
	}
	w := &OpenWaits{Loop: len(t.in) > 0}
	if w.Loop {
		w.Order = met(q.rs.Forest(ids, []string{id}, q.rels, 0))
	} else {
		w.Order = roadOrder(ids, before)
	}
	w.Order = slices.DeleteFunc(w.Order, func(n string) bool { return n == id })
	return w
}

// met lists the items of a walk in the order it meets them, each once.
func met(walk []*Branch) []string {
	var out []string
	for _, b := range walk {
		for _, id := range append([]string{b.ID}, met(b.Children)...) {
			if !slices.Contains(out, id) {
				out = append(out, id)
			}
		}
	}
	return out
}

// reach maps the stop and each open stop it waits for through open stops to the open stops it waits for directly.
func (q *prereqs) reach(id string) map[string][]string {
	before := map[string][]string{}
	queue := []string{id}
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		if _, done := before[n]; done {
			continue
		}
		before[n] = []string{}
		for _, e := range q.rs.Next(n, q.rels) {
			if q.open[e.To] && !slices.Contains(before[n], e.To) {
				before[n] = append(before[n], e.To)
				queue = append(queue, e.To)
			}
		}
	}
	return before
}

func (q *prereqs) sorted(set map[string][]string) []string {
	ids := make([]string, 0, len(set))
	for n := range set {
		ids = append(ids, n)
	}
	slices.SortFunc(ids, func(a, b string) int { return cmp.Compare(q.order[a], q.order[b]) })
	return ids
}

// roadOrder puts the stops in the order of the store, which is the order of the road, but never a stop before one it
// waits for: each next is the first in the order of the store of those whose waits all come before it.
func roadOrder(ids []string, before map[string][]string) []string {
	placed := map[string]bool{}
	out := make([]string, 0, len(ids))
	for len(out) < len(ids) {
		i := slices.IndexFunc(ids, func(n string) bool {
			return !placed[n] && !slices.ContainsFunc(before[n], func(p string) bool { return !placed[p] })
		})
		placed[ids[i]] = true
		out = append(out, ids[i])
	}
	return out
}

// fillWaits gives each open checkpoint, milestone and release of the page its open prerequisites.
func fillWaits(x *index.Index, p *preset.Preset, rows []index.Row, d *pageData) error {
	rs, _, err := ReadRelations(x, p)
	if err != nil {
		return err
	}
	q := newPrereqs(p, rows, rs)
	for i := range d.Items {
		d.Items[i].Waits = q.of(d.Items[i].ID)
	}
	return nil
}
