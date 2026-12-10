package index

import "slices"

// closest picks up to 3 items whose IDs are close to ref: first by the length
// of the part they share at the start, then by edit distance.
func closest(ref string, all []Row) []Row {
	type scored struct {
		row    Row
		prefix int
		dist   int
	}
	var list []scored
	for _, r := range all {
		list = append(list, scored{r, commonPrefix(ref, r.ID), EditDistance(ref, r.ID)})
	}
	slices.SortStableFunc(list, func(a, b scored) int {
		if a.prefix != b.prefix {
			return b.prefix - a.prefix
		}
		return a.dist - b.dist
	})
	var out []Row
	for _, s := range list[:min(len(list), maxClose)] {
		out = append(out, s.row)
	}
	return out
}

func commonPrefix(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	n := 0
	for n < len(ra) && n < len(rb) && ra[n] == rb[n] {
		n++
	}
	return n
}

// EditDistance counts the single-character changes that turn a into b.
func EditDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(rb)]
}
