package e2e

import (
	"strings"
	"testing"
)

// wantLines checks that a text holds each line.
func wantLines(t *testing.T, text string, lines ...string) {
	t.Helper()
	for _, l := range lines {
		if !strings.Contains(text, l+"\n") {
			t.Errorf("no line %q in:\n%s", l, text)
		}
	}
}

func TestAnItemBesideTheLineKeepsTheStageItLeft(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.add("feature", "Push back", "--status", "building")
	p.pmoOK("set", "push-back", "status=on-hold")
	wantLines(t, p.pmoOK("show", "push-back"), "status:   ⏸️ on-hold, after building")
	// from one state beside the line to another, the stage stays
	p.pmoOK("set", "push-back", "status=halted")
	wantLines(t, p.pmoOK("show", "push-back"), "status:   🟥 halted, after building")
	// a doc that is written says the stage too
	q := newProject(t)
	q.add("screen", "Home", "--status", "building")
	q.pmoOK("set", "home", "status=halted")
	if doc := q.read("UIUX.md"); !strings.Contains(doc, "`home` · 🟥 halted, after building") {
		t.Errorf("UIUX.md:\n%s", doc)
	}
	// back on the line, it has left nothing
	p.pmoOK("set", "push-back", "status=building")
	if stored := p.storeText(); strings.Contains(stored, "from:") {
		t.Errorf("the stage is dropped on the way back:\n%s", stored)
	}
	// a hold is open, and an archived item is out of the open items by stage
	byStage := []string{"list", "--open", "--by", "status", "--count"}
	p.pmoOK("set", "push-back", "status=on-hold")
	if out := p.pmoOK(byStage...); !strings.Contains(out, "status: on-hold (1)") {
		t.Errorf("by stage:\n%s", out)
	}
	p.pmoOK("set", "push-back", "status=archived")
	if out := p.pmoOK(byStage...); strings.Contains(out, "on-hold") || strings.Contains(out, "archived") {
		t.Errorf("by stage:\n%s", out)
	}
}

func TestAStageThatDoesNotFitTheStatusIsReported(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.add("feature", "Push back", "--status", "building")
	text := p.storeText()
	p.putStore(strings.Replace(text, "status: building\n", "status: building\n\nfrom: agreed\n", 1))
	if r := p.pmo("check"); r.code != 4 || !strings.Contains(r.out, "from is kept only while the status is one of: on-hold, halted, not-planned, archived") {
		t.Errorf("check: exit %d %q", r.code, r.out)
	}
	p.putStore(strings.Replace(text, "status: building\n", "status: halted\n\nfrom: on-hold\n", 1))
	if r := p.pmo("check"); r.code != 4 || !strings.Contains(r.out, `from "on-hold" is not a stage of the main line`) {
		t.Errorf("check: exit %d %q", r.code, r.out)
	}
}

func TestProofStaysWithTheProvenItem(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.add("feature", "Push back", "--status", "verified", "--proof", "TestPushBack")
	wantLines(t, p.pmoOK("show", "push-back"), "proof:    TestPushBack")
	// putting it away keeps its proof, and taking the work up again drops it
	p.pmoOK("set", "push-back", "status=archived")
	wantLines(t, p.pmoOK("show", "push-back"), "status:   📦 archived, after verified", "proof:    TestPushBack")
	p.pmoOK("set", "push-back", "status=verified")
	p.pmoOK("set", "push-back", "status=building")
	if out := p.pmoOK("show", "push-back"); strings.Contains(out, "proof:") {
		t.Errorf("reopened work is not proven:\n%s", out)
	}
	p.add("doc", "A doc", "--path", "a.md")
	if r := p.pmo("set", "a-doc", "proof=x"); r.code != 1 || !strings.Contains(r.err, "takes no proof") {
		t.Errorf("proof on a doc: exit %d %q", r.code, r.err)
	}
}
