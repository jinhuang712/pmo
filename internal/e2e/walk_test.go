package e2e

import (
	"strings"
	"testing"
)

// A list that follows relations keeps what they lead to, nearest first, as far as --depth says; along delivers it
// gives the work of a checkpoint in the order that the checkpoint's own list gives it, and other filters keep their
// part of what the walk reaches.
func TestListFollowsRelations(t *testing.T) {
	t.Parallel()
	p := waitsProject(t).inProcess()
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--from", "v1", "--follow", "waits-for"}, "review  Review\npublish  Publish\nprepare  Prepare\n"},
		{[]string{"--from", "v1", "--follow", "waits-for", "--depth", "1"}, "review  Review\npublish  Publish\n"},
		{[]string{"--from", "v1", "--follow", "waits-for", "--open-waits", "0"}, "review  Review\nprepare  Prepare\n"},
		{[]string{"--from", "prepare", "--follow", "delivers,children"}, "export  Export\nquote  Quote titles\n"},
		{[]string{"--from", "quote", "--follow", "parent,delivered-by"}, "export  Export\nprepare  Prepare\n"},
		{[]string{"--from", "export", "--follow", "blocked-by"}, "format  Which format?\n"},
	} {
		if got := p.pmoOK(append(append([]string{"list"}, c.args...), "--titles")...); got != c.want {
			t.Errorf("list %v:\n%s", c.args, got)
		}
	}
	// delivers walks in the order of the work of the checkpoint, as list --checkpoint gave it
	if walk := p.pmoOK("list", "--from", "prepare", "--follow", "delivers", "--titles"); walk != "export  Export\n" {
		t.Errorf("delivers walks in another order than the work of the checkpoint:\n%s", walk)
	}
}

// A tree that follows relations draws them instead of the parents: from each kept item that no kept item leads to,
// so the open road starts at what waits for nothing open. A shared item is drawn once in full, a loop is said where it
// closes, a cut depth says that more lies past it, and several relations name each step.
func TestTreeFollowsRelations(t *testing.T) {
	t.Parallel()
	p := waitsProject(t)
	road := []string{"--no-ids", "tree", "checkpoint", "release", "--open", "--follow", "awaited-by", "--titles"}
	if got := p.pmoOK(road...); got != "⬜ Prepare  0 of 1 verified\n  ⬜ Publish\n    💭 v1\n⬜ Review\n  💭 v1  (drawn above)\n" {
		t.Errorf("the open road:\n%s", got)
	}
	if got := p.pmoOK("--no-ids", "tree", "--from", "v1", "--follow", "waits-for", "--depth", "1", "--titles"); got != "💭 v1\n  ⬜ Review\n  ⬜ Publish  (more past --depth)\n" {
		t.Errorf("a cut depth:\n%s", got)
	}
	if got := p.pmoOK("--no-ids", "tree", "--from", "prepare", "--follow", "delivers,children", "--titles"); got != "⬜ Prepare  0 of 1 verified\n  delivers  ⬜ Export\n    children  ⬜ Quote titles\n" {
		t.Errorf("several relations:\n%s", got)
	}
	if got := p.pmoOK("tree", "--from", "v1", "--follow", "waits-for", "--json", "--select", "id,via,children"); !strings.Contains(got, `"id":"publish"`) || !strings.Contains(got, `"via":"waits-for"`) {
		t.Errorf("JSON: %s", got)
	}
	if got := p.pmoOK("--no-ids", "tree", "checkpoint", "--open", "--open-waits", "0", "--titles"); got != "⬜ Prepare  0 of 1 verified\n⬜ Review\n" {
		t.Errorf("a tree filtered by a derived fact:\n%s", got)
	}
	p.pmoOK("link", "prepare", "waits-for", "publish")
	if got := p.pmoOK(road...); got != "⬜ Review\n  💭 v1\n⬜ Prepare  0 of 1 verified\n  ⬜ Publish\n    ⬜ Prepare  0 of 1 verified  (loops back to an item above)\n    💭 v1  (drawn above)\n" {
		t.Errorf("a loop:\n%s", got)
	}
}

