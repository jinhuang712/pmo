package cli

import (
	"strings"
	"testing"
)

// The text is cut after the last whole line that fits, and a first line longer than the budget is cut inside it.
func TestCutAtTheEndOfALine(t *testing.T) {
	t.Parallel()
	text := []byte("aaaa\nbbbb\ncccc\n")
	for _, tc := range []struct{ budget, want int }{{100, 15}, {12, 10}, {10, 10}, {9, 5}, {3, 3}} {
		if got := cutAt(text, tc.budget); got != tc.want {
			t.Errorf("cutAt(%d) = %d, want %d", tc.budget, got, tc.want)
		}
	}
}

// The note names the item that the cut fell in and the items after it, and counts those past the first few.
func TestLeftOutNamesTheItems(t *testing.T) {
	t.Parallel()
	marks := []cutMark{{0, "a"}, {10, "b"}, {20, "c"}, {30, "d"}}
	if got := leftOut(marks, 15); got != "the rest of b and 2 items: c, d" {
		t.Errorf("inside b: %q", got)
	}
	if got := leftOut(marks, 20); got != "2 items: c, d" {
		t.Errorf("at c: %q", got)
	}
	var many []cutMark
	for i := range 9 {
		many = append(many, cutMark{i * 10, string(rune('a' + i))})
	}
	if got := leftOut(many, 5); !strings.HasSuffix(got, "8 items: b, c, d, e, f and 3 others") {
		t.Errorf("many: %q", got)
	}
}

// The command that the note gives is the one that was run, quoted for a shell, without the flags of the cut.
func TestArgsWithoutTheFlagsOfTheCut(t *testing.T) {
	t.Parallel()
	c := &call{name: "tree", args: []string{"design", "--full", "--page", "2", "--whole", "--tag", "a b", "--page=3"}}
	if got := c.argsWithout("page", "whole"); got != "pmo tree design --full --tag 'a b'" {
		t.Errorf("got %q", got)
	}
}
