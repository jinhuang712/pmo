package merge

import (
	"strings"
	"testing"
)

// file2 builds a store file of version 2 from settings and item texts.
func file2(settings []string, items ...string) string {
	s := "pmo 2\n"
	for _, line := range settings {
		s += "\n" + line + "\n"
	}
	return s + strings.Join(items, "")
}

func road(links ...string) string {
	fields := []string{"kind: checkpoint", "title: Road", "rank: a"}
	for _, l := range links {
		fields = append(fields, "link: "+l)
	}
	return item("road", fields, "")
}

func TestAValueChangedOnOneSideIsTaken(t *testing.T) {
	b := file2(nil, base("ant"), road("delivers ant step=a"))
	o := file2(nil, base("ant"), road("delivers ant step=b"))
	got, cs := run(t, b, o, b)
	wantClean(t, got, cs, o)
	got, cs = run(t, b, b, o)
	wantClean(t, got, cs, o)
}

func TestValuesOfOneLinkMergeKeyByKey(t *testing.T) {
	b := file2(nil, base("ant"), road("delivers ant step=a"))
	o := file2(nil, base("ant"), road("delivers ant note=x step=a"))
	th := file2(nil, base("ant"), road("delivers ant step=b"))
	got, cs := run(t, b, o, th)
	wantClean(t, got, cs, file2(nil, base("ant"), road("delivers ant note=x step=b")))
}

func TestTwoValuesForOneKeyAreAConflict(t *testing.T) {
	b := file2(nil, base("ant"), road("delivers ant step=a"))
	o := file2(nil, base("ant"), road("delivers ant step=b"))
	th := file2(nil, base("ant"), road("delivers ant step=c"))
	got, cs := run(t, b, o, th)
	if len(cs) != 1 || cs[0].String() != `conflict road link delivers ant step: ours "b", theirs "c"` {
		t.Fatalf("conflicts: %v", cs)
	}
	if cs[0].Base != "a" {
		t.Fatalf("the conflict starts from %q, want the value both sides came from", cs[0].Base)
	}
	if got != o {
		t.Fatalf("ours is kept:\n%s", got)
	}
	// a link added on both sides with different values is a conflict too
	b = file2(nil, base("ant"), road())
	if _, cs := run(t, b, o, th); len(cs) != 1 || cs[0].Field != "link delivers ant step" {
		t.Fatalf("conflicts: %v", cs)
	}
}

func TestARemovedLinkTakesItsValuesAlong(t *testing.T) {
	b := file2(nil, base("ant"), road("delivers ant step=a"))
	o := file2(nil, base("ant"), road())
	got, cs := run(t, b, o, b)
	wantClean(t, got, cs, o)
}

func TestItemsThatDifferOnlyInValuesAreNotTheSame(t *testing.T) {
	o := file2(nil, road("delivers ant step=a"))
	th := file2(nil, road("delivers ant step=b"))
	if _, cs := run(t, file2(nil), o, th); len(cs) != 1 || cs[0].Field != "item" {
		t.Fatalf("an item added on both sides with other values: %v", cs)
	}
}

func TestWriteSettingsMergeAsASet(t *testing.T) {
	b := file2([]string{"write: FEATURES.md"}, base("ant"))
	o := file2([]string{"write: FEATURES.md", "write: ROADMAP.md"}, base("ant"))
	th := file2([]string{"write: GOALS.md"}, base("ant"))
	got, cs := run(t, b, o, th)
	wantClean(t, got, cs, file2([]string{"write: GOALS.md", "write: ROADMAP.md"}, base("ant")))
}

func TestAnUnknownSettingMergesAsAField(t *testing.T) {
	b := file2([]string{"colour: blue"}, base("ant"))
	o := file2([]string{"colour: red"}, base("ant"))
	got, cs := run(t, b, o, b)
	wantClean(t, got, cs, o)
	th := file2([]string{"colour: green"}, base("ant"))
	got, cs = run(t, b, o, th)
	if len(cs) != 1 || cs[0].String() != `conflict settings setting colour: ours "red", theirs "green"` {
		t.Fatalf("conflicts: %v", cs)
	}
	if got != o {
		t.Fatalf("ours is kept:\n%s", got)
	}
}

