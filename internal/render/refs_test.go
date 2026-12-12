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

title: Runs, Sessions and Extensions

path: runs

rank: b

== d1
kind: decision

title: An Agent is a definition, and a Session is the live unit

rank: c

== d2
kind: decision

title: ` + "`x.Session`" + ` is the live unit, and *y* is kept

rank: d

== k1
kind: feature

title: Plain, with a comma

rank: e
`
	got := renderAll(t, store)["DESIGNS.md"]
	want := "See *Runs, Sessions and Extensions*, *An Agent is a definition, and a Session is the live unit*, " +
		"*`x.Session` is the live unit, and \\*y\\* is kept* and *Plain, with a comma*."
	if !strings.Contains(got, want) {
		t.Errorf("the list runs on; want %q in:\n%s", want, got)
	}
}
