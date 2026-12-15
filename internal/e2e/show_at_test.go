package e2e

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/jinhuang712/pmo/internal/engine"
)

type showAtHandoffCase struct {
	name, closingBody, agreed, method string
}

func TestShowAtRecoversTheAgreedMethodAndClosingReport(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	const method = "Record the first action, elapsed time, and number of reads.\n"
	const partial = "Report: 3 reads.\n"
	const complete = "Report: opened the task first, took 8 seconds, and made 3 reads.\n"
	p.pmoInOK(method, "add", "task", "Measure the handoff", "--id", "handoff", "--status", "agreed", "--body", "-")
	p.add("taskset", "Review the handoff", "--id", "review", "--on", "task")
	p.commitAt(day(1))
	agreed := strings.TrimSpace(p.git("rev-parse", "HEAD"))

	for _, tc := range []showAtHandoffCase{
		{"method replaced by a partial report", partial, agreed, method},
		{"complete report appended", method + "\n" + complete, agreed, method},
		{"unrelated wording change", method + "\n" + complete, agreed, method},
	} {
		t.Run(tc.name, func(t *testing.T) {
			verifyShowAtHandoffCase(t, p, tc)
		})
	}

	shallow := &project{t: t, dir: t.TempDir()}
	p.git("clone", "-q", "--no-local", "--depth=1", p.dir, shallow.dir)
	if r := shallow.pmo("show", "handoff", "--at", agreed); r.code != 1 || !failedOnly(r.out, "git knows no commit") {
		t.Errorf("missing agreed snapshot: %+v", r)
	}
	if r := shallow.pmo("show", "handoff", "--at", "no-such-commit"); r.code != 1 || !failedOnly(r.out, "git knows no commit no-such-commit") {
		t.Errorf("invalid commit: %+v", r)
	}
}

func verifyShowAtHandoffCase(t *testing.T, p *project, tc showAtHandoffCase) {
	t.Helper()
	p.git("checkout", "-q", "--detach", tc.agreed)
	p.pmoInOK(tc.closingBody, "set", "handoff", "status=verified", "proof=Recorded handoff", "--body", "-")
	if tc.name == "unrelated wording change" {
		p.pmoOK("set", "handoff", "summary=Handoff exercise")
	}
	p.commitAt(day(2))
	p.pmoOK("set", "handoff", "title=Current task")
	p.pmoOK("set", "review", "on=feature")

	read := func(ref, at string) engine.Item {
		t.Helper()
		var item engine.Item
		got := p.pmoOK("show", ref, "--at", at, "--json", "--whole")
		if err := json.Unmarshal([]byte(got), &item); err != nil {
			t.Fatalf("show %s: %v\n%s", at, err, got)
		}
		if item.Facts == nil || item.Changed != nil || item.StageSince != nil ||
			item.Context == nil || len(item.Context.Checks) != 1 || item.Context.Checks[0].ID != "review" {
			t.Errorf("show %s mixed snapshot and working tree facts or context: %s", at, got)
		}
		return item
	}
	before := read("Measure the handoff", tc.agreed)
	if before.Status != "agreed" || strings.TrimSpace(before.Body) != strings.TrimSpace(tc.method) || before.Proof != "" {
		t.Errorf("agreed snapshot: status=%q proof=%q body=%q", before.Status, before.Proof, before.Body)
	}
	after := read("handoff", "HEAD")
	if after.Status != "verified" || after.Title != before.Title || after.Proof != "Recorded handoff" ||
		strings.TrimSpace(after.Body) != strings.TrimSpace(tc.closingBody) {
		t.Errorf("closing snapshot: status=%q proof=%q title=%q body=%q", after.Status, after.Proof, after.Title, after.Body)
	}
	if tc.name == "unrelated wording change" && after.Summary != "Handoff exercise" {
		t.Errorf("closing summary: %q", after.Summary)
	}
	r := p.pmo("show", "handoff", "Measure the handoff", "review", "--at", tc.agreed, "--json")
	var many []engine.Item
	if r.code != 0 || json.Unmarshal([]byte(r.out), &many) != nil || len(many) != 2 ||
		many[0].ID != "handoff" || many[1].ID != "review" || !strings.Contains(r.err, "is the title of") {
		t.Errorf("historical references: %+v", r)
	}
	p.git("reset", "--hard", "HEAD")
}

func TestShowAtNeedsGit(t *testing.T) {
	t.Parallel()
	p := &project{t: t, dir: t.TempDir()}
	p.pmoOK("init")
	if packedRun() {
		p.pmoOK("upgrade")
	}
	p.add("task", "Handoff")
	if r := p.pmo("show", "handoff", "--at", "HEAD"); r.code != 1 || !failedOnly(r.out, "not in a git repository") {
		t.Errorf("outside git: %+v", r)
	}
}
