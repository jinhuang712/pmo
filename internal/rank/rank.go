// Package rank makes the rank strings that order siblings.
//
// A rank is a string of digits and lowercase letters. Siblings are ordered by
// rank in byte order, so a new rank can be chosen between its two neighbours
// and no other item changes.
package rank

import (
	"errors"
	"strings"
)

const (
	alphabet = "0123456789abcdefghijklmnopqrstuvwxyz"
	base     = len(alphabet)
	// below is the value of "no character here" in a lower bound: a shorter string sorts first.
	below = -1
	// above is the value of "no limit" in an upper bound.
	above = base
	// firstMid is the first character chosen in an open gap; it keeps room at both ends.
	firstMid = base / 2
	// spreadDigits is the longest rank Spread builds.
	spreadDigits = 8
)

// ErrNoRoom is returned when no string lies between the two bounds.
var ErrNoRoom = errors.New("no rank lies between the two bounds")

// Between returns a rank strictly between a and b in byte order. An empty a
// means no lower bound and an empty b means no upper bound. A rank it returns
// never ends in "0", so there is always room below it.
func Between(a, b string) (string, error) {
	if a != "" && b != "" && a >= b {
		return "", ErrNoRoom
	}
	w := walk{a: a, b: b, tightA: a != "", tightB: b != ""}
	var r []byte
	for i := 0; ; i++ {
		lo, hi, err := w.bounds(i)
		if err != nil {
			return "", err
		}
		c, done := w.step(lo, hi)
		r = append(r, alphabet[c])
		if done {
			return string(r), nil
		}
	}
}

// walk tracks whether the string being built still equals a or b so far.
type walk struct {
	a, b           string
	tightA, tightB bool
}

// bounds gives the lowest and highest value the character at position i may take.
func (w *walk) bounds(i int) (lo, hi int, err error) {
	lo, hi = below, above
	if w.tightA && i < len(w.a) {
		lo = digit(w.a[i])
	}
	if w.tightB {
		if i >= len(w.b) {
			return 0, 0, ErrNoRoom // the string equals b so far
		}
		hi = digit(w.b[i])
	}
	return lo, hi, nil
}

// step chooses the next character and says whether the string is complete.
func (w *walk) step(lo, hi int) (c int, done bool) {
	switch {
	case hi-lo > 1:
		c = pick(lo, hi)
		if c == 0 {
			// never stop on "0": keep going, free of both bounds
			w.tightA, w.tightB = false, false
			return c, false
		}
		return c, true
	case lo == hi:
		return lo, false // a common prefix: both bounds still bind
	case lo >= 0:
		w.tightB = false // no character fits between: keep a's, and b no longer binds
		return lo, false
	default:
		w.tightA = false // lo is "nothing" and hi is 0: the only way on is b's own "0"
		return hi, false
	}
}

func digit(c byte) int { return strings.IndexByte(alphabet, c) }

// pick chooses a character with lo < c < hi. In a gap with no upper limit it
// steps up by one, so a run of appends grows slowly; elsewhere it halves the gap.
func pick(lo, hi int) int {
	if hi == above {
		return max(lo+1, firstMid)
	}
	return lo + (hi-lo)/2
}

// Spread returns n ranks in increasing order, evenly spaced.
func Spread(n int) []string {
	out := make([]string, n)
	if n == 0 {
		return out
	}
	digits, span := 1, base
	for span/(n+1) < 2 && digits < spreadDigits {
		digits++
		span *= base
	}
	step := span / (n + 1)
	for k := range n {
		out[k] = strings.TrimRight(encode((k+1)*step, digits), "0")
	}
	return out
}

func encode(v, digits int) string {
	b := make([]byte, digits)
	for i := digits - 1; i >= 0; i-- {
		b[i] = alphabet[v%base]
		v /= base
	}
	return string(b)
}
