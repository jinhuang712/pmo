package e2e

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"
)

// Fixing the cutoff protects today's dispatch. Bulk export is the only work
// serving the reach goal. Neither question changes the owner's chosen order.
const comparisonPlan = `
add checkpoint Dispatch --id dispatch
add objective "Meet the cutoff" --id timely
add objective "Reach more readers" --id reach
add eval "Dispatch by noon" --in timely --id cutoff
add eval "Readers per batch" --in reach --id audience
add bug "Repair the clock" --id clock --priority P1 --effort S --summary "Late dispatch today without a fix"
add feature "Bulk export" --id bulk --priority P1 --effort XL --class must-have --summary "Deliver to all readers in one batch"
add task "Clean logs" --id tidy --priority P2
add task "Check encoding" --id encoding --in bulk
add issue "Pick a region" --id region --class discussion
link cutoff checks clock
link audience checks bulk
link region blocks tidy
link tidy relates bulk
plan bulk clock --in dispatch --first
plan tidy --in dispatch
`

func TestCompareWorkWithoutMovingIt(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(comparisonPlan, "batch")
	p.commitAt(day(1))
	read := func(order string) []map[string]string {
		return rowsOf(t, p.pmoOK("list", "--from", "dispatch", "--follow", "delivers", "--depth", "1",
			"--sort", order, "--select", "kind,class,step,rank,priority,effort,open_blockers,summary", "--json"))
	}
	priority := read("priority")
	if !slices.Equal(idsOf(priority), []string{"bulk", "clock", "tidy"}) {
		t.Fatalf("priority tie lost plan order: %v", priority)
	}
	bulk, clock, tidy := priority[0], priority[1], priority[2]
	if bulk["step"] == "" || bulk["step"] >= clock["step"] || tidy["step"] != "" ||
		bulk["priority"] != clock["priority"] || bulk["class"] != "must-have" ||
		clock["effort"] != "S" || bulk["effort"] != "XL" || tidy["effort"] != "" || tidy["open_blockers"] != "1" {
		t.Fatalf("missing placement, estimate or blocker: %v", priority)
	}
	for key, want := range map[string][]map[string]string{
		"effort": {clock, bulk, tidy}, "-effort": {bulk, clock, tidy}, "-step": {clock, bulk, tidy},
	} {
		if got := read(key); !slices.EqualFunc(got, want, maps.Equal) {
			t.Errorf("%s changed the facts or misplaced an unknown: %v", key, got)
		}
	}
	for goal, work := range map[string]string{"timely": "clock", "reach": "bulk"} {
		got := p.pmoOK("list", "--from", goal, "--follow", "children,checks", "--depth", "2", "--schedulable", "true", "--json", "--select", "id")
		if !slices.Equal(idsOf(rowsOf(t, got)), []string{work}) {
			t.Errorf("%s should lead to %s alone: %s", goal, work, got)
		}
	}
	checkComparisonReads(t, p, bulk["step"], clock["step"])
	if p.work("dispatch") != "bulk clock tidy" || p.git("status", "--porcelain") != "" {
		t.Fatal("comparison changed the plan")
	}
}

func checkComparisonReads(t *testing.T, p *project, first, second string) {
	t.Helper()
	byEffort := p.pmoOK("list", "--from", "dispatch", "--follow", "delivers", "--by", "effort", "--select", "step,effort")
	wantAll(t, byEffort, "effort: S (1)", "step="+second+"  effort=S", "step="+first+"  effort=XL", "effort: - (1)", "step=-  effort=-")
	wantAll(t, p.pmoOK("show", "bulk", "--select", "step"), "step:     "+first)
	tree := p.pmoOK("tree", "--from", "dispatch", "--follow", "owns", "--depth", "1", "--json", "--select", "step,children")
	var roots []struct {
		Children []struct{ ID, Step string }
	}
	if err := json.Unmarshal([]byte(tree), &roots); err != nil || len(roots) != 1 || len(roots[0].Children) != 4 {
		t.Fatalf("owned work: %v %s", err, tree)
	}
	for i, want := range []struct{ ID, Step string }{{"bulk", first}, {"encoding", ""}, {"clock", second}, {"tidy", ""}} {
		if roots[0].Children[i] != want {
			t.Errorf("child %d, want %v: %s", i, want, tree)
		}
	}
}

func TestComparisonTermsSeparateJudgementFromRecordedFacts(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	for _, term := range []string{"importance", "urgency", "cost", "benefit", "ranking"} {
		wantAll(t, p.pmoOK("help", term), term+"  (judgement:")
	}
	wantAll(t, p.pmoOK("help", "comparison"), "comparison is a value of class")
	wantAll(t, p.pmoOK("help", "priority"), "If priority already reflects urgency")
	wantAll(t, p.pmoOK("help", "ranking", "--json"), `"fact":"judgement"`, "--sort effort", "--sort priority")
}

