package index

import (
	"errors"
	"strings"
	"testing"

	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
)

func build(t *testing.T, text string) *Index {
	t.Helper()
	m, err := store.Parse([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	x, err := Build(m, preset.V1)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(x.Close)
	return x
}

const sample = `pmo 1

== a0000
kind: feature

title: Alpha

status: verified

rank: a

link: blocks c0000

== b0000
kind: feature

title: Beta

status: idea

parent: a0000

rank: b

== c0000
kind: feature

title: Gamma

status: idea

rank: c

== d0000
kind: feature

title: Delta

status: idea

parent: a0000

rank: a

== e0000
kind: checkpoint

title: First checkpoint

status: building

rank: a

link: delivers a0000

link: delivers d0000

---
Delivers [[a0000]] and [[zzzzz]].

== f0000
kind: task

title: Do it

status: idea

parent: d0000

rank: a
`

func TestListIsInTreeOrderWithNumbers(t *testing.T) {
	x := build(t, sample)
	rows, err := x.List(Filter{})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range rows {
		got = append(got, r.ID+" "+r.Number)
	}
	want := "a0000 1,d0000 1.1,f0000 1.1.1,b0000 1.2,e0000 1,c0000 2"
	if strings.Join(got, ",") != want {
		t.Fatalf("got %v want %s", got, want)
	}
	rows, _ = x.List(Filter{Kinds: []string{"feature"}, Statuses: []string{"idea"}})
	if len(rows) != 3 {
		t.Fatalf("filter gave %d rows", len(rows))
	}
	rows, _ = x.List(Filter{In: "a0000"})
	if len(rows) != 3 || rows[0].ID != "d0000" {
		t.Fatalf("descendants: %+v", rows)
	}
}

func TestResolve(t *testing.T) {
	x := build(t, sample)
	if id, err := x.Resolve("e"); err != nil || id != "e0000" {
		t.Fatalf("%v %v", id, err)
	}
	if id, err := x.Resolve("A0000"); err != nil || id != "a0000" {
		t.Fatalf("%v %v", id, err)
	}
	_, err := x.Resolve("")
	var re *ResolveError
	if !errors.As(err, &re) || len(re.Close) != 3 {
		t.Fatalf("empty ref: %v", err)
	}
	_, err = x.Resolve("zz")
	if !errors.As(err, &re) || re.Ambiguous || len(re.Close) == 0 || len(re.Close) > 3 {
		t.Fatalf("unknown: %v", err)
	}
	// ambiguity: add a second item that starts alike
	x2 := build(t, sample+"\n== a1111\nkind: task\n\ntitle: Twin\n\nstatus: idea\n\nrank: z\n")
	_, err = x2.Resolve("a")
	if !errors.As(err, &re) || !re.Ambiguous || len(re.Close) != 2 {
		t.Fatalf("ambiguous: %v", err)
	}
	if !strings.Contains(err.Error(), "a1111") {
		t.Fatalf("message should list the matches: %v", err)
	}
}

func TestEdgesAndRefs(t *testing.T) {
	x := build(t, sample)
	out, _ := x.LinksOut("e0000")
	if len(out) != 2 || out[0].Type != "delivers" || out[0].Other.ID != "a0000" || out[1].Other.ID != "d0000" {
		t.Fatalf("out: %+v", out)
	}
	in, _ := x.LinksIn("a0000")
	if len(in) != 1 || in[0].Other.ID != "e0000" {
		t.Fatalf("in: %+v", in)
	}
	refs, _ := x.ReferredBy("a0000")
	if len(refs) != 1 || refs[0].ID != "e0000" {
		t.Fatalf("refs: %+v", refs)
	}
	b, _ := x.RemovalBlockers("a0000")
	if len(b.Children) != 2 || len(b.LinkedBy) != 1 || len(b.ReferBy) != 1 || !b.Any() {
		t.Fatalf("blockers: %+v", b)
	}
	b, _ = x.RemovalBlockers("f0000")
	if b.Any() {
		t.Fatalf("a leaf with nothing pointing at it: %+v", b)
	}
}

func TestProblemsOfTheFile(t *testing.T) {
	x := build(t, sample)
	ps, err := x.Problems()
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) != 1 || ps[0].Code != CodeMissingRef || ps[0].ID != "e0000" {
		t.Fatalf("%+v", ps)
	}
	x = build(t, sample+badTail)
	ps, err = x.Problems()
	if err != nil {
		t.Fatal(err)
	}
	checkBadProblems(t, x, ps)
}

const badTail = `
== g0000
kind: bug

title: Lost

status: bogus

priority: P9

parent: nope0

rank: a

link: delivers a0000

link: blocks nowhere

---
<<<<<<< ours
x
=======
y
>>>>>>> theirs

== h0000
kind: feature

title: Loop one

status: idea

parent: j0000

rank: a

== j0000
kind: feature

title: Loop two

status: idea

parent: h0000

rank: a

== k0000
kind: feature

title: Deep

status: idea

parent: b0000

rank: a

== m0000
kind: feature

title: Deeper

status: idea

parent: k0000

rank: a

== n0000
kind: feature

title: Too deep

status: idea

parent: m0000

rank: a
`

func checkBadProblems(t *testing.T, x *Index, ps []Problem) {
	t.Helper()
	have := map[string]bool{}
	for _, p := range ps {
		have[p.ID+" "+p.Code] = true
	}
	for _, want := range []string{
		"e0000 " + CodeMissingRef,
		"g0000 " + CodeMissingParent, "g0000 " + CodeMergeMarkers, "g0000 " + CodeStatus, "g0000 " + CodePriority,
		"g0000 " + CodeMissingLink, "g0000 " + CodeLink,
		"h0000 " + CodeParentLoop, "j0000 " + CodeParentLoop,
		"n0000 " + CodeSit,
	} {
		if !have[want] {
			t.Errorf("missing problem %q in %v", want, ps)
		}
	}
	if have["k0000 "+CodeParentLoop] || have["a0000 "+CodeParentLoop] {
		t.Error("items off the loop are not on it")
	}
	// the looped items still appear in a list, after the tree
	rows, _ := x.List(Filter{})
	last := rows[len(rows)-1]
	if last.Placed() || len(rows) != 12 {
		t.Fatalf("rows=%d last=%+v", len(rows), last)
	}
}
