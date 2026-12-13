package render

import (
	"strings"
	"testing"
)

// A body lists items with commas and an "and", and titles that hold their own commas and "and"s must not run into
// one another: each stands apart, as a link or in italics.
func TestAListOfTitlesWithCommasKeepsEachTitleApart(t *testing.T) {
	const store = `pmo 1

== f1
kind: design

title: Lists

rank: a

---
See [[m1]], [[d1]], [[d2]] and [[k1]].

== m1
kind: module

title: Drafts, Notes and Exports

path: notes

rank: b

== d1
kind: decision

title: A Note is a page, and a Draft is the open copy

rank: c

== d2
kind: decision

title: ` + "`x.Draft`" + ` is the open copy, and *y* is kept

rank: d

== k1
kind: feature

title: Plain, with a comma

rank: e
`
	got := renderAll(t, store)["DESIGNS.md"]
	want := "See *Drafts, Notes and Exports*, *A Note is a page, and a Draft is the open copy*, " +
		"*`x.Draft` is the open copy, and \\*y\\* is kept* and *Plain, with a comma*."
	if !strings.Contains(got, want) {
		t.Errorf("the list runs on; want %q in:\n%s", want, got)
	}
}
