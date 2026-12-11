package merge

import (
	"bytes"
	"strings"
	"testing"

	"github.com/jinhuang712/pmo/internal/store"
)

// file builds a store file from item texts.
func file(items ...string) string {
	return "pmo 1\n" + strings.Join(items, "")
}

// item builds the text of one item from "key: value" lines and an optional body.
func item(id string, fields []string, body string) string {
	s := "\n== " + id + "\n" + strings.Join(fields, "\n\n") + "\n"
	if body != "" {
		s += "\n---\n" + body + "\n"
	}
	return s
}

func base(id string, extra ...string) string {
	return item(id, append([]string{"kind: feature", "title: T " + id, "status: idea", "rank: a"}, extra...), "")
}

func run(t *testing.T, b, o, th string) (string, []Conflict) {
	t.Helper()
	out, cs, err := Merge([]byte(b), []byte(o), []byte(th))
	if err != nil {
		t.Fatal(err)
	}
	// every result is canonical
	m, err := store.Parse(out)
	if err != nil {
		t.Fatalf("result does not parse: %v\n%s", err, out)
	}
	if !bytes.Equal(m.Bytes(), out) {
		t.Fatalf("result is not canonical:\n%s", out)
	}
	return string(out), cs
}

func wantClean(t *testing.T, got string, cs []Conflict, want string) {
	t.Helper()
	if len(cs) != 0 {
		t.Fatalf("unexpected conflicts: %v", cs)
	}
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestNewOnOneSideIsKept(t *testing.T) {
	b := file(base("a0000"))
	added := file(base("a0000"), base("b0000"))
	got, cs := run(t, b, added, b)
	wantClean(t, got, cs, added)
	got, cs = run(t, b, b, added)
	wantClean(t, got, cs, added)
}

func TestNewOnBothSidesSameContent(t *testing.T) {
	b := file()
	s := file(base("a0000"))
	got, cs := run(t, b, s, s)
	wantClean(t, got, cs, s)
}

func TestNewOnBothSidesDifferentContentConflicts(t *testing.T) {
	b := file()
	o := file(item("a0000", []string{"kind: feature", "title: ours", "status: idea", "rank: a"}, ""))
	th := file(item("a0000", []string{"kind: feature", "title: theirs", "status: idea", "rank: a"}, ""))
	got, cs := run(t, b, o, th)
	if len(cs) != 1 || cs[0].ID != "a0000" || cs[0].Field != "item" {
		t.Fatalf("conflicts: %v", cs)
	}
	if got != o {
		t.Fatalf("ours should be kept:\n%s", got)
	}
}

func TestRemovedOnOneSideUnchangedOnOther(t *testing.T) {
	b := file(base("a0000"), base("b0000"))
	removed := file(base("a0000"))
	got, cs := run(t, b, removed, b)
	wantClean(t, got, cs, removed)
	got, cs = run(t, b, b, removed)
	wantClean(t, got, cs, removed)
}

func TestRemovedOnOneSideChangedOnOther(t *testing.T) {
	b := file(base("a0000"), base("b0000"))
	removed := file(base("a0000"))
	changed := file(base("a0000"), item("b0000", []string{"kind: feature", "title: T b0000", "status: building", "rank: a"}, ""))
	for _, c := range []struct{ o, th string }{{removed, changed}, {changed, removed}} {
		got, cs := run(t, b, c.o, c.th)
		if len(cs) != 1 || cs[0].ID != "b0000" || cs[0].Field != "item" {
			t.Fatalf("conflicts: %v", cs)
		}
		if got != changed {
			t.Fatalf("the changed item should be kept:\n%s", got)
		}
	}
}

func TestFieldChangedOnOneSide(t *testing.T) {
	b := file(base("a0000"))
	changed := file(item("a0000", []string{"kind: feature", "title: T a0000", "status: building", "rank: a"}, ""))
	got, cs := run(t, b, changed, b)
	wantClean(t, got, cs, changed)
	got, cs = run(t, b, b, changed)
	wantClean(t, got, cs, changed)
}

func TestFieldChangedToSameValueOnBothSides(t *testing.T) {
	b := file(base("a0000"))
	changed := file(item("a0000", []string{"kind: feature", "title: Same", "status: idea", "rank: a"}, ""))
	got, cs := run(t, b, changed, changed)
	wantClean(t, got, cs, changed)
}

func TestFieldChangedToDifferentValuesKeepsOursAndReports(t *testing.T) {
	b := file(base("a0000"))
	o := file(item("a0000", []string{"kind: feature", "title: Ours", "status: idea", "rank: a"}, ""))
	th := file(item("a0000", []string{"kind: feature", "title: Theirs", "status: idea", "rank: a"}, ""))
	got, cs := run(t, b, o, th)
	if got != o {
		t.Fatalf("ours should win:\n%s", got)
	}
	if len(cs) != 1 {
		t.Fatalf("conflicts: %v", cs)
	}
	line := cs[0].String()
	for _, want := range []string{"a0000", "title", `"Ours"`, `"Theirs"`} {
		if !strings.Contains(line, want) {
			t.Errorf("conflict line %q lacks %q", line, want)
		}
	}
}

func TestFieldRemovedOnOneSideAndChangedOnOtherConflicts(t *testing.T) {
	b := file(base("a0000", "summary: old"))
	o := file(base("a0000")) // summary removed
	th := file(base("a0000", "summary: new"))
	got, cs := run(t, b, o, th)
	if len(cs) != 1 || cs[0].Field != "summary" || got != o {
		t.Fatalf("got %v\n%s", cs, got)
	}
}

func TestLinksAddedAndRemovedOnEitherSide(t *testing.T) {
	b := file(base("a0000", "link: blocks b0000", "link: relates c0000"))
	o := file(base("a0000", "link: blocks b0000", "link: delivers d0000"))  // removed relates, added delivers
	th := file(base("a0000", "link: relates c0000", "link: relates e0000")) // removed blocks, added relates e0000
	got, cs := run(t, b, o, th)
	want := file(base("a0000", "link: delivers d0000", "link: relates e0000"))
	wantClean(t, got, cs, want)
}

func TestBodyChangedOnBothSidesCleanly(t *testing.T) {
	text := "one\n\ntwo\n\nthree\n\nfour\n\nfive\n\nsix\n\nseven\n\neight"
	b := file(item("a0000", []string{"kind: feature", "title: T", "status: idea", "rank: a"}, text))
	o := file(item("a0000", []string{"kind: feature", "title: T", "status: idea", "rank: a"}, strings.Replace(text, "one", "ONE", 1)))
	th := file(item("a0000", []string{"kind: feature", "title: T", "status: idea", "rank: a"}, strings.Replace(text, "eight", "EIGHT", 1)))
	got, cs := run(t, b, o, th)
	want := file(item("a0000", []string{"kind: feature", "title: T", "status: idea", "rank: a"}, strings.Replace(strings.Replace(text, "one", "ONE", 1), "eight", "EIGHT", 1)))
	wantClean(t, got, cs, want)
}

func TestBodyChangedOnTheSameLinesLeavesMarkers(t *testing.T) {
	fields := []string{"kind: feature", "title: T", "status: idea", "rank: a"}
	b := file(item("a0000", fields, "line one\nline two"))
	o := file(item("a0000", fields, "line one\nours two"))
	th := file(item("a0000", fields, "line one\ntheirs two"))
	got, cs := run(t, b, o, th)
	if len(cs) != 1 || cs[0].Field != "body" || cs[0].ID != "a0000" {
		t.Fatalf("conflicts: %v", cs)
	}
	for _, want := range []string{"<<<<<<< ours", "ours two", "=======", "theirs two", ">>>>>>> theirs"} {
		if !strings.Contains(got, want) {
			t.Errorf("result lacks %q:\n%s", want, got)
		}
	}
}

func TestBothSidesChangeDifferentFieldsOfTheSameItem(t *testing.T) {
	b := file(base("a0000"))
	o := file(item("a0000", []string{"kind: feature", "title: T a0000", "status: building", "rank: a"}, ""))
	th := file(item("a0000", []string{"kind: feature", "title: T a0000", "summary: added", "status: idea", "priority: P1", "rank: a"}, ""))
	got, cs := run(t, b, o, th)
	want := file(item("a0000", []string{"kind: feature", "title: T a0000", "summary: added", "status: building", "priority: P1", "rank: a"}, ""))
	wantClean(t, got, cs, want)
}

func TestBothSidesAddDifferentItems(t *testing.T) {
	b := file(base("a0000"))
	o := file(base("a0000"), base("c0000"))
	th := file(base("a0000"), base("b0000"))
	got, cs := run(t, b, o, th)
	wantClean(t, got, cs, file(base("a0000"), base("b0000"), base("c0000")))
}

func TestUnknownKeysMerge(t *testing.T) {
	b := file(base("a0000", "zz: 1"))
	o := file(base("a0000", "zz: 2"))
	th := file(base("a0000", "zz: 1", "yy: new"))
	got, cs := run(t, b, o, th)
	wantClean(t, got, cs, file(base("a0000", "yy: new", "zz: 2")))
}

func TestEmptyBase(t *testing.T) {
	o := file(base("a0000"))
	th := file(base("b0000"))
	for _, b := range []string{"", "\n", "pmo 1\n"} {
		got, cs := run(t, b, o, th)
		wantClean(t, got, cs, file(base("a0000"), base("b0000")))
	}
}

func TestBrokenInputIsAnError(t *testing.T) {
	ok := file(base("a0000"))
	if _, _, err := Merge([]byte(ok), []byte("nonsense"), []byte(ok)); err == nil {
		t.Error("ours is broken: want an error")
	}
	if _, _, err := Merge([]byte(ok), []byte(ok), []byte("pmo 3\n")); err == nil {
		t.Error("theirs has a newer version: want an error")
	}
}

func TestTextMerge(t *testing.T) {
	base := "a\nb\nc\nd\ne\n"
	out, conflict, err := Text([]byte(base), []byte("A\nb\nc\nd\ne\n"), []byte("a\nb\nc\nd\nE\n"))
	if err != nil || conflict || string(out) != "A\nb\nc\nd\nE\n" {
		t.Fatalf("clean: %q %v %v", out, conflict, err)
	}
	out, conflict, err = Text([]byte(base), []byte("A\nb\nc\nd\ne\n"), []byte("X\nb\nc\nd\ne\n"))
	if err != nil || !conflict || !strings.Contains(string(out), "<<<<<<< ours") {
		t.Fatalf("conflict: %q %v %v", out, conflict, err)
	}
	out, conflict, err = Text(nil, []byte("one\n"), []byte("one\n"))
	if err != nil || conflict || string(out) != "one\n" {
		t.Fatalf("empty base, same content: %q %v %v", out, conflict, err)
	}
}

// renamedItem is the item of base("a0000") under a new ID, with a0000 as a former ID.
func renamedItem(newID string, extra ...string) string {
	fields := append([]string{"kind: feature", "title: T a0000", "status: idea", "rank: a", "was: a0000"}, extra...)
	return item(newID, fields, "")
}

func TestRenameOnOneSideAndEditOnTheOther(t *testing.T) {
	b := file(base("a0000"))
	renamed := file(renamedItem("push-back"))
	edited := file(item("a0000", []string{"kind: feature", "title: Edited", "status: building", "rank: a"}, ""))
	want := file(item("push-back", []string{"kind: feature", "title: Edited", "status: building", "rank: a", "was: a0000"}, ""))
	for _, c := range []struct{ o, th string }{{renamed, edited}, {edited, renamed}} {
		got, cs := run(t, b, c.o, c.th)
		wantClean(t, got, cs, want)
	}
}

func TestRenameOnOneSideAndNewPointersToTheOldIDOnTheOther(t *testing.T) {
	b := file(base("a0000"), base("b0000"))
	renamed := file(renamedItem("push-back"), base("b0000"))
	theirs := file(
		item("a0000", []string{"kind: feature", "title: T a0000", "status: idea", "rank: a"}, ""),
		item("b0000", []string{"kind: feature", "title: T b0000", "status: idea", "rank: a", "link: blocks a0000"}, "see [[a0000]] and `[[a0000]]`"),
		item("c0000", []string{"kind: feature", "title: Child", "status: idea", "parent: a0000", "rank: a"}, ""),
	)
	want := file(
		item("b0000", []string{"kind: feature", "title: T b0000", "status: idea", "rank: a", "link: blocks push-back"}, "see [[push-back]] and `[[a0000]]`"),
		item("c0000", []string{"kind: feature", "title: Child", "status: idea", "parent: push-back", "rank: a"}, ""),
		renamedItem("push-back"),
	)
	// items are sorted by ID: b0000, c0000, push-back
	for _, c := range []struct{ o, th string }{{renamed, theirs}, {theirs, renamed}} {
		got, cs := run(t, b, c.o, c.th)
		wantClean(t, got, cs, want)
	}
}

func TestRenamedToTwoDifferentIDsConflictsOnID(t *testing.T) {
	b := file(base("a0000"))
	o := file(renamedItem("ours-name"))
	th := file(renamedItem("their-name"))
	got, cs := run(t, b, o, th)
	if len(cs) != 1 || cs[0].Field != "id" || cs[0].Ours != "ours-name" || cs[0].Theirs != "their-name" {
		t.Fatalf("conflicts: %v", cs)
	}
	if got != o {
		t.Fatalf("ours should be kept, as one item:\n%s", got)
	}
	if line := cs[0].String(); !strings.Contains(line, `id: ours "ours-name", theirs "their-name"`) {
		t.Errorf("line %q", line)
	}
}

func TestRenamedToTheSameIDOnBothSidesIsClean(t *testing.T) {
	b := file(base("a0000"))
	o := file(renamedItem("same-name"))
	got, cs := run(t, b, o, o)
	wantClean(t, got, cs, o)
}

func TestAddedOnBothSidesNamesBothTitles(t *testing.T) {
	o := file(item("same-id", []string{"kind: feature", "title: Ours title", "status: idea", "rank: a"}, ""))
	th := file(item("same-id", []string{"kind: feature", "title: Their title", "status: idea", "rank: a"}, ""))
	_, cs := run(t, file(), o, th)
	if len(cs) != 1 || !strings.Contains(cs[0].String(), `"Ours title"`) || !strings.Contains(cs[0].String(), `"Their title"`) {
		t.Fatalf("conflicts: %v", cs)
	}
}

func TestWasIsASet(t *testing.T) {
	b := file(renamedItem("new-name", "was: older"))
	o := file(renamedItem("new-name", "was: older", "was: ours-extra"))
	th := file(item("new-name", []string{"kind: feature", "title: T a0000", "status: idea", "rank: a", "was: a0000"}, ""))
	got, cs := run(t, b, o, th)
	if len(cs) != 0 || !strings.Contains(got, "was: a0000\n\nwas: ours-extra\n") || strings.Contains(got, "was: older") {
		t.Fatalf("conflicts %v\n%s", cs, got)
	}
}

func TestPathIsAFieldOfTheMerge(t *testing.T) {
	doc := func(path string, extra ...string) string {
		return file(item("guide", append([]string{"kind: doc", "title: Guide", "rank: a", "path: " + path}, extra...), ""))
	}
	b := doc("docs/a.md")
	got, cs := run(t, b, doc("docs/b.md"), b)
	wantClean(t, got, cs, doc("docs/b.md"))
	got, cs = run(t, b, doc("docs/a.md", "summary: s"), doc("docs/c.md"))
	wantClean(t, got, cs, file(item("guide", []string{"kind: doc", "title: Guide", "summary: s", "rank: a", "path: docs/c.md"}, "")))
	_, cs = run(t, b, doc("docs/b.md"), doc("docs/c.md"))
	if len(cs) != 1 || cs[0].Field != "path" {
		t.Errorf("conflicts: %v", cs)
	}
}

func TestTagsMergeLikeLinksAndClassIsAScalar(t *testing.T) {
	tagged := func(extra ...string) string {
		return file(item("a0000", append([]string{"kind: feature", "title: T", "status: idea", "rank: a"}, extra...), ""))
	}
	b := tagged("tag: one", "tag: two")
	o := tagged("tag: one", "tag: ours")                // removed two, added ours
	th := tagged("tag: one", "tag: two", "tag: theirs") // added theirs
	got, cs := run(t, b, o, th)
	wantClean(t, got, cs, tagged("tag: one", "tag: ours", "tag: theirs"))
	// class and effort are scalars
	withClass := func(c string) string {
		return file(item("a0000", []string{"kind: feature", "title: T", "status: idea", "class: " + c, "effort: M", "rank: a"}, ""))
	}
	got, cs = run(t, withClass("magical"), withClass("must-have"), withClass("magical"))
	wantClean(t, got, cs, withClass("must-have"))
	_, cs = run(t, withClass("magical"), withClass("must-have"), withClass("normal"))
	if len(cs) != 1 || cs[0].Field != "class" {
		t.Errorf("conflicts: %v", cs)
	}
}

func TestScopesMergeAsASet(t *testing.T) {
	scoped := func(extra ...string) string {
		return file(item("rule-a", append([]string{"kind: design", "title: R", "rank: a"}, extra...), ""))
	}
	b := scoped("scope: cmd/pmo", "scope: internal/cli")
	o := scoped("scope: cmd/pmo", "scope: internal/views")
	th := scoped("scope: cmd/pmo", "scope: internal/cli", "scope: internal/engine")
	got, cs := run(t, b, o, th)
	wantClean(t, got, cs, scoped("scope: cmd/pmo", "scope: internal/engine", "scope: internal/views"))
}

func TestNoteIsMergedAsAScalar(t *testing.T) {
	noted := func(note string) string {
		if note == "" {
			return file(base("a0000"))
		}
		return file(item("a0000", []string{"kind: feature", "title: T a0000", "status: idea", "note: " + note, "rank: a"}, ""))
	}
	got, cs := run(t, noted(""), noted("check bounds"), noted(""))
	wantClean(t, got, cs, noted("check bounds"))
	_, cs = run(t, noted("old"), noted("ours"), noted("theirs"))
	if len(cs) != 1 || cs[0].Field != "note" {
		t.Fatalf("expected note conflict, got %v", cs)
	}
}

func TestOnSetMergeAndMustPassResultMerge(t *testing.T) {
	file2 := func(items ...string) string {
		return "pmo 2\n" + strings.Join(items, "")
	}
	ts := func(ons ...string) string {
		return item("ts-readme", append([]string{"kind: taskset", "title: README check", "rank: a"}, ons...), "")
	}
	cp := func(id, rank string, links ...string) string {
		return item(id, append([]string{"kind: checkpoint", "title: " + id, "status: agreed", "rank: " + rank}, links...), "")
	}
	b := file2(cp("cp-1", "a", "link: must-pass ts-readme"), cp("cp-2", "b", "link: must-pass ts-readme"), ts("on: checkpoint"))
	o := file2(cp("cp-1", "a", "link: must-pass ts-readme result=met"), cp("cp-2", "b", "link: must-pass ts-readme"), ts("on: checkpoint", "on: release"))
	th := file2(cp("cp-1", "a", "link: must-pass ts-readme"), cp("cp-2", "b", "link: must-pass ts-readme result=missed"), ts("on: checkpoint", "on: feature"))
	want := file2(cp("cp-1", "a", "link: must-pass ts-readme result=met"), cp("cp-2", "b", "link: must-pass ts-readme result=missed"), ts("on: checkpoint", "on: feature", "on: release"))
	got, cs := run(t, b, o, th)
	wantClean(t, got, cs, want)

	// Conflicting results on the same checkpoint/taskset pair report a link conflict.
	oConf := file2(cp("cp-1", "a", "link: must-pass ts-readme result=met"), ts())
	tConf := file2(cp("cp-1", "a", "link: must-pass ts-readme result=missed"), ts())
	bConf := file2(cp("cp-1", "a", "link: must-pass ts-readme"), ts())
	_, cs = run(t, bConf, oConf, tConf)
	if len(cs) != 1 || cs[0].ID != "cp-1" || cs[0].Field != "link must-pass ts-readme result" {
		t.Fatalf("expected must-pass result conflict, got %v", cs)
	}
}
