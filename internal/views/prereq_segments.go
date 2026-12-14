package views

// The road cut into segments, each tied off by the milestone that ends it: what the graph of open prerequisites draws
// as a line and what as a mark, and the block of the list below for each segment.

// cut is a graph cut into segments: the stops in the order of the road, the segment of each, the waits drawn as
// lines, and those said by a mark.
type cut struct {
	order  []string
	seg    map[string]int
	lines  map[string][]string
	across map[string][]string
	within map[string][]string
	ends   []string
}

// segments cuts the stops, in the order of the road, after each milestone, and the last segment at the target. A wait
// within a segment, or from a milestone into the segment after it, is drawn as a line; any other is said by a mark.
func (q *prereqs) segments(target string, order []string, reduced map[string][]string) cut {
	c := cut{order: order, seg: map[string]int{}, lines: map[string][]string{}, across: map[string][]string{}, within: map[string][]string{}}
	k := 0
	for _, n := range order {
		c.seg[n] = k
		if q.gate[n] || n == target {
			c.ends = append(c.ends, n)
			k++
		}
	}
	for _, n := range order {
		for _, p := range reduced[n] {
			switch {
			case c.seg[p] == c.seg[n]:
				c.lines[n] = append(c.lines[n], p)
				c.within[n] = append(c.within[n], p)
			case q.gate[p] && c.seg[n] == c.seg[p]+1:
				c.lines[n] = append(c.lines[n], p)
			default:
				c.across[n] = append(c.across[n], p)
			}
		}
	}
	return c
}

// blocks gives each segment its tree: the stops before its end, each under the stop of the segment it waits for.
func (c cut) blocks(back string) []PrereqSegment {
	out := make([]PrereqSegment, len(c.ends))
	for i, end := range c.ends {
		out[i] = PrereqSegment{Tree: c.tree(i, end, back), End: end}
	}
	return out
}

// tree is the tree of one segment, its end left out: from the stops that wait for nothing in it, under each stop the
// stops of the segment that wait for it.
func (c cut) tree(k int, end, back string) []*Branch {
	rs := Relations{next: map[string]map[string][]string{}, why: map[[3]string]string{}}
	var kept, starts []string
	for _, n := range c.order {
		if c.seg[n] != k || n == end {
			continue
		}
		kept = append(kept, n)
		if len(c.within[n]) == 0 {
			starts = append(starts, n)
		}
		for _, p := range c.within[n] {
			rs.add(back, p, n)
		}
	}
	return rs.Forest(kept, starts, []string{back}, 0)
}
