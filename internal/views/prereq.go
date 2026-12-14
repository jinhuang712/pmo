package views

import (
	"cmp"
	"math"
	"slices"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// PrereqGraph is what the page draws of the open prerequisites of an open checkpoint, milestone or release: on top,
// the waits between them in columns from left to right, each a wait that no other path of waits gives; below, the
// tree of the walk from the stop, which keeps every wait.
type PrereqGraph struct {
	Nodes []PrereqNode `json:"nodes,omitempty"`
	Edges []PrereqEdge `json:"edges,omitempty"`
	// Loop says that some of them wait for each other in a cycle: no order can be drawn, so Nodes is empty, and the
	// tree says where each loop closes.
	Loop bool    `json:"loop,omitempty"`
	Tree *Branch `json:"tree"`
}

// PrereqNode is a stop in the graph: its column, 0 for one that waits for none of the others, and its row, 0 on the
// longest chain of waits to the stop, which runs straight, negative above it and positive below.
type PrereqNode struct {
	ID  string `json:"id"`
	Col int    `json:"col"`
	Row int    `json:"row"`
}

// PrereqEdge is a wait drawn from a prerequisite to the stop that waits for it, each by its place in Nodes, with the
// row that the line runs on at each column from the one to the other, the two ends included.
type PrereqEdge struct {
	From int   `json:"from"`
	To   int   `json:"to"`
	Rows []int `json:"rows"`
}

// prereqs works out the prerequisite graphs of the stops of a project, from one reading of its relations.
type prereqs struct {
	rs   Relations
	rels []string
	// open are the checkpoints, milestones and releases that are not closed; order is the place of each item in the
	// order of the store, which breaks every tie.
	open  map[string]bool
	order map[string]int
}

func newPrereqs(p *preset.Preset, rows []index.Row, rs Relations) *prereqs {
	q := &prereqs{rs: rs, rels: []string{p.WaitLink, p.ShipLink}, open: map[string]bool{}, order: map[string]int{}}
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

// of gives the graph of an open stop, or nil when it waits for nothing open. A release waits for what it ships, too.
func (q *prereqs) of(id string) *PrereqGraph {
	if !q.open[id] {
		return nil
	}
	before := q.reach(id)
	if len(before) == 1 {
		return nil
	}
	ids := q.sorted(before)
	g := &PrereqGraph{Tree: q.rs.Forest(ids, []string{id}, q.rels, 0)[0]}
	t := tarjan{next: func(n string) []string { return before[n] }, index: map[string]int{}, low: map[string]int{}, on: map[string]bool{}, in: map[string]bool{}}
	for _, n := range ids {
		if _, seen := t.index[n]; !seen {
			t.visit(n)
		}
	}
	if len(t.in) > 0 {
		g.Loop = true
		return g
	}
	l := newLayout(id, ids, reduce(before))
	g.Nodes, g.Edges = l.place()
	return g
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

// reduce keeps of the direct waits of each stop those that no other path of waits gives: a wait for p is dropped when
// another stop it waits for already waits for p, directly or not.
func reduce(before map[string][]string) map[string][]string {
	memo := map[string]map[string]bool{}
	var above func(n string) map[string]bool
	above = func(n string) map[string]bool {
		if m, ok := memo[n]; ok {
			return m
		}
		m := map[string]bool{}
		memo[n] = m
		for _, p := range before[n] {
			m[p] = true
			for a := range above(p) {
				m[a] = true
			}
		}
		return m
	}
	out := map[string][]string{}
	for n, ps := range before {
		out[n] = slices.DeleteFunc(slices.Clone(ps), func(p string) bool {
			return slices.ContainsFunc(ps, func(o string) bool { return o != p && above(o)[p] })
		})
	}
	return out
}

// layout places the stops of one graph: each in the column after the deepest stop it waits for, the longest chain to
// the target straight on row 0, and every other stop and every line that crosses a column on the free row nearest to
// where its neighbours pull it.
type layout struct {
	target string
	ids    []string
	before map[string][]string
	col    map[string]int
	row    map[string]int
	taken  map[[2]int]bool
	// runs holds, for each wait by its two ends, the row of its line at each column it crosses.
	runs map[[2]string]map[int]int
}

func newLayout(target string, ids []string, before map[string][]string) *layout {
	l := &layout{target: target, ids: ids, before: before, col: map[string]int{}, row: map[string]int{}, taken: map[[2]int]bool{}, runs: map[[2]string]map[int]int{}}
	for _, n := range ids {
		l.column(n)
	}
	return l
}

func (l *layout) column(n string) int {
	if c, ok := l.col[n]; ok {
		return c
	}
	c := 0
	for _, p := range l.before[n] {
		c = max(c, l.column(p)+1)
	}
	l.col[n] = c
	return c
}

// place gives the nodes and the edges of the graph, laid out.
func (l *layout) place() ([]PrereqNode, []PrereqEdge) {
	for _, n := range l.spine() {
		l.put(n, 0)
	}
	for c := 0; c <= l.col[l.target]; c++ {
		l.placeRuns(c)
		for _, n := range l.ids {
			if _, done := l.row[n]; !done && l.col[n] == c {
				l.put(n, l.nearestFree(c, l.pull(n)))
			}
		}
	}
	return l.result()
}

// spine is the longest chain of waits that ends at the target, each link the first in the order of the store among
// the stops one column before.
func (l *layout) spine() []string {
	chain := []string{l.target}
	for n := l.target; len(l.before[n]) > 0; {
		i := slices.IndexFunc(l.ids, func(p string) bool { return slices.Contains(l.before[n], p) && l.col[p] == l.col[n]-1 })
		n = l.ids[i]
		chain = append(chain, n)
	}
	return chain
}

func (l *layout) put(n string, r int) {
	l.row[n] = r
	l.taken[[2]int{l.col[n], r}] = true
}

// placeRuns gives each line that crosses column c a row there: the row it ran on in the column before, or the free
// row nearest to it.
func (l *layout) placeRuns(c int) {
	for _, n := range l.ids {
		for _, p := range l.before[n] {
			if l.col[p] < c && c < l.col[n] {
				l.placeRun(p, n, c)
			}
		}
	}
}

// placeRun gives the line of the wait of n for p its row in column c.
func (l *layout) placeRun(p, n string, c int) {
	key := [2]string{p, n}
	if l.runs[key] == nil {
		l.runs[key] = map[int]int{}
	}
	from := l.row[p]
	if c-1 > l.col[p] {
		from = l.runs[key][c-1]
	}
	r := l.nearestFree(c, float64(from))
	l.runs[key][c] = r
	l.taken[[2]int{c, r}] = true
}

// pull is where the placed stops that n waits for, and the placed stops that wait for it, pull it: the mean of their
// rows, or 0 for none.
func (l *layout) pull(n string) float64 {
	sum, count := 0, 0
	for _, m := range l.ids {
		_, placed := l.row[m]
		if placed && (slices.Contains(l.before[n], m) || slices.Contains(l.before[m], n)) {
			sum += l.row[m]
			count++
		}
	}
	if count == 0 {
		return 0
	}
	return float64(sum) / float64(count)
}

// nearestFree is the free row of column c nearest to want, the upper one on a tie.
func (l *layout) nearestFree(c int, want float64) int {
	best, bestDist := 0, math.Inf(1)
	for d := 0; d <= len(l.ids)*2+2; d++ {
		for _, r := range []int{int(math.Floor(want)) - d, int(math.Ceil(want)) + d} {
			if l.taken[[2]int{c, r}] {
				continue
			}
			if dist := math.Abs(float64(r) - want); dist < bestDist || (dist == bestDist && r < best) {
				best, bestDist = r, dist
			}
		}
	}
	return best
}

func (l *layout) result() ([]PrereqNode, []PrereqEdge) {
	at := map[string]int{}
	nodes := make([]PrereqNode, len(l.ids))
	for i, n := range l.ids {
		at[n] = i
		nodes[i] = PrereqNode{ID: n, Col: l.col[n], Row: l.row[n]}
	}
	var edges []PrereqEdge
	for _, n := range l.ids {
		for _, p := range l.before[n] {
			rows := []int{l.row[p]}
			for c := l.col[p] + 1; c < l.col[n]; c++ {
				rows = append(rows, l.runs[[2]string{p, n}][c])
			}
			edges = append(edges, PrereqEdge{From: at[p], To: at[n], Rows: append(rows, l.row[n])})
		}
	}
	return nodes, edges
}

// fillWaits gives each open checkpoint, milestone and release of the page the graph of its open prerequisites.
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
