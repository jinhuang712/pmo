package e2e

import (
	"slices"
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
	for line := range strings.SplitSeq(strings.TrimSpace(p.pmoOK(append([]string{"list", "--from", checkpoint, "--follow", "delivers", "--depth", "1"}, more...)...)), "\n") {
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

// countSteps counts the places in the work of a checkpoint in the text of a store: the field step of an item in
// version 1, and the value step of a link in version 2.
func countSteps(text string) int {
	return strings.Count(text, "\nstep: ") + strings.Count(text, " step=")
}

func TestPlanPutsTheWorkOfACheckpointInOrder(t *testing.T) {
	t.Parallel()
	p := planned(t)
	p.wantWork("near", "ant bee cat dog")
	if got := p.storeText(); countSteps(got) > 0 {
		t.Errorf("work that nobody put in order has a step:\n%s", got)
	}
	if got, want := p.pmoOK("plan", "dog", "cat", "--first"), "dog  near  Dog\ncat  near  Cat\n"; got != want {
		t.Errorf("plan printed %q, want %q", got, want)
	}
	p.wantWork("near", "dog cat ant bee")
	if n := countSteps(p.storeText()); n != 2 {
		t.Errorf("%d items have a step, want the 2 that were placed", n)
	}
	p.pmoOK("plan", "bee", "--after", "dog")
	p.wantWork("near", "dog bee cat ant")
	p.pmoOK("plan", "dog", "--after", "ant")
	p.wantWork("near", "bee cat ant dog")
	p.pmoOK("plan", "dog", "--before", "cat")
	p.wantWork("near", "bee dog cat ant")

	p.pmoOK("set", "bee", "status=verified", "proof=seen")
	if got := p.work("near", "--open"); got != "dog cat ant" {
		t.Errorf("the open work is %q", got)
	}
}

// One command takes an item out of one checkpoint and puts it in another, so it is never in two or in none.
func TestPlanMovesWorkToAnotherCheckpoint(t *testing.T) {
	t.Parallel()
	p := planned(t)
	p.pmoOK("plan", "bee", "--first")
	p.pmoOK("plan", "bee", "cat", "--in", "next-one")
	p.wantWork("near", "ant dog")
	p.wantWork("next-one", "bee cat")
	if got := p.storeText(); countSteps(got) > 0 {
		t.Errorf("a place in the old checkpoint came along:\n%s", got)
	}
	p.pmoOK("plan", "ant", "--before", "cat") // the item to stand next to names the checkpoint
	p.wantWork("near", "dog")
	p.wantWork("next-one", "bee ant cat")
	before := p.storeText()
	p.pmoOK("plan", "ant", "--in", "next-one") // it is there already, and keeps its place
	if p.storeText() != before {
		t.Error("planning work where it is changed the store")
	}
	p.pmoOK("unlink", "next-one", "delivers", "ant")
	if got := p.storeText(); countSteps(got) != 1 {
		t.Errorf("the place did not go with the link:\n%s", got)
	}
}

// The checkpoints of all modules are one road, so plan takes an item out of a checkpoint of another module too, in a
// store of either version. A link made by hand still makes a second checkpoint deliver it.
func TestPlanTakesAnItemOutOfAnotherModule(t *testing.T) {
	t.Parallel()
	for _, upgraded := range []bool{false, true} {
		p := planned(t)
		if upgraded {
			p.pmoOK("upgrade")
		}
		p.pmoInOK(`
add module "Lib" --id lib --path lib
add checkpoint "Lib step" --id lib-step --in lib
plan bee --first
plan ant --in lib-step
`, "batch")
		p.wantWork("near", "bee cat dog")
		p.wantWork("lib-step", "ant")
		p.pmoOK("plan", "bee", "--in", "lib-step", "--first")
		p.wantWork("near", "cat dog")
		p.wantWork("lib-step", "bee ant")
		if n := countSteps(p.storeText()); !packedRun() && n != 1 {
			t.Errorf("upgraded %v: %d places, want the one of bee in lib-step:\n%s", upgraded, n, p.storeText())
		}
		p.pmoOK("link", "near", "delivers", "ant")
		if r := p.pmo("plan", "ant", "--first"); r.code != 1 || !strings.Contains(r.err, "more than one checkpoint delivers ant; name one with --in") {
			t.Errorf("upgraded %v: plan with two checkpoints: %+v", upgraded, r)
		}
	}
}

func TestPlanSaysWhatItCannotDo(t *testing.T) {
	t.Parallel()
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
	} {
		before := p.storeText()
		if r := p.pmo(c.args...); r.code != c.code || !strings.Contains(r.err, c.says) {
			t.Errorf("%v: %+v, want code %d and %q", c.args, r, c.code, c.says)
		}
		if p.storeText() != before {
			t.Errorf("%v changed the store", c.args)
		}
	}
}

// Two people place two items at the same spot on two branches: both stay, in an order that is the same for everyone,
// and the next placement finds room.
func TestTwoBranchesPlaceWorkAtOneSpot(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	want := "  questions: 3 hold up work:\n" +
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

// TestShowPrintsTheStepThatALinkHolds covers the values of a link in pmo show: both ends of the link print the step,
// the JSON carries it, and a store of version 1, where the item holds its place, prints none.
func TestShowPrintsTheStepThatALinkHolds(t *testing.T) {
	t.Parallel()
	p := planned(t)
	p.pmoOK("plan", "dog", "--first")
	if got := p.pmoOK("show", "dog"); !packedRun() && strings.Contains(got, "step=") {
		t.Errorf("a store of version 1 has no values on a link:\n%s", got)
	}
	p.pmoOK("upgrade")
	_, step, found := strings.Cut(p.storeText(), "link: delivers dog step=")
	if !found {
		t.Fatalf("the store holds no step for dog:\n%s", p.storeText())
	}
	step, _, _ = strings.Cut(step, "\n")
	if got, want := p.pmoOK("show", "near"), "  delivers  dog  1  Dog  step="+step+"\n"; !strings.Contains(got, want) {
		t.Errorf("show near has no line %q:\n%s", want, got)
	}
	if got := p.pmoOK("show", "near"); strings.Count(got, "step=") != 1 {
		t.Errorf("only the work that was placed has a step:\n%s", got)
	}
	if got, want := p.pmoOK("show", "dog"), "  delivered-by  near  1  Near  step="+step+"\n"; !strings.Contains(got, want) {
		t.Errorf("show dog has no line %q:\n%s", want, got)
	}
	if got, want := p.pmoOK("show", "dog", "--json"), `"values":{"step":"`+step+`"}`; !strings.Contains(got, want) {
		t.Errorf("show dog --json has no %s:\n%s", want, got)
	}
}

// plan --changes says, for each item, the checkpoints it was in, the one it is in, and whether its place changed, so
// that a caller tells a move from a plan that changed nothing without reading the store again. A preview prints what
// the run prints, and the output without the flag is what it was.
func TestPlanSaysWhereEachItemWasAndWhetherItMoved(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	p.pmoInOK(`
add checkpoint C1 --id c1
add checkpoint C2 --id c2
add feature F --id ff
add task New --id nt
plan ff --in c1
`, "batch")
	wantLines(t, p.pmoOK("plan", "ff", "--in", "c1", "--dry-run", "--changes"), "ff  c1 -> c1  unchanged  F")
	wantLines(t, p.pmoOK("plan", "ff", "--in", "c2", "--dry-run", "--changes"), "ff  c1 -> c2  changed  F")
	wantLines(t, p.pmoOK("plan", "ff", "--in", "c2", "--changes"), "ff  c1 -> c2  changed  F")
	wantLines(t, p.pmoOK("plan", "ff", "--in", "c2", "--changes"), "ff  c2 -> c2  unchanged  F")
	if got := p.pmoOK("plan", "ff", "nt", "--in", "c2", "--first", "--changes", "--json"); got != `[{"id":"ff","title":"F","was":["c2"],"checkpoint":"c2","changed":true},{"id":"nt","title":"New","was":[],"checkpoint":"c2","changed":true}]`+"\n" {
		t.Errorf("--changes --json: %s", got)
	}
	got := p.pmoOK("plan", "ff", "--in", "c2", "--json")
	if !strings.HasPrefix(got, `[{"id":"ff","number":"1","kind":"feature","title":"F","status":"idea","rank":`) || strings.Contains(got, `"was"`) || strings.Contains(got, `"changed"`) {
		t.Errorf("the output without --changes is no longer the rows of the items: %s", got)
	}
}

// A plan that puts items where they stand already changes no step, whichever of --after, --before and --first names
// the place, so the store is as it was and --changes says unchanged.
func TestAPlanToWhereItemsStandChangesNothing(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	p.pmoInOK(`
add checkpoint C1 --id c1
add feature Aa --id aa
add feature Bb --id bb
add feature Cc --id cc
plan aa bb cc --in c1 --first
plan cc --in c1 --first
`, "batch")
	before := p.pmoOK("text")
	for _, args := range [][]string{{"aa", "--after", "cc"}, {"aa", "--before", "bb"}, {"cc", "--first"}, {"bb", "--after", "aa"}, {"aa", "bb", "--after", "cc"}} {
		out := p.pmoOK(append(append([]string{"plan"}, args...), "--in", "c1", "--changes")...)
		if strings.Contains(out, " changed ") {
			t.Errorf("plan %v: %s", args, out)
		}
		if p.pmoOK("text") != before {
			t.Fatalf("plan %v changed the store", args)
		}
	}
	wantLines(t, p.pmoOK("plan", "bb", "--in", "c1", "--after", "cc", "--changes"), "bb  c1 -> c1  changed  Bb")
}

func TestPlanChangesDisclosesThePreviousInheritedCheckpoint(t *testing.T) {
	t.Parallel()
	p := planned(t)
	p.pmoInOK(`
add feature Inner --id inner --in ant
add task Leaf --id leaf --in inner
add task Other --id other --in inner
add task Unplanned --id unplanned
`, "batch")
	wantLines(t, p.pmoOK("plan", "leaf", "unplanned", "--in", "near", "--changes", "--dry-run"),
		"leaf  near (via ant) -> near  changed  Leaf",
		"unplanned  - -> near  changed  Unplanned")
	want := `[{"id":"leaf","title":"Leaf","was":["near"],"was_via":"ant","checkpoint":"near","changed":true}]` + "\n"
	args := []string{"plan", "leaf", "--in", "near", "--changes", "--json"}
	if got := p.pmoOK(append(slices.Clone(args), "--dry-run")...); got != want {
		t.Fatalf("preview: %s, want %s", got, want)
	}
	if got := p.pmoOK(args...); got != want {
		t.Fatalf("plan: %s, want %s", got, want)
	}
	wantLines(t, p.pmoOK("plan", "leaf", "--in", "near", "--changes"), "leaf  near -> near  unchanged  Leaf")

	p.pmoOK("plan", "inner", "--in", "next-one")
	p.pmoOK("link", "near", "delivers", "inner")
	wantLines(t, p.pmoOK("plan", "other", "--in", "near", "--changes"),
		"other  near,next-one (via inner) -> near  changed  Other")
	wantLines(t, p.pmoOK("plan", "other", "--in", "next-one", "--changes"),
		"other  near -> next-one  changed  Other")
}

func TestPlanChangesDisclosesStepsGivenToAnUnorderedPrefix(t *testing.T) {
	t.Parallel()
	for _, anchor := range [][]string{{"--before", "cat"}, {"--after", "bee"}} {
		t.Run(strings.Join(anchor, " "), func(t *testing.T) {
			p := planned(t)
			p.add("task", "Fox", "--id", "fox")
			p.pmoOK("link", "next-one", "delivers", "bee")
			before := p.storeText()
			args := append([]string{"plan", "fox", "--in", "near"}, anchor...)
			wantLines(t, p.pmoOK(append(slices.Clone(args), "--dry-run")...), "fox  near  Fox")
			beeText, beeCheckpoints := "step changed in near", `["near"]`
			if !packedRun() {
				beeText, beeCheckpoints = "step changed in near,next-one", `["near","next-one"]`
			}
			wantText := []string{
				"fox  - -> near  changed  Fox",
				"ant  near -> near  step changed in near  Ant",
				"bee  near,next-one -> near,next-one  " + beeText + "  Bee",
			}
			wantLines(t, p.pmoOK(append(slices.Clone(args), "--changes", "--dry-run")...), wantText...)
			if p.storeText() != before {
				t.Fatal("preview changed the store")
			}
			want := `[{"id":"fox","title":"Fox","was":[],"checkpoint":"near","changed":true},{"id":"ant","title":"Ant","was":["near"],"checkpoint":"near","changed":true,"also_changed":true,"step_checkpoints":["near"]},{"id":"bee","title":"Bee","was":["near","next-one"],"checkpoint":"near","changed":true,"also_changed":true,"step_checkpoints":` + beeCheckpoints + `}]` + "\n"
			if got := p.pmoOK(append(slices.Clone(args), "--changes", "--json", "--dry-run")...); got != want {
				t.Fatalf("preview: %s, want %s", got, want)
			}
			wantLines(t, p.pmoOK(append(slices.Clone(args), "--changes")...), wantText...)
			p.wantWork("near", "ant bee fox cat dog")
			p.wantWork("next-one", "bee")
			after := p.storeText()
			if got := countSteps(after); got != 3 {
				t.Fatalf("steps = %d, want only the two required items and Fox", got)
			}
			wantLines(t, p.pmoOK(append(slices.Clone(args), "--changes")...), "fox  near -> near  unchanged  Fox")
			if p.storeText() != after {
				t.Fatal("repeated plan changed the store")
			}
		})
	}
}
