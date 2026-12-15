package views

import (
	"cmp"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// Work is how much of what a checkpoint delivers is proven.
type Work struct {
	Done int `json:"done"`
	Of   int `json:"of"`
}

// WorkOf counts the work of each checkpoint that has some.
func WorkOf(x *index.Index, p *preset.Preset) (map[string]Work, error) {
	rows, err := x.List(index.Filter{})
	if err != nil {
		return nil, err
	}
	links, err := x.Links()
	if err != nil {
		return nil, err
	}
	out, r := map[string]Work{}, newRoad(p, rows, links)
	for id := range r.out {
		if owed := r.owed(id); len(owed) > 0 {
			out[id] = Work{Done: r.proven(owed), Of: len(owed)}
		}
	}
	return out, nil
}

// UnplannedSet reports which items are schedulable leaf work items with no delivering checkpoint,
// either directly or through an ancestor item.
func UnplannedSet(x *index.Index, p *preset.Preset) (map[string]bool, error) {
	rows, err := x.List(index.Filter{})
	if err != nil {
		return nil, err
	}
	links, err := x.Links()
	if err != nil {
		return nil, err
	}
	return newRoad(p, rows, links).unplannedSet(rows), nil
}

func (r *road) unplannedSet(rows []index.Row) map[string]bool {
	group := featureGroups(r.p, rows)
	out := map[string]bool{}
	for _, row := range rows {
		if r.schedulable(row, group) && !r.delivered(row) {
			out[row.ID] = true
		}
	}
	return out
}

// next finds what comes next in a checkpoint: the first open item in the order of its work that nothing stops.
// Where the first has no place in an order, nobody has said what comes next.
func (r *road) next(checkpoint string) *OpenItem {
	for _, row := range r.owed(checkpoint) {
		if !r.actionable(row) || r.blocked(row.ID) {
			continue
		}
		if row.Step == "" {
			return nil
		}
		return &OpenItem{ID: row.ID, Priority: row.Priority, Status: row.Status, Title: row.Title}
	}
	return nil
}

// unordered counts the open items of the work of a checkpoint that nothing stops and that have no place in its order,
// when that is why nothing comes next. Work in an order comes before work with none, so when the first such item has
// no place, none of them has.
func (r *road) unordered(checkpoint string) int {
	if r.next(checkpoint) != nil {
		return 0
	}
	n := 0
	for _, row := range r.owed(checkpoint) {
		if r.actionable(row) && !r.blocked(row.ID) && row.Step == "" {
			n++
		}
	}
	return n
}

// allBlocked counts the open items of the work of a checkpoint when every one of them is blocked, which is then why
// nothing comes next. It gives 0 when one is not.
func (r *road) allBlocked(checkpoint string) int {
	n := 0
	for _, row := range r.owed(checkpoint) {
		if !r.actionable(row) {
			continue
		}
		if !r.blocked(row.ID) {
			return 0
		}
		n++
	}
	return n
}

// evalsLeft counts the evals of the work of a checkpoint that have not passed, when no other open item of its work can
// be taken up, which is then why nothing comes next: a run measures an eval, and nobody takes it up as work.
func (r *road) evalsLeft(checkpoint string) int {
	n := 0
	for _, row := range r.owed(checkpoint) {
		if r.actionable(row) {
			return 0
		}
		if k, ok := r.p.Kind(row.Kind); ok && k.Eval && !r.isDone(row) {
			n++
		}
	}
	return n
}

// paused counts the open items of the work of a checkpoint that are on hold or halted, when nothing else of its work
// is open, which is then why nothing comes next.
func (r *road) paused(checkpoint string) int {
	n := 0
	for _, row := range r.owed(checkpoint) {
		switch {
		case r.p.IsClosed(row.Status) || r.isDone(row):
		case !r.p.IsSide(row.Status):
			return 0
		default:
			n++
		}
	}
	return n
}

// checkpointsOf lists the open checkpoints that an item is work for: itself, those that deliver it, or those of the
// item it sits under.
func (r *road) checkpointsOf(id string) []index.Row {
	for seen := map[string]bool{}; id != "" && !seen[id]; id = r.byID[id].EParent {
		seen[id] = true
		var out []index.Row
		for _, cp := range append([]string{id}, r.in[id]...) {
			if row := r.byID[cp]; row.Kind == r.p.CheckpointKind() && !r.p.IsClosed(row.Status) {
				out = append(out, row)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	return nil
}

// distance is how far along the road the work is that an item holds up.
type distance struct {
	place string // where the nearest checkpoint of that work stands, in tree order; "" when no checkpoint has it
	far   bool   // all of it belongs to far checkpoints
}

// isFar reports whether a checkpoint is still an idea with an open one before it. The one that the project is at is
// near, whatever its stage.
func (r *road) isFar(cp index.Row) bool {
	if cp.Status != r.p.FirstStatus() {
		return false
	}
	for _, row := range r.byID {
		if row.Kind == cp.Kind && row.Module == cp.Module && row.Order < cp.Order && !r.p.IsClosed(row.Status) {
			return true
		}
	}
	return false
}

func (r *road) distanceOf(held []string) distance {
	var d distance
	planned := false
	for _, id := range held {
		in := r.checkpointsOf(id)
		planned = planned || len(in) == 0
		for _, cp := range in {
			if r.isFar(cp) {
				continue
			}
			planned = true
			if d.place == "" || cp.Order < d.place {
				d.place = cp.Order
			}
		}
	}
	d.far = !planned
	return d
}

// compare puts near work first, and work that no checkpoint has last.
func (d distance) compare(other distance) int {
	if (d.place == "") != (other.place == "") {
		if other.place == "" {
			return -1
		}
		return 1
	}
	return strings.Compare(d.place, other.place)
}

// nearFirst sorts questions by how near the work is that they hold up, then by priority, and leaves out those that
// hold up far work only.
func (s *summarizer) nearFirst(rows []index.Row) []index.Row {
	at := map[string]distance{}
	for _, row := range rows {
		at[row.ID] = s.road.distanceOf(s.road.heldUp(row.ID))
	}
	rows = slices.DeleteFunc(rows, func(row index.Row) bool { return at[row.ID].far })
	sortRows(s.p, rows)
	slices.SortStableFunc(rows, func(a, b index.Row) int { return at[a.ID].compare(at[b.ID]) })
	return rows
}

// sortRows orders items by priority, the items with none last, and then in tree order.
func sortRows(p *preset.Preset, rows []index.Row) {
	rank := func(r index.Row) int {
		if i := slices.Index(p.Priorities, r.Priority); i >= 0 {
			return i
		}
		return len(p.Priorities)
	}
	slices.SortStableFunc(rows, func(a, b index.Row) int {
		if c := cmp.Compare(rank(a), rank(b)); c != 0 {
			return c
		}
		return index.CompareTree(a, b)
	})
}
