package views

import (
	"maps"
	"slices"

	"github.com/jinhuang712/pmo/internal/index"
)

// factBuilder works out the derived facts of the items of one read, each part once: the open stops of the road, the
// waits between them, their cycles and their depths.
type factBuilder struct {
	r      *road
	groups map[string]bool
	// open are the checkpoints, milestones and releases that are not closed: the stops that can still be waited for.
	open map[string]bool
	// cycle are the open stops that wait for themselves through open stops.
	cycle map[string]bool
	// depth are the depths of the open stops that are neither in nor behind a cycle.
	depth map[string]int
	factSources
}

func newFactBuilder(r *road, rows []index.Row, groups map[string]bool) *factBuilder {
	b := &factBuilder{r: r, groups: groups, open: map[string]bool{}}
	stops := r.stopKinds()
	for _, row := range rows {
		if slices.Contains(stops, row.Kind) && !r.p.IsClosed(row.Status) {
			b.open[row.ID] = true
		}
	}
	b.cycle = b.cycles()
	b.depth = b.depths()
	return b
}

// stopKinds are the kinds that wait for others on the road: checkpoints, milestones and releases.
func (r *road) stopKinds() []string {
	if lt, ok := r.p.LinkType(r.p.WaitLink); ok {
		return lt.From
	}
	return nil
}

// openNext lists the open stops that an open stop waits for directly.
func (b *factBuilder) openNext(id string) []string {
	return slices.DeleteFunc(slices.Clone(b.r.wait[id]), func(n string) bool { return !b.open[n] })
}

func (b *factBuilder) openWaits(row index.Row) *int {
	if !b.open[row.ID] {
		return nil
	}
	n := len(b.r.upstreamOpenStops(row.ID, b.open))
	return &n
}

// upstreamOpenStops lists the open stops that a stop waits for: those it names, and on through each open milestone
// or release it names, to the stops that one waits for. A checkpoint ends the path, and so does a closed stop.
func (r *road) upstreamOpenStops(id string, open map[string]bool) []string {
	var found []string
	seen := map[string]bool{id: true}
	queue := slices.Clone(r.wait[id])
	for len(queue) > 0 {
		next := queue[0]
		queue = queue[1:]
		if seen[next] || !open[next] {
			continue
		}
		seen[next] = true
		found = append(found, next)
		if r.byID[next].Kind != r.p.CheckpointKind() {
			queue = append(queue, r.wait[next]...)
		}
	}
	return found
}

func (b *factBuilder) roadDepth(row index.Row) *int {
	d, ok := b.depth[row.ID]
	if !ok {
		return nil
	}
	return &d
}

func (b *factBuilder) waitCycle(row index.Row) *bool {
	if !b.open[row.ID] {
		return nil
	}
	in := b.cycle[row.ID]
	return &in
}

func (b *factBuilder) openBlockers(row index.Row) *int {
	if row.Status == "" || b.r.p.IsClosed(row.Status) {
		return nil
	}
	n := 0
	for _, src := range b.r.stop[row.ID] {
		if b.r.holds(src) {
			n++
		}
	}
	return &n
}

func (b *factBuilder) owner(row index.Row) *[]string {
	if slices.Contains(b.r.stopKinds(), row.Kind) {
		return nil
	}
	_, cps := b.r.owner(row.ID)
	out := nonNil(slices.Clone(cps))
	return &out
}

// cycles finds the open stops that wait for themselves through open stops, as the strongly connected components of
// the waits between open stops that hold more than one stop, or one that waits for itself.
func (b *factBuilder) cycles() map[string]bool {
	t := tarjan{next: b.openNext, index: map[string]int{}, low: map[string]int{}, on: map[string]bool{}, in: map[string]bool{}}
	for _, id := range slices.Sorted(maps.Keys(b.open)) {
		if _, seen := t.index[id]; !seen {
			t.visit(id)
		}
	}
	return t.in
}

// depths gives each open stop that is neither in nor behind a cycle its depth.
func (b *factBuilder) depths() map[string]int {
	depth := map[string]int{}
	for changed := true; changed; {
		changed = false
		for id := range b.open {
			if _, done := depth[id]; done || b.cycle[id] {
				continue
			}
			if d, ok := stepAfter(b.openNext(id), depth); ok {
				depth[id], changed = d, true
			}
		}
	}
	return depth
}

// tarjan finds the strongly connected components of a graph, and keeps in those that form a cycle.
type tarjan struct {
	next  func(string) []string
	index map[string]int
	low   map[string]int
	on    map[string]bool
	stack []string
	in    map[string]bool
	count int
}

func (t *tarjan) visit(id string) {
	t.index[id], t.low[id] = t.count, t.count
	t.count++
	t.stack = append(t.stack, id)
	t.on[id] = true
	for _, n := range t.next(id) {
		if _, seen := t.index[n]; !seen {
			t.visit(n)
			t.low[id] = min(t.low[id], t.low[n])
		} else if t.on[n] {
			t.low[id] = min(t.low[id], t.index[n])
		}
	}
	if t.low[id] == t.index[id] {
		t.pop(id)
	}
}

// pop takes a component off the stack, and keeps its stops when it forms a cycle.
func (t *tarjan) pop(root string) {
	var comp []string
	for {
		last := t.stack[len(t.stack)-1]
		t.stack = t.stack[:len(t.stack)-1]
		t.on[last] = false
		comp = append(comp, last)
		if last == root {
			break
		}
	}
	if len(comp) > 1 || slices.Contains(t.next(root), root) {
		for _, id := range comp {
			t.in[id] = true
		}
	}
}
