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

func TestTreeOrderKeepsUnreachableItemsLast(t *testing.T) {
	m := store.New()
	for id, parent := range map[string]string{
		"z": "", "root": "missing", "child": "root",
		"a": "b", "b": "a", "under": "b",
	} {
		m.Put(&store.Item{ID: id, Kind: "task", Parent: parent, Rank: "same"})
	}
	rows := layOut(m, preset.V1)
	var got []string
	for _, r := range rows {
		got = append(got, r.ID+"="+r.Number)
	}
	if strings.Join(got, " ") != "root=1 child=1.1 z=2 a= b= under=" {
		t.Fatalf("tree order and numbering: %v", got)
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
	if !errors.As(err, &re) || len(re.Close) != 0 {
		t.Fatalf("empty ref: %v", err)
	}
	// only an ID a slip away is close: a third of the longer ID, and a swap of two neighbours is one slip
	_, err = x.Resolve("zz")
	if !errors.As(err, &re) || re.Ambiguous || len(re.Close) != 0 {
		t.Fatalf("unknown: %v", err)
	}
	_, err = x.Resolve("0a000")
	if !errors.As(err, &re) || len(re.Close) != 1 || re.Close[0].ID != "a0000" || !strings.HasSuffix(err.Error(), `no item has the ID "0a000"`) {
		t.Fatalf("close: %v", err)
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

const renamedSample = `pmo 1

== new-name
kind: feature

title: New name

status: idea

rank: a

was: old-name

== other
kind: feature

title: Other

status: idea

parent: old-name

rank: a

link: blocks old-name

---
See [[old-name]].

== sync
kind: task

title: Sync

status: idea

rank: b

== sync-engine
kind: task

title: Sync engine

status: idea

rank: c

was: other-old
`

func TestFormerIDsResolveInTheIndex(t *testing.T) {
	x := build(t, renamedSample)
	for ref, want := range map[string]string{"new-name": "new-name", "old-name": "new-name", "OLD-NAME": "new-name", "new": "new-name", "sync": "sync", "other-old": "sync-engine"} {
		if id, err := x.Resolve(ref); err != nil || id != want {
			t.Errorf("Resolve(%q) = %q, %v; want %q", ref, id, err, want)
		}
	}
	var re *ResolveError
	if _, err := x.Resolve("sync-"); !errors.As(err, &re) && err != nil {
		// a start that fits one item only
		t.Errorf("sync-: %v", err)
	}
	other, _, _ := x.Get("other")
	if other.Parent != "new-name" {
		t.Errorf("a parent that uses a former ID is the current ID: %q", other.Parent)
	}
	out, _ := x.LinksOut("other")
	if len(out) != 1 || out[0].OtherID != "new-name" || out[0].Missing() {
		t.Errorf("links: %+v", out)
	}
	if refs, _ := x.ReferredBy("new-name"); len(refs) != 1 || refs[0].ID != "other" {
		t.Errorf("refs: %+v", refs)
	}
	if body, _ := x.Body("other"); body != "See [[new-name]]." {
		t.Errorf("body %q", body)
	}
	if ps, _ := x.Problems(); len(ps) != 0 {
		t.Errorf("problems: %+v", ps)
	}
	if was, _ := x.Was("new-name"); len(was) != 1 || was[0] != "old-name" {
		t.Errorf("was: %v", was)
	}
}

func TestProblemsOfFormerIDs(t *testing.T) {
	x := build(t, renamedSample+"\n== clash\nkind: task\n\ntitle: Clash\n\nstatus: idea\n\nrank: d\n\nwas: sync\n")
	ps, _ := x.Problems()
	found := false
	for _, p := range ps {
		found = found || (p.ID == "clash" && p.Code == CodeFormerTaken)
	}
	if !found {
		t.Fatalf("a former ID that is also an ID must be reported: %+v", ps)
	}
	// the ID wins: sync is still the item with that ID
	if id, err := x.Resolve("sync"); err != nil || id != "sync" {
		t.Errorf("%q %v", id, err)
	}
	// two items with one former ID: the pointer means neither
	y := build(t, renamedSample+"\n== twin\nkind: task\n\ntitle: Twin\n\nstatus: idea\n\nrank: d\n\nwas: old-name\n")
	if _, err := y.Resolve("old-name"); err == nil {
		t.Error("a former ID held by two items is ambiguous")
	}
}

const modulesSample = "pmo 1\n" +
	"\n== app\nkind: module\n\ntitle: App\n\nrank: a\n\npath: docs/app\n" +
	"\n== lib\nkind: module\n\ntitle: Lib\n\nrank: b\n\npath: docs/lib\n" +
	"\n== f-root\nkind: feature\n\ntitle: Root feature\n\nstatus: idea\n\nrank: c\n" +
	"\n== f-app\nkind: feature\n\ntitle: App feature\n\nstatus: idea\n\nparent: app\n\nrank: a\n" +
	"\n== f-app-2\nkind: feature\n\ntitle: App feature two\n\nstatus: idea\n\nparent: app\n\nrank: b\n" +
	"\n== f-app-child\nkind: feature\n\ntitle: Child\n\nstatus: idea\n\nparent: f-app\n\nrank: a\n" +
	"\n== f-lib\nkind: feature\n\ntitle: Lib feature\n\nstatus: idea\n\nparent: lib\n\nrank: a\n" +
	"\n== c-app\nkind: checkpoint\n\ntitle: App checkpoint\n\nstatus: idea\n\nparent: app\n\nrank: b\n" +
	"\n== notes\nkind: doc\n\ntitle: Notes\n\nrank: c\n\npath: docs/app/NOTES.md\n\nparent: app\n" +
	"\n== notes-intro\nkind: section\n\ntitle: Intro\n\nparent: notes\n\nrank: a\n"

func TestModulesRestartNumbersAndOwnTheirItems(t *testing.T) {
	x := build(t, modulesSample)
	rows, err := x.List(Filter{})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]Row{}
	for _, r := range rows {
		got[r.ID] = r
	}
	for id, want := range map[string][2]string{
		"f-root": {"1", ""}, "f-app": {"1", "app"}, "f-app-2": {"2", "app"}, "f-app-child": {"1.1", "app"},
		"f-lib": {"1", "lib"}, "c-app": {"1", "app"}, "notes": {"1", "app"}, "notes-intro": {"1.1", "app"}, "app": {"1", ""}, "lib": {"2", ""},
	} {
		if r := got[id]; r.Number != want[0] || r.Module != want[1] {
			t.Errorf("%s: number %q module %q, want %q %q", id, r.Number, r.Module, want[0], want[1])
		}
	}
	if got["f-app-child"].KDepth != 2 || got["f-app"].KDepth != 1 || got["notes-intro"].KDepth != 1 {
		t.Errorf("kdepth: %d %d %d", got["f-app-child"].KDepth, got["f-app"].KDepth, got["notes-intro"].KDepth)
	}
	if got["notes"].Path != "docs/app/NOTES.md" || got["app"].Status != "" {
		t.Errorf("notes %+v", got["notes"])
	}
	if ps, _ := x.Problems(); len(ps) != 0 {
		t.Errorf("problems: %+v", ps)
	}
}

func TestProblemsOfStatusAndPath(t *testing.T) {
	text := modulesSample +
		"\n== doc-status\nkind: doc\n\ntitle: D\n\nstatus: idea\n\nrank: d\n\npath: x.md\n" +
		"\n== no-path\nkind: doc\n\ntitle: D2\n\nrank: e\n" +
		"\n== no-status\nkind: feature\n\ntitle: F\n\nrank: f\n" +
		"\n== feat-path\nkind: feature\n\ntitle: F\n\nstatus: idea\n\nrank: g\n\npath: y.md\n" +
		"\n== twin\nkind: doc\n\ntitle: Twin\n\nrank: h\n\npath: docs/app/NOTES.md\n" +
		"\n== clash\nkind: doc\n\ntitle: Clash\n\nrank: i\n\npath: docs/lib/ROADMAP.md\n" +
		"\n== clash-root\nkind: doc\n\ntitle: Clash\n\nrank: j\n\npath: FEATURES.md\n" +
		"\n== bad-section\nkind: section\n\ntitle: S\n\nrank: k\n"
	ps, err := build(t, text).Problems()
	if err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	for _, p := range ps {
		have[p.ID+" "+p.Code] = true
		if !p.Preset {
			t.Errorf("%+v should be a rule of the preset", p)
		}
	}
	for _, want := range []string{
		"doc-status " + CodeBadField, "no-path " + CodeMissingField, "no-status " + CodeMissingField,
		"feat-path " + CodeBadField, "twin " + CodePathTaken, "notes " + CodePathTaken, "clash " + CodePathCollides,
		"clash-root " + CodePathCollides, "bad-section " + CodeSit,
	} {
		if !have[want] {
			t.Errorf("missing %q in %+v", want, ps)
		}
	}
}

// A path that lies under the file of another doc, of a doc of the preset or of a doc of its own folder needs that file
// to be a folder; a doc in the folder of a module does not.
func TestAPathUnderTheFileOfADocCollides(t *testing.T) {
	text := modulesSample +
		"\n== guides\nkind: doc\n\ntitle: Guides\n\nrank: d\n\npath: Guides.md\n" +
		"\n== guides-index\nkind: doc\n\ntitle: Index\n\nrank: e\n\npath: guides.MD/index.md\n" +
		"\n== under-preset\nkind: doc\n\ntitle: Under\n\nrank: f\n\npath: docs/lib/ROADMAP.md/x.md\n" +
		"\n== deep\nkind: module\n\ntitle: Deep\n\nrank: g\n\npath: Guides.md/deep/more\n"
	ps, err := build(t, text).Problems()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, p := range ps {
		if p.Code == CodePathCollides {
			got[p.ID] = p.Message
		}
	}
	want := map[string]string{
		"guides-index": "path guides.MD/index.md needs guides.MD to be a folder, where guides is written as a file",
		"under-preset": "path docs/lib/ROADMAP.md/x.md needs docs/lib/ROADMAP.md to be a folder, where a doc of the preset is written as a file",
		"deep":         "path Guides.md/deep/more needs Guides.md to be a folder, where guides is written as a file",
	}
	if len(got) != len(want) {
		t.Errorf("collisions: %v", got)
	}
	for id, msg := range want {
		if got[id] != msg {
			t.Errorf("%s: %q, want %q", id, got[id], msg)
		}
	}
}
