package e2e

import (
	"fmt"
	"strings"
	"testing"
)

// A small store of version 1: a checkpoint that delivers two items, one of them by a former ID, an item with a step
// that nothing delivers, and an unknown field and a body that must come through as they are.
const upgradeBefore = `pmo 1

== ant
kind: feature

title: Ant

status: idea

rank: a0

step: a1

was: old-ant

== bee
kind: feature

title: Bee

status: idea

rank: a1

step: a0

colour: blue

---
Bee's body, with a link: delivers line in it.

== cat
kind: feature

title: Cat

status: idea

rank: a2

step: a5

== near
kind: checkpoint

title: Near

status: idea

rank: a0

link: blocks cat

link: delivers bee

link: delivers old-ant
`

const upgradeAfter = `pmo 2

== ant
kind: feature

title: Ant

status: idea

rank: a0

was: old-ant

== bee
kind: feature

title: Bee

status: idea

rank: a1

colour: blue

---
Bee's body, with a link: delivers line in it.

== cat
kind: feature

title: Cat

status: idea

rank: a2

== near
kind: checkpoint

title: Near

status: idea

rank: a0

link: blocks cat

link: delivers bee step=a0

link: delivers old-ant step=a1
`

func TestUpgradeMovesTheStepsToTheLinksAndChangesNothingElse(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.write("project.pmo", upgradeBefore)
	before := p.pmoOK("list", "--checkpoint", "near")
	r := p.pmo("upgrade")
	if r.code != 0 {
		t.Fatalf("upgrade: %+v", r)
	}
	if !p.isPacked() {
		t.Fatal("the upgrade did not pack the store")
	}
	if got := p.storeText(); got != upgradeAfter {
		t.Fatalf("after the upgrade:\n%s\nwant:\n%s", got, upgradeAfter)
	}
	for _, want := range []string{
		"upgraded project.pmo from format 1, text, to format 2, packed\n", "moved the step of 2 items to the 2 links that deliver them\n",
		"dropped the step of 1 item that nothing delivers\n", "414 bytes before, ",
	} {
		if !strings.Contains(r.out, want) {
			t.Errorf("upgrade did not say %q:\n%s", want, r.out)
		}
	}
	if !strings.Contains(r.err, "every clone of this project needs a pmo that reads format 2") {
		t.Errorf("upgrade did not remind of the clones: %q", r.err)
	}
	if after := p.pmoOK("list", "--checkpoint", "near"); after != before {
		t.Errorf("the work of the checkpoint changed:\n%s\nwant:\n%s", after, before)
	}
	packed := p.read("project.pmo")
	again := p.pmo("upgrade")
	if again.code != 0 || again.out != "project.pmo is already format 2, packed; nothing changed\n" || again.err != "" {
		t.Errorf("a second upgrade: %+v", again)
	}
	if p.read("project.pmo") != packed {
		t.Errorf("a second upgrade changed the store")
	}
}

func TestUpgradeSaysWhatItDidAsJSON(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.write("project.pmo", upgradeBefore)
	got := p.pmoOK("upgrade", "--json")
	after := len(p.read("project.pmo"))
	git := "\"git\":[\"changed `*.pmo merge=pmo` to `*.pmo binary merge=pmo diff=pmo` in .gitattributes\"]}"
	if packedRun() {
		git = `"git":[]}` // the store was packed once already, and git set up for it
	}
	want := fmt.Sprintf(`{"from":1,"to":2,"from_form":"text","to_form":"packed","steps":2,"links":2,"dropped":1,"before":414,"after":%d,`+
		git+"\n", after)
	if got != want {
		t.Errorf("upgrade --json: %s", got)
	}
	want = fmt.Sprintf(`{"from":2,"to":2,"from_form":"packed","to_form":"packed","steps":0,"links":0,"dropped":0,"before":%d,"after":%d,"git":[]}`+"\n", after, after)
	if got := p.pmoOK("upgrade", "--json"); got != want {
		t.Errorf("a second upgrade --json: %s", got)
	}
}

func TestUpgradeRefusesAnUnmergedStore(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoOK("add", "feature", "Base", "--id", "base")
	p.git("add", "-A")
	p.git("commit", "-qm", "base")
	p.git("checkout", "-qb", "other")
	p.pmoOK("set", "base", "title=Theirs")
	p.git("commit", "-qam", "theirs")
	p.git("checkout", "-q", "-")
	p.pmoOK("set", "base", "title=Ours")
	p.git("commit", "-qam", "ours")
	if r := run(p.dir, "", "git", "merge", "-q", "other"); r.code == 0 {
		t.Fatal("the merge was meant to conflict")
	}
	before := p.storeText()
	r := p.pmo("upgrade")
	if r.code != 1 || !strings.Contains(r.err, "unmerged; finish the merge") {
		t.Errorf("upgrade of an unmerged store: %+v", r)
	}
	if p.storeText() != before {
		t.Error("a refused upgrade changed the store")
	}
}

func TestUpgradeRefusesAStoreThatDoesNotRead(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.write("project.pmo", "pmo 1\n\nhello\n")
	if r := p.pmo("upgrade"); r.code != 1 || !strings.Contains(r.err, "text before the first item") {
		t.Errorf("upgrade of a broken store: %+v", r)
	}
	if p.storeText() != "pmo 1\n\nhello\n" {
		t.Error("a refused upgrade changed the store")
	}
}

// A store of version 1 keeps its version and keeps the place of an item on the item.
func TestAStoreOfVersion1StaysVersion1(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.textOnly("it is about a store of version 1, and a packed store is of version 2")
	p.pmoOK("add", "checkpoint", "Near", "--id", "near")
	p.pmoOK("add", "feature", "Ant", "--id", "ant")
	p.pmoOK("add", "feature", "Bee", "--id", "bee")
	p.pmoOK("plan", "ant", "bee", "--in", "near", "--first")
	got := p.storeText()
	if !strings.HasPrefix(got, "pmo 1\n") || !strings.Contains(got, "\nstep: ") || strings.Contains(got, "step=") {
		t.Errorf("a store of version 1 changed its form:\n%s", got)
	}
	if out := p.pmoOK("list", "--checkpoint", "near"); !strings.Contains(out, "ant") || strings.Index(out, "ant") > strings.Index(out, "bee") {
		t.Errorf("the work of near:\n%s", out)
	}
}

// TestUpgradeSaysOneItemAndOneLink covers the wording for a single step: "1 item", "1 link" and "delivers it".
func TestUpgradeSaysOneItemAndOneLink(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.write("project.pmo", "pmo 1\n\n== bee\nkind: feature\n\ntitle: Bee\n\nstatus: idea\n\nrank: a0\n\nstep: a0\n\n== near\nkind: checkpoint\n\ntitle: Near\n\nstatus: idea\n\nrank: a0\n\nlink: delivers bee\n")
	out := p.pmoOK("upgrade")
	if want := "moved the step of 1 item to the 1 link that delivers it\n"; !strings.Contains(out, want) {
		t.Errorf("upgrade did not say %q:\n%s", want, out)
	}
}
