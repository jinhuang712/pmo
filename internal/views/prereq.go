package views

import (
	"cmp"
	"math"
	"slices"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// PrereqGraph is what the page draws of the open prerequisites of an open checkpoint, milestone or release, each a
// wait that no other path of waits gives. The road is cut into segments, each tied off by the milestone that ends it,
// and the last by the stop. On top, the waits from left to right, one stop to a column in the order of the road: a
// line for a wait within a segment or from a milestone into the next, and a mark for one that reaches across a
// segment. Below, a block for each segment.
type PrereqGraph struct {
	Nodes    []PrereqNode    `json:"nodes,omitempty"`
	Edges    []PrereqEdge    `json:"edges,omitempty"`
	Segments []PrereqSegment `json:"segments,omitempty"`
	// Loop says that some of them wait for each other in a cycle: no order can be drawn, so Nodes is empty, and Tree
	// is the walk from the stop along every wait, which says where each loop closes.
	Loop bool      `json:"loop,omitempty"`
	Tree []*Branch `json:"tree,omitempty"`
}

// PrereqNode is a stop in the graph: its column, its place in the order of the road; its row, 0 on the longest chain
// of lines to the stop, which runs straight, negative above it and positive below; its segment; and the stops it
// waits for across a segment, which no line draws.
type PrereqNode struct {
	ID     string   `json:"id"`
	Col    int      `json:"col"`
	Row    int      `json:"row"`
	Seg    int      `json:"seg"`
	Across []string `json:"across,omitempty"`
}

// PrereqSegment is a stretch of the road and the stop that ties it off, a milestone or the target: its other stops as
// a tree, each under the stop of the segment it waits for.
type PrereqSegment struct {
	Tree []*Branch `json:"tree,omitempty"`
	End  string    `json:"end"`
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
	// back is the inverse of waits-for, by which the tree below the graph grows toward the stop.
	back string
	// open are the checkpoints, milestones and releases that are not closed; order is the place of each item in the
	// order of the store, which breaks every tie.
	open  map[string]bool
	order map[string]int
	// gate are the milestones, which tie off a segment of the road.
	gate map[string]bool
}

func newPrereqs(p *preset.Preset, rows []index.Row, rs Relations) *prereqs {
	q := &prereqs{rs: rs, rels: []string{p.WaitLink}, open: map[string]bool{}, order: map[string]int{}, gate: map[string]bool{}}
	var stops []string
	if lt, ok := p.LinkType(p.WaitLink); ok {
		stops, q.back = lt.From, lt.Inverse
	}
	for i, r := range rows {
		q.order[r.ID] = i
		q.gate[r.ID] = r.Kind == p.GateKind()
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
	g := &PrereqGraph{}
	t := tarjan{next: func(n string) []string { return before[n] }, index: map[string]int{}, low: map[string]int{}, on: map[string]bool{}, in: map[string]bool{}}
	for _, n := range ids {
		if _, seen := t.index[n]; !seen {
			t.visit(n)
		}
	}
	if len(t.in) > 0 {
		g.Loop, g.Tree = true, q.rs.Forest(ids, []string{id}, q.rels, 0)
		return g
	}
	reduced := reduce(before)
	s := q.segments(id, roadOrder(ids, reduced), reduced)
	g.Nodes, g.Edges = newLayout(id, s.order, s.lines).place()
	for i := range g.Nodes {
		g.Nodes[i].Seg, g.Nodes[i].Across = s.seg[g.Nodes[i].ID], s.across[g.Nodes[i].ID]
	}
	g.Segments = s.blocks(q.back)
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

// layout places the stops of one graph: one to a column in the order of the road, which is the order of the store
// wherever the waits allow it, the longest chain to the target straight on row 0, and every other stop and every
// line that crosses a column on the free row nearest to where its neighbours pull it.
type layout struct {
	target string
	ids    []string
	before map[string][]string
	col    map[string]int
	row    map[string]int
	taken  map[[2]int]bool
	// runs holds, for each wait by its two ends, the row of its line at each column it crosses.
	runs map[[2]string]map[int]int
	// chain is the length of the longest chain of waits that ends at each stop.
	chain map[string]int
}

// newLayout lays out the stops, which come in the order of the road, one to a column, with the waits it draws.
func newLayout(target string, ids []string, before map[string][]string) *layout {
	l := &layout{
		target: target, ids: ids, before: before, col: map[string]int{}, row: map[string]int{}, taken: map[[2]int]bool{},
		runs: map[[2]string]map[int]int{}, chain: map[string]int{},
	}
	for c, n := range ids {
		l.col[n] = c
	}
	for _, n := range ids {
		l.chainTo(n)
	}
	return l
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

func (l *layout) chainTo(n string) int {
	if c, ok := l.chain[n]; ok {
		return c
	}
	c := 0
	for _, p := range l.before[n] {
		c = max(c, l.chainTo(p)+1)
	}
	l.chain[n] = c
	return c
}

// place gives the nodes and the edges of the graph, laid out. The spine and its lines take row 0 first; then, column
// by column, the lines that ran through the column before keep their rows, the stops take theirs, and the lines that
// just left a stop take what is left.
func (l *layout) place() ([]PrereqNode, []PrereqEdge) {
	spine := l.spine()
	for i, n := range spine {
		l.put(n, 0)
		if i > 0 {
			l.reserve(n, spine[i-1])
		}
	}
	for c := 0; c <= l.col[l.target]; c++ {
		l.placeRuns(c, func(p string) bool { return l.col[p] < c-1 })
		for _, n := range l.ids {
			if _, done := l.row[n]; !done && l.col[n] == c {
				l.put(n, l.rowFor(n))
			}
		}
		l.placeRuns(c, func(p string) bool { return l.col[p] == c-1 })
	}
	return l.result()
}

// reserve keeps row 0 for the line of the spine from p to n at each column it crosses.
func (l *layout) reserve(p, n string) {
	key := [2]string{p, n}
	l.runs[key] = map[int]int{}
	for c := l.col[p] + 1; c < l.col[n]; c++ {
		l.runs[key][c] = 0
		l.taken[[2]int{c, 0}] = true
	}
}

// spine is the longest chain of waits that ends at the target, each link the first in the order of the store among
// the longest.
func (l *layout) spine() []string {
	chain := []string{l.target}
	for n := l.target; len(l.before[n]) > 0; {
		i := slices.IndexFunc(l.ids, func(p string) bool { return slices.Contains(l.before[n], p) && l.chain[p] == l.chain[n]-1 })
		n = l.ids[i]
		chain = append(chain, n)
	}
	return chain
}

// rowFor is the row of a stop: the free row nearest to where its neighbours pull it from which a straight line
// reaches each placed stop that waits for it, or the free row nearest to that pull when none does.
func (l *layout) rowFor(n string) int {
	c, want := l.col[n], l.pull(n)
	for d := 0; d <= len(l.ids)*2+2; d++ {
		for _, r := range []int{int(math.Floor(want)) - d, int(math.Ceil(want)) + d} {
			if !l.taken[[2]int{c, r}] && l.clear(n, r) {
				return r
			}
		}
	}
	return l.nearestFree(c, want)
}

// clear reports whether a line from n on row r runs free to every placed stop that waits for it.
func (l *layout) clear(n string, r int) bool {
	for _, m := range l.ids {
		if _, placed := l.row[m]; !placed || !slices.Contains(l.before[m], n) {
			continue
		}
		for c := l.col[n] + 1; c < l.col[m]; c++ {
			if l.taken[[2]int{c, r}] {
				return false
			}
		}
	}
	return true
}

func (l *layout) put(n string, r int) {
	l.row[n] = r
	l.taken[[2]int{l.col[n], r}] = true
}

// placeRuns gives each line that crosses column c from a stop that from picks a row there: the row it ran on in the
// column before, or the free row nearest to it.
func (l *layout) placeRuns(c int, from func(p string) bool) {
	for _, n := range l.ids {
		for _, p := range l.before[n] {
			if l.col[p] < c && c < l.col[n] && from(p) {
				l.placeRun(p, n, c)
			}
		}
	}
}

// placeRun gives the line of the wait of n for p its row in column c, unless the spine keeps it.
func (l *layout) placeRun(p, n string, c int) {
	key := [2]string{p, n}
	if l.runs[key] == nil {
		l.runs[key] = map[int]int{}
	}
	if _, kept := l.runs[key][c]; kept {
		return
	}
	from := l.row[p]
	if c-1 > l.col[p] {
		from = l.runs[key][c-1]
	}
	r := l.nearestFree(c, float64(from))
	l.runs[key][c] = r
	l.taken[[2]int{c, r}] = true
}

// pull is where the lines into n pull it: the mean of their rows in the column before. A stop that waits for none of
// the others goes where it is led: to the placed stops that wait for it, and to the other lines into those, or to 0.
func (l *layout) pull(n string) float64 {
	c := l.col[n]
	var rows []int
	for _, p := range l.before[n] {
		rows = append(rows, l.lineRow(p, n, c-1))
	}
	if len(rows) == 0 {
		rows = l.led(n)
	}
	if len(rows) == 0 {
		return 0
	}
	sum := 0
	for _, r := range rows {
		sum += r
	}
	return float64(sum) / float64(len(rows))
}

// lineRow is the row of the line of the wait of n for p at column c.
func (l *layout) lineRow(p, n string, c int) int {
	if l.col[p] == c {
		return l.row[p]
	}
	return l.runs[[2]string{p, n}][c]
}

// led lists the rows that lead a stop that waits for nothing: of the placed stops that wait for it, and of the lines
// into those that already cross its column.
func (l *layout) led(n string) []int {
	var rows []int
	for _, m := range l.ids {
		if !slices.Contains(l.before[m], n) {
			continue
		}
		if r, ok := l.row[m]; ok {
			rows = append(rows, r)
		}
		for _, o := range l.before[m] {
			if r, ok := l.runs[[2]string{o, m}][l.col[n]]; ok {
				rows = append(rows, r)
			}
		}
	}
	return rows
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
