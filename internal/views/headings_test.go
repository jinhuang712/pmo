package views

import (
	"slices"
	"testing"

	"github.com/jinhuang712/pmo/internal/store"
)

// The headings of an item are paired as a diff pairs lines: an equal heading put before two with the same text under
// them leaves each on its own, one that changes its text and its place is gone, one changed in place is followed, and
// the title is paired to the title.
func TestAlignHeadingsPairsAsADiff(t *testing.T) {
	h := func(text, under string) store.Heading { return store.Heading{Text: text, Under: under} }
	title, same, zero := h("", ""), h("Added", "SAME"), h("Added", "ZERO")
	one, two, uno := h("Added", "ONE"), h("Added", "TWO"), h("Added", "UNO")
	cases := []struct {
		name     string
		was, now []store.Heading
		want     []int
	}{
		{"an equal heading put first", []store.Heading{title, same, same}, []store.Heading{title, zero, same, same}, []int{0, 2, 3}},
		{"an equal heading put between", []store.Heading{title, same, same}, []store.Heading{title, same, zero, same}, []int{0, 1, 3}},
		{"two swapped", []store.Heading{title, one, two}, []store.Heading{title, two, one}, []int{0, 2, 1}},
		{"one of three equal removed", []store.Heading{title, same, same, same}, []store.Heading{title, same, same}, []int{0, 1, 2, -1}},
		{"one moved and changed", []store.Heading{title, one, two}, []store.Heading{title, two, uno}, []int{0, -1, 1}},
		{"one changed in place", []store.Heading{title, one, two}, []store.Heading{title, uno, two}, []int{0, 1, 2}},
		{"one removed", []store.Heading{title, one, two}, []store.Heading{title, two}, []int{0, -1, 1}},
		{"a heading renamed", []store.Heading{title, one}, []store.Heading{title, h("Fixed", "ONE")}, []int{0, 1}},
		{"one put first, another changed", []store.Heading{title, one}, []store.Heading{title, h("New", ""), uno}, []int{0, 2}},
		{"the title and its lead changed", []store.Heading{h("", "lead"), one}, []store.Heading{h("", "other"), one}, []int{0, 1}},
	}
	for _, c := range cases {
		if got := alignHeadings(c.was, c.now); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
