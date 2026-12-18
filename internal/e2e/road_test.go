package e2e

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const roadSetup = `
add checkpoint "First step" --status verified
add milestone POC --status verified
add checkpoint "Second step"
add milestone MVP --summary "one real project runs on it"
add feature "Push back" --status verified --proof TestPushBack
add feature "Keep the context" --status agreed
add feature "Dropped" --status not-planned
add task "Run it on a real project" --status agreed
link second-step delivers push-back
link second-step delivers keep-the-context
link second-step delivers dropped
link second-step delivers run-it-on-a-real-project
add release v0.1.0 --id release-0-1-0 --status verified
link release-0-1-0 ships first-step
`

func roadProject(t *testing.T) *project {
	p := newProject(t)
	p.pmoInOK(roadSetup, "batch")
	return p
}

func TestMilestonesStandBetweenCheckpoints(t *testing.T) {
	t.Parallel()
	p := roadProject(t).inProcess()
	// the roadmap and the releases are docs of the plan: they are read with the commands, and no file is written
	if got := p.docFiles(); len(got) != 0 {
		t.Errorf("docs: %v", got)
	}
	wantLines(t, p.pmoOK("tree", "checkpoint"), "✅ 1 First step  [first-step]", "💭 2 Second step  1 of 3 verified  [second-step]")
	wantLines(t, p.pmoOK("tree", "milestone"), "✅ POC  [poc]")
	wantLines(t, p.pmoOK("list", "--kind", "milestone"), "poc  -  verified  -  milestone  POC")
}

func TestThePhaseOfACheckpointFollowsItsWork(t *testing.T) {
	t.Parallel()
	p := roadProject(t)
	phase := func(want string) {
		t.Helper()
		wantLines(t, p.pmoOK("summary"), "  checkpoint: 💭 2 Second step [second-step] — "+want+" delivered items verified", "  milestone: 💭 MVP [mvp] — 1 open checkpoint before it")
	}
	phase("implementation, 1 of 3") // the dropped feature is not owed
	p.pmoOK("set", "keep-the-context", "status=on-hold")
	phase("implementation, 1 of 3")
	p.pmoOK("set", "keep-the-context", "status=claimed")
	phase("testing, 1 of 3")
	p.pmoOK("set", "keep-the-context", "status=verified")
	p.pmoOK("set", "run-it-on-a-real-project", "status=verified")
	phase("delivery, 3 of 3")
	p.add("issue", "It is slow")
	p.pmoOK("link", "it-is-slow", "blocks", "second-step")
	phase("testing, 3 of 3")
	p.pmoOK("link", "release-0-1-0", "ships", "second-step")
	phase("delivered, 3 of 3")
}

func TestSummaryCountsDirectMilestoneCheckpointsAcrossModules(t *testing.T) {
	t.Parallel()
	p := placeProject(t)
	p.pmoInOK(`
add checkpoint Draft --in blue --id draft --status on-hold
add checkpoint Other --in blue --id other
add milestone Ready --id ready
link ready waits-for gate
link ready waits-for draft
link gate waits-for review
link gate waits-for draft
`, "batch")
	// Ready waits for Gate, but the two checkpoints before Gate are not direct waits of Ready.
	wantLines(t, p.pmoOK("summary", "--no-ids"), "  milestone: 💭 Ready — 1 open checkpoint before it")
	// Review is both before Gate and explicitly linked to it. Count it once.
	wantLines(t, p.pmoOK("summary", "--in", "red"), "  milestone: 💭 Gate [gate] — 3 open checkpoints before it")
	checkLeft := func(want int) {
		t.Helper()
		var got struct {
			Scopes []struct {
				Milestone struct{ Left int }
			}
		}
		out := p.pmoOK("summary", "--in", "red", "--json")
		if err := json.Unmarshal([]byte(out), &got); err != nil || len(got.Scopes) != 1 || got.Scopes[0].Milestone.Left != want {
			t.Fatalf("want %d remaining, got %s (%v)", want, out, err)
		}
	}
	checkLeft(3)
	p.pmoOK("set", "draft", "status=verified", "proof=checked")
	checkLeft(2)
	p.pmoOK("set", "draft", "status=agreed")
	checkLeft(3)
	p.pmoOK("set", "draft", "status=archived")
	checkLeft(2)
	wantLines(t, p.pmoOK("summary", "--no-ids"), "  milestone: 💭 Ready — 0 open checkpoints before it")
}

