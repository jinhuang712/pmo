package e2e

import (
	"strings"
	"testing"
)

// placeProject is a road in the module Red: Prepare and Review, the milestone Gate, Publish waiting for Prepare
// alone, and the milestone Later; the module Blue holds nothing yet, and a release ships Review and Publish.
func placeProject(t *testing.T) *project {
	t.Helper()
	p := newProject(t)
	p.pmoInOK(`
add module Red --id red --path red
add module Blue --id blue --path blue
add checkpoint Prepare --id prepare --in red --status agreed
add checkpoint Review --id review --in red --status agreed
add milestone Gate --id gate --in red
add checkpoint Publish --id publish --in red --status agreed
add milestone Later --id later --in red
link publish waits-for prepare
add release Rel --id rel
link rel ships review
link rel ships publish
`, "batch")
	return p
}

// A milestone is a gate: it waits for every stop before it on its road, back to the start, and every stop after it
// waits for it, while one of another road does not. A release waits for what it ships. Moving a checkpoint on the
// road, or into another module, moves the wait.
func TestAMilestoneWaitsByItsPlace(t *testing.T) {
	t.Parallel()
	p := placeProject(t)
	want := "Prepare  open_waits=0  road_depth=1\nReview  open_waits=0  road_depth=1\nGate  open_waits=2  road_depth=2\n" +
		"Publish  open_waits=3  road_depth=3\nLater  open_waits=4  road_depth=4\nRel  open_waits=2  road_depth=4\n"
	if got := roadFacts(t, p, "open_waits,road_depth"); got != want {
		t.Errorf("the waits by place:\n%swant\n%s", got, want)
	}
	tree := p.pmoOK("--no-ids", "tree", "--from", "later", "--follow", "waits-for", "--titles")
	if !strings.Contains(tree, "Review  (by place)") || !strings.Contains(tree, "Prepare  (by place)") {
		t.Errorf("a wait by place does not say so:\n%s", tree)
	}
	if tree := p.pmoOK("--no-ids", "tree", "--from", "rel", "--follow", "waits-for", "--titles"); !strings.Contains(tree, "Publish  (shipped)") {
		t.Errorf("a release does not wait for what it ships:\n%s", tree)
	}
	p.pmoOK("move", "review", "--after", "gate")
	if got := roadFacts(t, p, "open_waits"); !strings.Contains(got, "Gate  open_waits=1\nReview  open_waits=2\n") || !strings.Contains(got, "Later  open_waits=4\n") {
		t.Errorf("Review after Gate leaves Gate, waits for it and stays before Later:\n%s", got)
	}
	p.pmoOK("move", "review", "--in", "blue")
	if got := roadFacts(t, p, "open_waits"); !strings.Contains(got, "Later  open_waits=3\nReview  open_waits=0\n") || !strings.Contains(got, "Rel  open_waits=2\n") {
		t.Errorf("Review in another module leaves Later, waits for no milestone and stays in the release:\n%s", got)
	}
	p.pmoOK("link", "gate", "waits-for", "review")
	if got := roadFacts(t, p, "open_waits"); !strings.Contains(got, "Gate  open_waits=2\n") {
		t.Errorf("a recorded wait across modules:\n%s", got)
	}
	p.pmoOK("set", "review", "status=verified", "proof=a run")
	if got := p.pmoOK("list", "--kind", "checkpoint", "--open", "--open-waits", "0", "--titles"); got != "prepare  Prepare\n" {
		t.Errorf("Publish stands after a milestone that is not reached:\n%s", got)
	}
	p.pmoOK("set", "prepare", "status=verified", "proof=a run")
	if got := p.pmoOK("list", "--kind", "checkpoint", "--open", "--open-waits", "0", "--titles"); got != "" {
		t.Errorf("every checkpoint before the milestone is reached, and the milestone itself is not:\n%s", got)
	}
	p.pmoOK("set", "gate", "status=archived")
	if got := p.pmoOK("list", "--kind", "checkpoint", "--open", "--open-waits", "0", "--titles"); got != "publish  Publish\n" {
		t.Errorf("a milestone that was put away holds back nothing:\n%s", got)
	}
}

// pmo check reminds of a milestone called reached while a checkpoint before it on its road is not, and of a
// checkpoint that waits for a milestone after it, which waits for it by its place.
func TestCheckReadsTheWaitsByPlace(t *testing.T) {
	t.Parallel()
	p := placeProject(t)
	p.pmoOK("set", "gate", "status=verified", "proof=a demo")
	if got, want := p.reminders(), "verified while something it waits for is not (1): gate\n"; !strings.Contains(got, want) {
		t.Errorf("got %swant %s", got, want)
	}
	p.pmoOK("set", "gate", "status=agreed")
	p.pmoOK("link", "prepare", "waits-for", "gate")
	if got, want := p.reminders(), "waits-for forms a cycle (2): prepare, gate\n"; !strings.Contains(got, want) {
		t.Errorf("got %swant %s", got, want)
	}
	if got := p.pmoOK("list", "--open", "--wait-cycle", "true", "--titles"); got != "prepare  Prepare\ngate  Gate\n" {
		t.Errorf("the cycle through a wait by place:\n%s", got)
	}
}

