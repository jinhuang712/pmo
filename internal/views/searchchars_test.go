package views

import (
	"testing"
	"unicode/utf8"
)

// The tables of the tokenizer are in order: the runs of classes start at 0 and rise, and the runs of folds rise
// without overlapping, so that a binary search finds the one of a code point.
func TestCharTablesAreInOrder(t *testing.T) {
	if charRuns[0].start != 0 {
		t.Error("the runs of classes do not start at 0")
	}
	for i := 1; i < len(charRuns); i++ {
		if charRuns[i].start <= charRuns[i-1].start || charRuns[i].class == charRuns[i-1].class {
			t.Errorf("run %d at %X", i, charRuns[i].start)
		}
	}
	for i, f := range foldRuns {
		if f.hi < f.lo || f.stride < 1 || i > 0 && f.lo <= foldRuns[i-1].hi || f.hi > utf8.MaxRune {
			t.Errorf("fold run %d at %X", i, f.lo)
		}
	}
}
