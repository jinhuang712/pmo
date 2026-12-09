package views

import (
	"slices"
	"testing"
)

// A phrase is found where its tokens follow each other in one column, the last as a prefix and the ones before it
// whole, and each place it starts is an instance, overlapping ones too. The columns weigh 10, 5 and 1.
func TestMatcherCountsTheInstancesOfPhrases(t *testing.T) {
	ps := [][]string{{"a", "b"}, {"a", "a"}, {"mer"}}
	m := newMatcher(ps)
	freq := make([]float64, len(ps))
	size := m.item(searchItem{title: "a b a a a", summary: "A Bee merge; a", body: "b merged a\nb ab"}, freq)
	if size != 14 {
		t.Errorf("%d tokens, want 14", size)
	}
	// a b: once in the title, once in the summary, once in the body; a a: twice in the title; mer: summary and body
	if want := []float64{16, 20, 6}; !slices.Equal(freq, want) {
		t.Errorf("freq = %v, want %v", freq, want)
	}
	// a phrase does not run from one column into the next
	freq = make([]float64, len(ps))
	m.item(searchItem{title: "x a", summary: "b x"}, freq)
	if freq[0] != 0 {
		t.Errorf("a b across columns: %v", freq)
	}
}