// A tree that follows the waits with --reduce draws only the waits that no other path gives, as the page does: a
// milestone's wait by place for a checkpoint that another wait reaches already goes, and what the walk reaches stays.
func TestAReducedTreeDrawsOnlyTheWaitsNoOtherPathGives(t *testing.T) {
	t.Parallel()
	p := placeProject(t).inProcess()
	for _, c := range []struct {
		args       []string
		full, want string
	}{
		{
			[]string{"--from", "later", "--follow", "waits-for"},
			"💭 Later\n  ⬜ Prepare  (by place)\n  ⬜ Review  (by place)\n  💭 Gate  (by place)\n    ⬜ Prepare  (by place)  (drawn above)\n    ⬜ Review  (by place)  (drawn above)\n" +
				"  ⬜ Publish  (by place)\n    ⬜ Prepare  (drawn above)\n    💭 Gate  (by place)  (drawn above)\n",
			"💭 Later\n  ⬜ Publish  (by place)\n    💭 Gate  (by place)\n      ⬜ Prepare  (by place)\n      ⬜ Review  (by place)\n",
		},
		{
			[]string{"--from", "prepare", "--follow", "awaited-by"},
			"⬜ Prepare\n  ⬜ Publish\n    💭 Later  (by place)\n    💭 Rel  (shipped)\n  💭 Gate  (by place)\n    ⬜ Publish  (by place)  (drawn above)\n    💭 Later  (by place)  (drawn above)\n  💭 Later  (by place)  (drawn above)\n",
			"⬜ Prepare\n  💭 Gate  (by place)\n    ⬜ Publish  (by place)\n      💭 Later  (by place)\n      💭 Rel  (shipped)\n",
		},
	} {
		tree := append([]string{"--no-ids", "tree", "--titles"}, c.args...)
		if got := p.pmoOK(tree...); got != c.full {
			t.Errorf("%v:\n%s", c.args, got)
		}
		if got := p.pmoOK(append(tree, "--reduce")...); got != c.want {
			t.Errorf("%v --reduce:\n%s", c.args, got)
		}
	}
	if r := p.pmo("tree", "--reduce"); r.code != 2 || !strings.Contains(r.err, "--reduce goes with --follow") {
		t.Errorf("--reduce alone: %+v", r)
	}
}

// Unlinking a wait that no link makes changes nothing and is no failure, and stderr says that the wait stands, why,
// and what changes it: moving a milestone or a checkpoint for a wait by place, unlinking ships for a release. A link
// that records a wait by place too is removed, and the wait still stands.
func TestUnlinkingAWaitThatNoLinkMakesSaysItStands(t *testing.T) {
	t.Parallel()
	p := placeProject(t)
	for _, c := range []struct {
		args      []string
		out, note string
	}{
		{
			[]string{"unlink", "later", "waits-for", "prepare"},
			"later waits-for prepare\n",
			"pmo: note: later still waits for prepare by its place on the road, and no link makes that wait: moving either of the two changes it\n",
		},
		{
			[]string{"unlink", "rel", "waits-for", "review"},
			"rel waits-for review\n",
			"pmo: note: rel still waits for review, which it ships, and no link makes that wait: pmo unlink rel ships review changes it\n",
		},
		{
			[]string{"unlink", "publish", "waits-for", "gate"},
			"publish waits-for gate\n",
			"pmo: note: publish still waits for gate by its place on the road, and no link makes that wait: moving either of the two changes it\n",
		},
		{[]string{"unlink", "publish", "waits-for", "prepare"}, "publish waits-for prepare\n", ""},
	} {
		r := p.pmo(c.args...)
		if r.code != 0 || r.out != c.out || noHints(r.err) != c.note {
			t.Errorf("%v: %+v", c.args, r)
		}
	}
	p.pmoOK("link", "gate", "waits-for", "review")
	r := p.pmo("unlink", "review", "awaited-by", "gate", "--json")
	if r.code != 0 || r.out != `{"from":"gate","to":"review","type":"waits-for"}`+"\n" || !strings.Contains(r.err, "pmo: note: gate still waits for review by its place") {
		t.Errorf("a recorded wait by place: %+v", r)
	}
	if got := roadFacts(t, p, "open_waits"); !strings.Contains(got, "Gate  open_waits=2\n") {
		t.Errorf("the wait by place went with the link:\n%s", got)
	}
}
