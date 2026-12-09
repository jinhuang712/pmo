package e2e

import (
	"strings"
	"testing"
)

// planned is a project with two checkpoints, and four pieces of work in the first.
func planned(t *testing.T) *project {
	t.Helper()
	p := newProject(t)
	p.pmoInOK(`
add checkpoint "Near" --id near --status building
add checkpoint "Next" --id next-one --status agreed
add feature "Ant" --id ant --status agreed
add feature "Bee" --id bee --status agreed
add feature "Cat" --id cat --status agreed
add task "Dog" --id dog --status agreed
plan ant bee cat dog --in near
`, "batch")
	return p
}

// work lists the IDs of what a checkpoint delivers, in order.
func (p *project) work(checkpoint string, more ...string) string {
	p.t.Helper()
	var ids []string
	for line := range strings.SplitSeq(strings.TrimSpace(p.pmoOK(append([]string{"list", "--checkpoint", checkpoint}, more...)...)), "\n") {
		id, _, _ := strings.Cut(line, " ")
		ids = append(ids, id)
	}
	return strings.Join(ids, " ")
}

func (p *project) wantWork(checkpoint, want string) {
	p.t.Helper()
	if got := p.work(checkpoint); got != want {
		p.t.Errorf("the work of %s is %q, want %q", checkpoint, got, want)
	}
}

func TestPlanPutsTheWorkOfACheckpointInOrder(t *testing.T) {
	p := planned(t)
	p.wantWork("near", "ant bee cat dog")
	if got := p.read("project.pmo"); strings.Contains(got, "\nstep: ") {
		t.Errorf("work that nobody put in order has a step:\n%s", got)
	}
	if got, want := p.pmoOK("plan", "dog", "cat", "--first"), "dog  near  Dog\ncat  near  Cat\n"; got != want {
		t.Errorf("plan printed %q, want %q", got, want)
	}
	p.wantWork("near", "dog cat ant bee")
	if n := strings.Count(p.read("project.pmo"), "\nstep: "); n != 2 {
		t.Errorf("%d items have a step, want the 2 that were placed", n)
	}
	p.pmoOK("plan", "bee", "--after", "dog")
	p.wantWork("near", "dog bee cat ant")
	p.pmoOK("plan", "dog", "--after", "ant")
	p.wantWork("near", "bee cat ant dog")
	p.pmoOK("plan", "dog", "--before", "cat")
	p.wantWork("near", "bee dog cat ant")

	road := p.read("ROADMAP.md")
	if b, d := strings.Index(road, "[Bee]"), strings.Index(road, "Dog (`dog`)"); b < 0 || d < b || strings.Index(road, "[Cat]") < d {
		t.Errorf("ROADMAP.md is not in the order of the work:\n%s", road)
	}
	p.pmoOK("set", "bee", "status=verified", "proof=seen")
	if got := p.work("near", "--open"); got != "dog cat ant" {
		t.Errorf("the open work is %q", got)
	}
}

// One command takes an item out of one checkpoint and puts it in another, so it is never in two or in none.
func TestPlanMovesWorkToAnotherCheckpoint(t *testing.T) {
	p := planned(t)
	p.pmoOK("plan", "bee", "--first")
	p.pmoOK("plan", "bee", "cat", "--in", "next-one")
	p.wantWork("near", "ant dog")
	p.wantWork("next-one", "bee cat")
	if got := p.read("project.pmo"); strings.Contains(got, "\nstep: ") {
		t.Errorf("a place in the old checkpoint came along:\n%s", got)
	}
	p.pmoOK("plan", "ant", "--before", "cat") // the item to stand next to names the checkpoint
	p.wantWork("near", "dog")
	p.wantWork("next-one", "bee ant cat")
	before := p.read("project.pmo")
	p.pmoOK("plan", "ant", "--in", "next-one") // it is there already, and keeps its place
	if p.read("project.pmo") != before {
		t.Error("planning work where it is changed the store")
	}
	p.pmoOK("unlink", "next-one", "delivers", "ant")
	if got := p.read("project.pmo"); strings.Count(got, "\nstep: ") != 1 {
		t.Errorf("the place did not go with the link:\n%s", got)
	}
}

// Each module has a road of its own, so the plan of one takes nothing from another.
func TestPlanLeavesTheRoadOfAnotherModuleAlone(t *testing.T) {
	p := planned(t)
	p.pmoInOK(`
add module "Lib" --id lib --path lib
add checkpoint "Lib step" --id lib-step --in lib
plan ant --in lib-step
`, "batch")
	p.wantWork("near", "ant bee cat dog")
	p.wantWork("lib-step", "ant")
	if r := p.pmo("plan", "ant", "--first"); r.code != 1 || !strings.Contains(r.err, "more than one checkpoint delivers ant; name one with --in") {
		t.Errorf("plan with two checkpoints: %+v", r)
	}
}