// An upgrade on one side and a change of version 1 on the other merge cleanly, and the result is of version 2.
func TestAnUpgradeAndAChangeOfVersion1Merge(t *testing.T) {
	feature := func(step string) string { return base("ant", "step: "+step) }
	b := file(feature("a"), road("delivers ant"))
	upgraded := file2(nil, base("ant"), road("delivers ant step=a"))
	changed := file(feature("c"), road("delivers ant"), base("bee"))
	want := file2(nil, base("ant"), base("bee"), road("delivers ant step=c"))
	got, cs := run(t, b, upgraded, changed)
	wantClean(t, got, cs, want)
	got, cs = run(t, b, changed, upgraded)
	wantClean(t, got, cs, want)
	// an empty base counts as no item
	got, cs = run(t, "", file2([]string{"write: ROADMAP.md"}), file(base("bee")))
	wantClean(t, got, cs, file2([]string{"write: ROADMAP.md"}, base("bee")))
}

func TestVersion1StaysVersion1(t *testing.T) {
	b := file(base("ant", "step: a"), road("delivers ant"))
	o := file(base("ant", "step: b"), road("delivers ant"))
	got, cs := run(t, b, o, b)
	wantClean(t, got, cs, o)
}

func TestFileRolesMergeOnRetainedAttachments(t *testing.T) {
	screen := func(files ...string) string { return file2(nil, base("home", files...)) }
	b := screen("file: shots/a b.png role=prototype", "file: gone.png role=prototype")
	o := screen("file: shots/a b.png role=built")
	th := screen("file: shots/a b.png role=exploration", "file: gone.png role=built", "file: new.png role=built")
	got, cs := run(t, b, o, th)
	if len(cs) != 1 || cs[0].Field != "file shots/a b.png role" ||
		cs[0].Base != "prototype" || cs[0].Ours != "built" || cs[0].Theirs != "exploration" {
		t.Fatalf("file role conflict: %+v", cs)
	}
	if want := screen("file: new.png role=built", "file: shots/a b.png role=built"); got != want {
		t.Errorf("merged attachments:\n%s\nwant:\n%s", got, want)
	}
}

func TestFileRoleOnlyEditsCountAsChangedItems(t *testing.T) {
	b := file2(nil, base("home", "file: home.html"))
	o := file2(nil, base("home", "file: home.html role=built"))
	for _, ancestor := range []string{file2(nil), b} {
		theirs := b
		if ancestor == b {
			theirs = file2(nil)
		}
		got, cs := run(t, ancestor, o, theirs)
		if got != o || len(cs) != 1 || cs[0].Field != "item" || !strings.Contains(cs[0].Ours, "file: home.html role=built") {
			t.Errorf("merged file:\n%s\nconflicts: %+v", got, cs)
		}
	}
}

func TestUIUXSettingsMergeByCardinality(t *testing.T) {
	b := file2([]string{"design-base: old.md", "prototype-dir: old"})
	o := file2([]string{"design-base: added.md", "design-base: old.md", "prototype-dir: ours"})
	th := file2([]string{"design-base: second.md", "prototype-dir: theirs"})
	got, cs := run(t, b, o, th)
	want := file2([]string{"design-base: added.md", "design-base: second.md", "prototype-dir: ours"})
	if got != want || len(cs) != 1 || cs[0].Field != "setting prototype-dir" {
		t.Errorf("merged settings:\n%s\nconflicts: %+v", got, cs)
	}
}

// Each pattern of leave that a side adds or removes is applied, as a link is.
func TestLeavePatternsMergeAsASet(t *testing.T) {
	b := file2([]string{"leave: CLAUDE.md", "leave: old/**"})
	o := file2([]string{"leave: CLAUDE.md", "leave: ours.md", "leave: old/**"})
	th := file2([]string{"leave: CLAUDE.md", "leave: skills/*/SKILL.md"})
	got, cs := run(t, b, o, th)
	want := file2([]string{"leave: CLAUDE.md", "leave: ours.md", "leave: skills/*/SKILL.md"})
	if got != want || len(cs) != 0 {
		t.Errorf("merged settings:\n%s\nconflicts: %+v", got, cs)
	}
}
