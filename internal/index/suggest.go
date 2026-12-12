package index

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// slipShare is the share of an ID, one in so many characters, that a slip may change.
const slipShare = 3

// closest picks up to 3 items whose IDs are close to ref, first by the length of the part they share at the start,
// then by edit distance. An ID is close when it is a slip away from ref: at most a third of the characters of the
// longer of the two, and at least one, is changed, added, dropped or swapped with its neighbour. An ID further away is
// no help to a reader, who would take it for a guess at what was meant.
func closest(ref string, all []Row) []Row {
	type scored struct {
		row    Row
		prefix int
		dist   int
	}
	var list []scored
	for _, r := range all {
		dist := slipDistance(ref, r.ID)
		if dist <= max(1, max(utf8.RuneCountInString(ref), utf8.RuneCountInString(r.ID))/slipShare) {
			list = append(list, scored{r, commonPrefix(ref, r.ID), dist})
		}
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

// slipDistance counts the slips that turn a into b: a character changed, added or dropped, or two neighbours swapped.
func slipDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	rows := make([][]int, len(ra)+1)
	for i := range rows {
		rows[i] = make([]int, len(rb)+1)
		rows[i][0] = i
	}
	for j := range rows[0] {
		rows[0][j] = j
	}
	for i := 1; i <= len(ra); i++ {
		for j := 1; j <= len(rb); j++ {
			rows[i][j] = slipStep(rows, ra, rb, i, j)
		}
	}
	return rows[len(ra)][len(rb)]
}

// slipStep is the fewest slips that turn the first i runes of a into the first j of b, from the counts before it.
func slipStep(rows [][]int, a, b []rune, i, j int) int {
	cost := 1
	if a[i-1] == b[j-1] {
		cost = 0
	}
	d := min(rows[i-1][j]+1, rows[i][j-1]+1, rows[i-1][j-1]+cost)
	if swapped(a, b, i, j) {
		d = min(d, rows[i-2][j-2]+1)
	}
	return d
}

// swapped reports whether the last two of the first i runes of a are the last two of the first j of b, swapped.
func swapped(a, b []rune, i, j int) bool {
	return i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1]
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

// The shortest tags that may differ by 1 and by 2 characters and still be called close.
const (
	minTagLenForOne = 3
	minTagLenForTwo = 5
)

// IsCloseTag reports whether two distinct tags are close enough to likely be drift or a typo.
// Numbered sibling tags differing only in trailing digits (e.g. cp1 and cp2) are not treated as close.
func IsCloseTag(a, b string) bool {
	if a == b {
		return false
	}
	if ba, okA := numberedBase(a); okA {
		if bb, okB := numberedBase(b); okB && ba == bb {
			return false
		}
	}
	if strings.HasPrefix(a, b) || strings.HasPrefix(b, a) {
		return true
	}
	short := min(utf8.RuneCountInString(a), utf8.RuneCountInString(b))
	d := EditDistance(a, b)
	return (short >= minTagLenForOne && d <= 1) || (short >= minTagLenForTwo && d <= 2)
}

func numberedBase(s string) (string, bool) {
	i := len(s)
	for i > 0 && s[i-1] >= '0' && s[i-1] <= '9' {
		i--
	}
	if i == 0 || i == len(s) {
		return "", false
	}
	return s[:i], true
}