func TestKindsInCheckAndRoadErrors(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK("add eval Speed\nadd decision Choice\nadd issue Change\n", "batch")
	wantAll(t, p.pmo("check", "speed").err, "speed is an eval")
	wantAll(t, p.pmo("check", "choice").err, "choice is a decision")
	wantAll(t, p.pmo("summary", "--in", "change").err, "change is an issue")
	wantAll(t, p.pmo("plan", "change", "--in", "speed").err, "speed is an eval")
}

func TestDecisionsDesignsAndScreens(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.add("feature", "The dashboard")
	p.write("why.md", "The second level held features. See [[one-level]].\n")
	p.add("design", "Checkpoints have one level", "--id", "one-level")
	p.pmoOK("add", "decision", "No second level", "--body", "@why.md")
	p.add("screen", "The top of the roadmap", "--id", "roadmap-top", "--status", "specced")
	p.pmoOK("link", "no-second-level", "shapes", "one-level")
	p.pmoOK("link", "roadmap-top", "draws", "the-dashboard")
	if got := p.docFiles(); !slices.Equal(got, []string{"DESIGNS.md", "UIUX.md"}) {
		t.Errorf("a decision and a feature are in the plan, and the plan is written nowhere: %v", got)
	}
	wantLines(t, p.read("DESIGNS.md"), "**Shaped by** (1):", "- No second level")
	wantLines(t, p.read("UIUX.md"), "**Draws** (1):", "- 💭 The dashboard")
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"set", "no-second-level", "status=agreed"}, "takes no status"},
		{[]string{"link", "the-dashboard", "shapes", "one-level"}, "shapes links may start only at: decision"},
		{[]string{"link", "roadmap-top", "draws", "one-level"}, "draws links may end only at: feature"},
	} {
		if r := p.pmo(c.args...); r.code != 1 || !strings.Contains(r.err, c.want) {
			t.Errorf("%v: exit %d %q, want a failure mentioning %q", c.args, r.code, r.err, c.want)
		}
	}
}

func TestAHandWrittenFileIsNeverWrittenOver(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.write("DESIGNS.md", "# My own rules\n")
	r := p.pmo("add", "design", "One rule")
	if r.code != 1 || !strings.Contains(r.err, "DESIGNS.md is a file that pmo did not write") {
		t.Errorf("exit %d %q", r.code, r.err)
	}
	if got := p.read("DESIGNS.md"); got != "# My own rules\n" || strings.Contains(p.storeText(), "one-rule") {
		t.Errorf("the file or the store changed: %q", got)
	}
	// other docs are not held up by it
	p.add("feature", "A feature")
}

func TestCurrentCheckpointPrefersActiveWorkOverEarlierOpenOne(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add checkpoint "Measure later" --id cp-wait --status agreed
add feature "Shipped feature" --id shipped --status verified --proof TestShipped
link cp-wait delivers shipped
add checkpoint "Active step" --id cp-active --status agreed
add feature "In progress" --id wip --status building
link cp-active delivers wip
`, "batch")
	if got := p.pmoOK("summary"); !strings.Contains(got, "Active step [cp-active]") {
		t.Errorf("summary should pick active checkpoint cp-active over earlier agreed cp-wait:\n%s", got)
	}
	p.pmoOK("dashboard")
	dom := dumpDOM(t, p.dir+"/pmo.html", "")
	if !regexp.MustCompile(`<section class="stop is-here place"><span class="stop-node"><span class="twig-node is-aim"[^>]*>2</span>`).MatchString(dom) {
		t.Errorf("dashboard should highlight checkpoint 2 (cp-active) as is-here")
	}
	// when no open checkpoint has building/claimed work, it falls back to the first open one in order
	p.pmoOK("set", "wip", "status=agreed")
	if got := p.pmoOK("summary"); !strings.Contains(got, "Measure later [cp-wait]") {
		t.Errorf("summary should fall back to first open checkpoint cp-wait:\n%s", got)
	}
}
