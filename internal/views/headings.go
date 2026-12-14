package views

import (
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/store"
)

// headingIndex is the place of a fragment among the anchors of the headings of an item, or -1.
func headingIndex(headings []store.Heading, frag string) int {
	for i, h := range headings {
		if strings.EqualFold(h.Anchor, frag) {
			return i
		}
	}
	return -1
}

// headingMatches are the ways two headings of an item, one before a write and one after it, are taken to be the same,
// from the surest: the same text and the same text under it; then the same text.
var headingMatches = []func(a, b store.Heading) bool{
	func(a, b store.Heading) bool { return a.Text == b.Text && a.Under == b.Under },
	func(a, b store.Heading) bool { return a.Text == b.Text },
}

// alignHeadings pairs the headings of an item before a write with those after it, as a diff pairs lines, so that two
// equal headings are told apart by their order and an edit of one changes none of the others. It pairs, in order,
// those with the same text and the same text under it; between two such pairs, those with the same text; and between
// those, when as many are left on each side, the ones left by place, as headings an edit changed. Last it pairs those
// still left with the same text and the same text under it wherever they stand, as headings an edit moved past others.
// It gives for each heading before the place of its heading after, or -1 for one that is gone.
func alignHeadings(was, now []store.Heading) []int {
	out := make([]int, len(was))
	for i := range out {
		out[i] = -1
	}
	alignment{was: was, now: now, out: out}.pair(stretch{0, len(was), 0, len(now)}, 0)
	pairMoved(was, now, out)
	return out
}

// pairMoved pairs, in order, each heading before a write that is not paired yet with the first heading after it that
// is not paired either and has the same text and the same text under it.
func pairMoved(was, now []store.Heading, out []int) {
	taken := make([]bool, len(now))
	for _, j := range out {
		if j >= 0 {
			taken[j] = true
		}
	}
	for i, j := range out {
		if j < 0 {
			out[i] = firstFree(now, taken, was[i])
		}
	}
}

// firstFree is the place of the first heading in now that is not taken and has the same text and the same text under
// it as h, which it takes, or -1.
func firstFree(now []store.Heading, taken []bool, h store.Heading) int {
	for k, g := range now {
		if !taken[k] && headingMatches[0](h, g) {
			taken[k] = true
			return k
		}
	}
	return -1
}

// headingPairs keeps the alignment of the headings of an item before a write with those of the item that holds them
// after it, by the IDs of the two, so that the many links to one item align its headings once.
type headingPairs map[[2]string][]int

// of is the alignment of the headings of the item before in bf with those of the item after in af.
func (p headingPairs) of(bf, af files, before, after string) []int {
	key := [2]string{before, after}
	if got, ok := p[key]; ok {
		return got
	}
	got := alignHeadings(bf.headings[before], af.headings[after])
	p[key] = got
	return got
}

// alignment is what pair works on: the headings on each side, and the pairs found so far.
type alignment struct {
	was, now []store.Heading
	out      []int
}

// stretch is a run of headings on each side: was[w0:w1] and now[n0:n1].
type stretch struct{ w0, w1, n0, n1 int }

// pair pairs the headings of a stretch by the match of the given level, and the stretches between its pairs by the
// next one; past the last, by place when the counts agree.
func (s alignment) pair(r stretch, level int) {
	if r.w0 == r.w1 || r.n0 == r.n1 {
		return
	}
	if level == len(headingMatches) {
		if r.w1-r.w0 == r.n1-r.n0 {
			for k := range r.w1 - r.w0 {
				s.out[r.w0+k] = r.n0 + k
			}
		}
		return
	}
	rest := r // what is left after the last pair so far
	for _, p := range commonOrder(s.was[r.w0:r.w1], s.now[r.n0:r.n1], headingMatches[level]) {
		w, n := r.w0+p[0], r.n0+p[1]
		s.pair(stretch{rest.w0, w, rest.n0, n}, level+1)
		s.out[w] = n
		rest.w0, rest.n0 = w+1, n+1
	}
	s.pair(rest, level+1)
}

// commonOrder is a longest list of pairs of places in a and b whose headings match, in the same order on both sides.
func commonOrder(a, b []store.Heading, match func(a, b store.Heading) bool) [][2]int {
	best := commonLengths(a, b, match)
	var out [][2]int
	for i, j := 0, 0; i < len(a) && j < len(b); {
		switch {
		case match(a[i], b[j]) && best[i][j] == best[i+1][j+1]+1:
			out = append(out, [2]int{i, j})
			i, j = i+1, j+1
		case best[i+1][j] >= best[i][j+1]:
			i++
		default:
			j++
		}
	}
	return out
}

// commonLengths gives, for each i and j, the length of a longest common order of a[i:] and b[j:].
func commonLengths(a, b []store.Heading, match func(a, b store.Heading) bool) [][]int {
	best := make([][]int, len(a)+1)
	for i := range best {
		best[i] = make([]int, len(b)+1)
	}
	for i := range slices.Backward(a) {
		for j := range slices.Backward(b) {
			best[i][j] = max(best[i+1][j], best[i][j+1])
			if match(a[i], b[j]) {
				best[i][j] = max(best[i][j], best[i+1][j+1]+1)
			}
		}
	}
	return best
}