func TestPlanSaysWhatItCannotDo(t *testing.T) {
	p := planned(t)
	p.add("feature", "Elk", "--id", "elk")
	for _, c := range []struct {
		args []string
		code int
		says string
	}{
		{[]string{"plan", "ant"}, 2, "say where to"},
		{[]string{"plan", "--in", "near"}, 2, "expected <id>..."},
		{[]string{"plan", "ant", "--first", "--after", "bee"}, 2, "only one of"},
		{[]string{"plan", "ant", "--after", "ant"}, 1, "cannot stand next to itself"},
		{[]string{"plan", "ant", "--in", "bee"}, 1, "--in: bee is a feature and not a checkpoint"},
		{[]string{"plan", "elk", "--first"}, 1, "no checkpoint delivers elk"},
		{[]string{"plan", "ant", "--in", "next-one", "--after", "bee"}, 1, "next-one does not deliver bee"},
		{[]string{"list", "--checkpoint", "ant"}, 1, "--checkpoint: ant is a feature and not a checkpoint"},
	} {
		before := p.read("project.pmo")
		if r := p.pmo(c.args...); r.code != c.code || !strings.Contains(r.err, c.says) {
			t.Errorf("%v: %+v, want code %d and %q", c.args, r, c.code, c.says)
		}
		if p.read("project.pmo") != before {
			t.Errorf("%v changed the store", c.args)
		}
	}
}

// Two people place two items at the same spot on two branches: both stay, in an order that is the same for everyone,
// and the next placement finds room.
func TestTwoBranchesPlaceWorkAtOneSpot(t *testing.T) {
	p := planned(t)
	p.git("add", "-A")
	p.git("commit", "-qm", "base")
	p.git("checkout", "-qb", "other")
	p.pmoOK("plan", "cat", "--first")
	p.git("commit", "-qam", "cat first")
	p.git("checkout", "-q", "-")
	p.pmoOK("plan", "bee", "--first")
	p.git("commit", "-qam", "bee first")
	p.git("merge", "-q", "--no-edit", "other")
	p.wantWork("near", "bee cat ant dog")
	p.pmoOK("plan", "dog", "--before", "cat")
	p.wantWork("near", "bee dog cat ant")
	if got := p.pmoOK("check"); strings.Contains(got, "step") {
		t.Errorf("check: %s", got)
	}
}

func TestTheSummaryAndTheTreeSayHowFarTheWorkIs(t *testing.T) {
	p := planned(t)
	if got := p.pmoOK("summary"); strings.Contains(got, "  next: ") {
		t.Errorf("nobody put the work in order, and the summary says what is next:\n%s", got)
	}
	p.pmoInOK(`
plan bee dog cat --first
set bee status=verified proof=seen
add issue "Stuck" --id stuck
link stuck blocks dog
set cat priority=P2
`, "batch")
	got := p.pmoOK("summary")
	if want := "1 of 4 delivered items verified\n  next: cat  P2  agreed  Cat\n"; !strings.Contains(got, want) {
		t.Errorf("summary lacks %q:\n%s", want, got)
	}
	tree := p.pmoOK("tree", "checkpoint")
	if want := "🟨 1 Near  1 of 4 verified  [near]\n⬜ 2 Next  [next-one]\n"; tree != want {
		t.Errorf("tree:\n%s\nwant:\n%s", tree, want)
	}
}

// The question about the nearest work comes first, and one about work with no plan yet can wait.
func TestTheSummaryBringsUpTheNearestQuestionFirst(t *testing.T) {
	p := planned(t)
	p.pmoInOK(`
add checkpoint "Later" --id later
add feature "Far" --id far
add feature "Loose" --id loose
add feature "Part of ant" --id ant-part --in ant
plan bee --in next-one
plan far --in later
add issue "Q far" --id q-far --class discussion --priority P0
add issue "Q loose" --id q-loose --class discussion --priority P0
add issue "Q next" --id q-next --class discussion --priority P1
add issue "Q near" --id q-near --class discussion --priority P3
link q-far blocks far
link q-loose blocks loose
link q-next blocks bee
link q-near blocks ant-part
`, "batch")
	want := "  owner: 3 questions hold up work, to bring up one at a time:\n" +
		"    q-near  P3  Q near — holds up ant-part\n    q-next  P1  Q next — holds up bee\n    q-loose  P0  Q loose — holds up loose\n"
	if got := p.pmoOK("summary"); !strings.Contains(got, want) {
		t.Errorf("summary:\n%s\nwant:\n%s", got, want)
	}
	// the checkpoint that the project is at is near, also while it is an idea
	p.pmoInOK("set near status=verified proof=seen\nset next-one status=verified proof=seen\n", "batch")
	if got := p.pmoOK("summary"); !strings.Contains(got, "    q-far  P0  Q far — holds up far\n") {
		t.Errorf("the question about the current checkpoint is left out:\n%s", got)
	}
}
