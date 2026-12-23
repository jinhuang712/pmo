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

// OwnershipGaps records open work newly without a checkpoint, work left
// only in archived or dropped checkpoints and new conflicts. An unplanned
// item names its open parent checkpoint as a possible destination. A question
// without a checkpoint stands apart, since it is missing the work that waits for it.
type OwnershipGaps struct {
	Unplanned map[string]string
	Questions []string
	Multiple  map[string][]string
	AwayOnly  []string
}

// NewOwnershipGaps compares the endpoints of a write. Intermediate placements
// in a batch do not count. An explicit child placement overrides inheritance.
func NewOwnershipGaps(before, after *index.Index, p *preset.Preset, original map[string]string) (OwnershipGaps, error) {
	old, _, oldGroups, err := readRoad(before, p)
	if err != nil {
		return OwnershipGaps{}, err
	}
	now, rows, groups, err := readRoad(after, p)
	if err != nil {
		return OwnershipGaps{}, err
	}
	gaps := now.ownershipGaps(old, now.unplannedSet(rows, groups), original)
	for _, row := range rows {
		if !now.onlyAway(row, groups) {
			continue
		}
		prev, existed := old.byID[cmp.Or(original[row.ID], row.ID)]
		if !existed || !old.onlyAway(prev, oldGroups) {
			gaps.AwayOnly = append(gaps.AwayOnly, row.ID)
		}
	}
	return gaps, nil
}

// onlyAway keeps schedulable open work with a recorded placement but no
// owner left on the road. A direct placement still overrides a parent's.
func (r *road) onlyAway(row index.Row, groups map[string]bool) bool {
	return !r.p.IsClosed(row.Status) && r.schedulable(row, groups) && len(r.awayOwners(row)) > 0
}

func (r *road) awayOwners(row index.Row) []string {
	_, owners := r.owner(row.ID)
	for _, id := range owners {
		cp, ok := r.byID[id]
		if !ok || cp.Kind != r.p.CheckpointKind() || !r.p.IsAway(cp.Status) {
			return nil
		}
	}
	return owners
}

func (r *road) ownershipGaps(old *road, unplanned map[string]bool, original map[string]string) OwnershipGaps {
	gaps := OwnershipGaps{Unplanned: map[string]string{}, Multiple: map[string][]string{}}
	for id := range unplanned {
		row := r.byID[id]
		prev, existed := old.byID[cmp.Or(original[id], id)]
		if r.p.IsClosed(row.Status) || (existed && !old.delivered(prev)) {
			continue
		}
		if row.Class == r.p.AskClass {
			gaps.Questions = append(gaps.Questions, id)
			continue
		}
		gaps.Unplanned[id] = r.parentCheckpoint(row)
	}
	slices.Sort(gaps.Questions)
	r.addConflicts(&gaps, old, original)
	return gaps
}

// addConflicts adds the items that more than one checkpoint delivers since the write.
func (r *road) addConflicts(gaps *OwnershipGaps, old *road, original map[string]string) {
	for id, links := range r.in {
		if len(links) < 2 {
			continue
		}
		owners := r.deliverers(r.byID[id])
		prev := old.byID[cmp.Or(original[id], id)]
		if len(owners) > 1 && gainedOwner(old.deliverers(prev), owners, original) {
			gaps.Multiple[id] = owners
		}
	}
}

func (r *road) parentCheckpoint(row index.Row) string {
	if parent := r.byID[row.EParent]; parent.Kind == r.p.CheckpointKind() && !r.p.IsClosed(parent.Status) {
		return parent.ID
	}
	return ""
}

func gainedOwner(before, after []string, original map[string]string) bool {
	return slices.ContainsFunc(after, func(id string) bool {
		return !slices.Contains(before, cmp.Or(original[id], id))
	})
}

func (r *road) unplannedSet(rows []index.Row, group map[string]bool) map[string]bool {
	out := map[string]bool{}
	for _, row := range rows {
		if r.schedulable(row, group) && !r.delivered(row) {
			out[row.ID] = true
		}
	}
	return out
}

// Resolve the placement before filtering closed checkpoints. An explicit
// placement still wins when closed. Containment alone never schedules work.
func (r *road) checkpointsOf(id string) []index.Row {
	_, owners := r.placement(id)
	var out []index.Row
	for _, cp := range append([]string{id}, owners...) {
		if row := r.byID[cp]; row.Kind == r.p.CheckpointKind() && !r.p.IsClosed(row.Status) {
			out = append(out, row)
		}
	}
	return out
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

// deliveryOrder lists a source's deliveries in work order, sorting them on first use.
func (r *road) deliveryOrder(id string) []string {
	work := r.out[id]
	if len(work) > 1 && !r.ordered[id] {
		slices.SortStableFunc(work, func(a, b string) int { return index.CompareWork(r.workRow(id, a), r.workRow(id, b)) })
		if r.ordered == nil {
			r.ordered = make(map[string]bool)
		}
		r.ordered[id] = true
	}
	return work
}

// workRow is an item as the work of a checkpoint holds it: with its place in that work as its step.
func (r *road) workRow(checkpoint, id string) index.Row {
	row := r.byID[id]
	row.Step = r.at[[2]string{checkpoint, id}]
	return row
}

// owed lists what a checkpoint still has to deliver or has delivered. An item that was put away is not owed, and
// neither is one that is never done, such as a decision: the link to it is a reference.
func (r *road) owed(id string) []index.Row {
	var out []index.Row
	for _, dst := range r.deliveryOrder(id) {
		if row, ok := r.byID[dst]; ok && !r.p.IsAway(row.Status) && r.completes(row) {
			out = append(out, r.workRow(id, dst))
		}
	}
	return out
}
