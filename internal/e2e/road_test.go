package e2e

import (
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
	p := roadProject(t)
	want := "Roadmap\n├── ✅ 1 First step  [first-step]\n├── ✅ POC  [poc]\n├── 💭 2 Second step  [second-step]\n└── 💭 MVP — one real project runs on it  [mvp]\n"
	if doc := p.read("ROADMAP.md"); !strings.Contains(doc, want) || !strings.Contains(doc, "<a id=\"mvp\"></a>\n## MVP\n") {
		t.Errorf("ROADMAP.md:\n%s", doc)
	}
	wantLines(t, p.read("RELEASES.md"), "└── ✅ v0.1.0  [release-0-1-0]", "- ✅ [1 First step](ROADMAP.md#first-step)")
	wantLines(t, p.pmoOK("tree", "milestone"), "✅ POC  [poc]")
	wantLines(t, p.pmoOK("list", "--kind", "milestone"), "poc  -  verified  -  milestone  POC")
}

func TestThePhaseOfACheckpointFollowsItsWork(t *testing.T) {
	p := roadProject(t)
	phase := func(want string) {
		t.Helper()
		wantLines(t, p.pmoOK("summary"), "  checkpoint: 💭 2 Second step [second-step] — "+want+" delivered items verified", "  milestone: 💭 MVP [mvp] — 1 open checkpoints before it")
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

func TestDecisionsDesignsAndScreens(t *testing.T) {
	p := newProject(t)
	p.add("feature", "The dashboard")
	p.write("why.md", "The second level held features. See [[one-level]].\n")
	p.add("design", "Checkpoints have one level", "--id", "one-level")
	p.pmoOK("add", "decision", "No second level", "--body", "@why.md")
	p.add("screen", "The top of the roadmap", "--id", "roadmap-top", "--status", "specced")
	p.pmoOK("link", "no-second-level", "shapes", "one-level")
	p.pmoOK("link", "roadmap-top", "draws", "the-dashboard")
	doc := p.read("DECISIONS.md")
	wantLines(t, doc, "└── 1 No second level  [no-second-level]", "The second level held features. See [1 Checkpoints have one level](DESIGNS.md#one-level).")
	if strings.Contains(doc, "Status:") {
		t.Errorf("a decision has no status, so its doc has no legend:\n%s", doc)
	}
	wantLines(t, p.read("DESIGNS.md"), "**Shaped by** (1):", "- [1 No second level](DECISIONS.md#no-second-level)")
	wantLines(t, p.read("FEATURES.md"), "**Drawn by** (1):", "- 📐 [1 The top of the roadmap](UIUX.md#roadmap-top)")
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
	p := newProject(t)
	p.write("DESIGNS.md", "# My own rules\n")
	r := p.pmo("add", "design", "One rule")
	if r.code != 1 || !strings.Contains(r.err, "DESIGNS.md is a file that pmo did not write") {
		t.Errorf("exit %d %q", r.code, r.err)
	}
	if got := p.read("DESIGNS.md"); got != "# My own rules\n" || strings.Contains(p.read("project.pmo"), "one-rule") {
		t.Errorf("the file or the store changed: %q", got)
	}
	// other docs are not held up by it
	p.add("feature", "A feature")
}