func TestDeliveryStepFollowsItsCheckpoint(t *testing.T) {
	t.Parallel()
	p := planned(t)
	p.pmoOK("plan", "dog", "--first")
	list := func(from string) string {
		return p.pmoOK("list", "task", "--from", from, "--follow", "delivers", "--json", "--select", "step")
	}
	before := list("near")
	p.pmoOK("upgrade")
	if after := list("near"); after != before || !strings.Contains(after, `"step"`) {
		t.Fatalf("step across upgrade: %s -> %s", before, after)
	}
	p.pmoInOK(`
link near delivers dog step=a
link next-one delivers dog step=b
rename dog hound
add story Walk --id walk
link walk covers ant step=z
`, "batch")
	wantAll(t, list("near"), `"step":"a"`)
	wantAll(t, list("next-one"), `"step":"b"`)
	wantAll(t, p.pmoOK("tree", "--from", "near,next-one", "--follow", "delivers", "--json", "--select", "step,children"),
		`"step":"a"`, `"step":"b"`)
	for _, out := range []string{list("near,next-one"), p.pmoOK("show", "ant", "hound", "--select", "step", "--json")} {
		if strings.Contains(out, `"step"`) {
			t.Errorf("ambiguous or unrelated position: %s", out)
		}
	}
	p.pmoOK("link", "next-one", "delivers", "hound", "step=")
	if out := list("near,next-one"); strings.Contains(out, `"step"`) {
		t.Errorf("ignored unordered delivery: %s", out)
	}
}

// The release ships all three stops. Only Publish requires Prepare. Review
// is the only source of the readability check. Change one fact per clone.
func TestCompareReleaseScopeOnCopies(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(releaseSetup+`
set prepare status=building
set review status=building
link edition ships prepare
add objective "Readable reports" --id readable
add eval "Readability" --id clarity --in readable
link review must-pass clarity
add issue "Choose format" --class discussion --id format
add issue "Select language" --class discussion --id language
add feature "Export" --id export
add task "Translate" --id translate
add task "Send" --id send
link format blocks export
link format blocks translate
link language blocks translate
link export blocks send
plan export translate --in prepare --first
plan send --in publish
`, "batch")
	p.commitAt(day(1))
	blockers := func(q *project) string {
		return q.pmoOK("list", "--from", "format", "--follow", "blocks", "--open", "--titles", "--select", "open_blockers")
	}
	direct := p.pmoOK("list", "--from", "format", "--follow", "blocks", "--depth", "1", "--titles")
	if strings.Contains(direct, "send") || strings.Contains(direct, "review") {
		t.Fatal(direct)
	}
	wantAll(t, direct, "export", "translate")
	before := blockers(p)
	wantAll(t, before, "Export  open_blockers=1", "Translate  open_blockers=2", "Send  open_blockers=1")
	resolved := p.cloneOf(false)
	resolved.pmoOK("set", "format", "status=verified", "proof=Format agreed")
	wantAll(t, blockers(resolved), "Export  open_blockers=0", "Translate  open_blockers=1", "Send  open_blockers=1")
	wantAll(t, resolved.pmoOK("list", "--from", "publish", "--follow", "waits-for", "--open"), "prepare")
	checkDeferredShipment(t, p)
	if blockers(p) != before || p.work("prepare") != "export translate" || p.git("status", "--porcelain") != "" {
		t.Fatal("trial changed the original project")
	}
}

func checkDeferredShipment(t *testing.T, p *project) {
	t.Helper()
	checks := func(q *project) string {
		return q.pmoOK("list", "eval", "--from", "edition", "--follow", "ships,must-pass", "--depth", "2", "--titles")
	}
	wantAll(t, checks(p), "clarity")
	for _, deferred := range []string{"review", "prepare"} {
		q := p.cloneOf(false)
		q.pmoOK("unlink", "edition", "ships", deferred)
		if diff := q.pmoOK("diff"); diff != "~ edition  link − ships "+deferred+"\n" {
			t.Fatalf("unexpected scope change: %s", diff)
		}
		got := deliveryCheck(t, q, "edition", 4)
		path := strings.Join(deliveryItem(t, got, "prepare").Path, " ")
		if deferred == "review" {
			if path != "edition ships prepare" || checks(q) != "" {
				t.Fatalf("lost independent check or changed unrelated path: %s, %s", path, checks(q))
			}
			wantAll(t, q.pmoOK("show", "review", "--select", "links"), "clarity")
		} else {
			if path != "edition ships publish waits-for prepare" || checks(q) != checks(p) {
				t.Fatalf("lost external prerequisite or independent check: %s, %s", path, checks(q))
			}
			wantAll(t, q.pmo("check", "edition", "--delivery").out, "gap  edition ships publish waits-for prepare")
		}
	}
}