// A walk is refused when it cannot be followed: a start with no relation, a relation that the project lacks, a depth
// that is no count, and a list that follows relations from nowhere.
func TestWalkRefusals(t *testing.T) {
	t.Parallel()
	p := waitsProject(t).inProcess()
	for _, args := range [][]string{
		{"list", "--from", "prepare"},
		{"list", "--follow", "waits-for"},
		{"list", "--from", "prepare", "--follow", "wait"},
		{"list", "--from", "prepare", "--follow", "waits-for", "--depth", "0"},
		{"tree", "--depth", "2"},
		{"list", "--from", "nothing", "--follow", "waits-for"},
	} {
		if r := p.pmo(args...); r.code == 0 {
			t.Errorf("%v is not refused: %+v", args, r)
		}
	}
}

// Waits cross modules and reach root checkpoints as they do within one road, and the order of a road is no wait:
// moving a checkpoint to the front of its road leaves every fact of the waits as it was. A release whose checkpoints
// it only ships gives what can start for it through ships and waits-for together.
func TestWaitsAcrossModules(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	p.pmoInOK(`
add module Sync --id sync --path sync
add module Editor --id editor --path editor
add checkpoint Prepare --id prepare --in sync --status agreed
add checkpoint Review --id review --in sync --status agreed
add checkpoint Publish --id publish --in editor --status agreed
add checkpoint Launch --id launch --status agreed
link publish waits-for prepare
link launch waits-for publish
add release v1 --id v1
link v1 ships review
link v1 ships publish
`, "batch")
	facts := func() string {
		return p.pmoOK("list", "--kind", "checkpoint", "--open", "--select", "open_waits,road_depth", "--titles")
	}
	before := facts()
	if before != "prepare  Prepare  open_waits=0  road_depth=1\nreview  Review  open_waits=0  road_depth=1\npublish  Publish  open_waits=1  road_depth=2\nlaunch  Launch  open_waits=1  road_depth=3\n" {
		t.Errorf("across modules:\n%s", before)
	}
	p.pmoOK("move", "review", "--first")
	if after := facts(); after != "review  Review  open_waits=0  road_depth=1\nprepare  Prepare  open_waits=0  road_depth=1\npublish  Publish  open_waits=1  road_depth=2\nlaunch  Launch  open_waits=1  road_depth=3\n" {
		t.Errorf("reordering the road changed a wait:\n%s", after)
	}
	start := []string{"list", "--from", "v1", "--follow", "ships,waits-for", "--open", "--open-waits", "0", "--titles"}
	if got := p.pmoOK(start...); got != "review  Review\nprepare  Prepare\n" {
		t.Errorf("what can start for a release that only ships:\n%s", got)
	}
	p.pmoOK("set", "prepare", "status=verified", "proof=a run")
	if got := p.pmoOK(start...); got != "review  Review\npublish  Publish\n" {
		t.Errorf("after Prepare is done:\n%s", got)
	}
}

// A tree in JSON keeps the keys that --select names at every depth of its children, and a derived fact among them
// comes with each item, so a reader of a walk pays for the keys it named alone.
func TestATreeKeepsTheSelectedKeysAtEveryDepth(t *testing.T) {
	t.Parallel()
	p := waitsProject(t).inProcess()
	want := `[{"id":"prepare","children":[{"id":"export","via":"delivers","children":[{"id":"quote","via":"children","children":[]}]}]}]` + "\n"
	if got := p.pmoOK("tree", "--from", "prepare", "--follow", "delivers,children", "--json", "--select", "id,via,children"); got != want {
		t.Errorf("a walk:\n%s\nwant:\n%s", got, want)
	}
	want = `[{"id":"export","schedulable":true,"children":[{"id":"quote","schedulable":true,"children":[]}]}]` + "\n"
	if got := p.pmoOK("tree", "--in", "export", "--json", "--select", "id,schedulable,children"); got != want {
		t.Errorf("a tree of parents with a derived fact:\n%s\nwant:\n%s", got, want)
	}
	if got := p.pmoOK("tree", "--in", "export", "--json", "--select", "id,proof"); got != `[{"id":"export"}]`+"\n" {
		t.Errorf("without children the tree keeps the roots: %s", got)
	}
}
