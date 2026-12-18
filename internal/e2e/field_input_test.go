package e2e

import (
	"strings"
	"testing"
)

func TestSchedulingAdviceRequiresDeliveryWork(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoOK("add", "checkpoint", "Cut", "--id", "cut")
	p.commitAt(day(1))
	for _, kind := range []string{"decision", "design", "checkpoint", "milestone", "release", "taskset", "screen", "eval", "bug"} {
		want := kind == "bug" || kind == "screen" || kind == "eval"
		for _, arg := range []string{"--checkpoint=cut", "checkpoint=cut", "owner=cut", "--in=cut"} {
			code := 2
			if arg == "--in=cut" {
				code = 1
			}
			r := p.pmo("add", "--id", "sample", kind, "Sample", arg)
			if r.code != code || strings.Contains(r.err, "pmo plan") != want {
				t.Errorf("%s %s: %+v", kind, arg, r)
			}
		}
	}
	if p.git("status", "--porcelain") != "" {
		t.Fatal("a refusal changed the project")
	}
}

func TestAddKeepsAssignmentsOutOfTitles(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	before := p.read("project.pmo")
	for word, hint := range map[string]string{
		"tags=fast": "--tag", "parent=host": "--in", "body=@memo": "--body",
		"checkpoint=release": "pmo plan", "id=test": "--id", "priorty=P2": "pmo add --help",
	} {
		r := p.pmo("add", "bug", "Check input", word)
		if r.code != 2 || !strings.Contains(r.err, hint) || p.read("project.pmo") != before {
			t.Fatalf("%q: expected refusal with %q and no write, got %+v", word, hint, r)
		}
	}
	p.pmoOK("add", "bug", "Check tags=fast", "a=b", "priority=P2", "--id", "test")
	wantAll(t, p.pmoOK("show", "test"), "title:    Check tags=fast a=b", "priority: P2")
	p.pmoOK("add", "bug", "--id", "literal", "--", "status=ok", "tags=fast")
	wantAll(t, p.pmoOK("show", "literal"), "title:    status=ok tags=fast")
}

func TestAddNormalisesPriorityAndStatus(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.add("feature", "From flags", "--priority", "p1", "--status", "wip")
	p.add("feature", "From words", "priority=p2", "status=in_progress")
	wantAll(t, p.pmoOK("show", "from-flags"), "status:   🟨 building", "priority: P1")
	wantAll(t, p.pmoOK("show", "from-words"), "status:   🟨 building", "priority: P2")
	before := p.pmoOK("list", "--json")
	r := p.pmo("add", "feature", "Ambiguous", "--status", "done")
	if r.code != 1 || !strings.Contains(r.err, "claimed (said to be done) or verified (proven)") {
		t.Fatalf("ambiguous status: %+v", r)
	}
	if p.pmoOK("list", "--json") != before {
		t.Fatal("a refusal changed the project")
	}
}

func TestSetProtectsFieldsAndKeepsBodyInput(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoOK("add", "bug", "Guard", "note=Keep")
	p.write("memo.txt", "Body from file\n")
	before := p.read("project.pmo")
	for _, args := range [][]string{
		{"note=@memo.txt"}, {"--note", "@./missing"}, {"--summary=@draft notes.txt"},
		{"proof", "@/tmp/report", "--dry-run"}, {"note=@memo", "--body", "@missing"},
	} {
		r := p.pmo(append([]string{"set", "guard", "title=Updated"}, args...)...)
		if r.code != 2 || !strings.Contains(r.err, "--body") || !strings.Contains(r.err, "literal") || p.read("project.pmo") != before {
			t.Fatalf("%q: expected refusal before reading or writing, got %+v", args, r)
		}
	}
	p.pmoOK("set", "guard", "--body", "@memo.txt", "--", "note=@memo.txt")
	wantAll(t, p.pmoOK("show", "guard"), "note:     @memo.txt", "Body from file")
	p.pmoInOK("Body from input\n", "set", "guard", "--body", "-", "note=Ask @tester")
	wantAll(t, p.pmoOK("show", "guard"), "note:     Ask @tester", "Body from input")
}

func TestAmbiguousFieldsAbortTheWholeBatch(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoOK("add", "task", "Guard", "note=Keep")
	before := p.read("project.pmo")
	for _, r := range []result{
		p.pmoIn("set guard priority=P1\nadd bug Error tags=test\n", "batch"),
		p.pmoIn(`{"cmd":"set","args":["guard","title=Other"]}
{"cmd":"set","args":["guard","note=@missing"],"body":"New body"}
`, "batch", "--jsonl"),
	} {
		if r.code == 0 || p.read("project.pmo") != before {
			t.Fatalf("expected rejected batch without changes, got %+v", r)
		}
	}
}
