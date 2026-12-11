package e2e

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestContextualCLIHints(t *testing.T) {
	t.Parallel()
	checkReadHints(t)
	checkTransitionAndBatchHints(t)
	checkRuleDocAndVerifiedAddHints(t)
	checkEvalGateHaltAndReopenHints(t)
	checkQuietSuppression(t)
}

func checkReadHints(t *testing.T) {
	t.Helper()
	p := newProject(t)
	p.add("checkpoint", "Ship 1", "--id", "ship-1")

	sumClean := p.pmo("summary")
	if sumClean.code != 0 || !strings.Contains(sumClean.err, "pmo: hint:") || !strings.Contains(sumClean.err, "pmo add issue") {
		t.Fatalf("clean summary hint = %q", sumClean.err)
	}
	p.pmoOK("add", "feature", "Loose feature", "--id", "loose-feat", "--note", "needs check")

	sumUnp := p.pmo("summary")
	if !strings.Contains(sumUnp.err, "1 unplanned open") || !strings.Contains(sumUnp.err, "pmo list --unplanned --open") {
		t.Errorf("summary unplanned hint = %q", sumUnp.err)
	}
	if ib := p.pmo("inbox"); !strings.Contains(ib.err, "pmo: hint:") || !strings.Contains(ib.err, "note=") {
		t.Errorf("inbox hint = %q", ib.err)
	}
	for _, cmd := range [][]string{{"list"}, {"tree"}, {"board"}, {"show", "loose-feat"}, {"find", "Loose"}} {
		r := p.pmo(cmd...)
		if r.code != 0 || !strings.Contains(r.err, "pmo: hint: talk to the user in plain language") || !strings.Contains(r.err, "CLI commands or project.pmo") {
			t.Errorf("%v hint missing: code=%d err=%q", cmd, r.code, r.err)
		}
	}
	if emptyFind := p.pmo("find", "no-such-match-xyz"); emptyFind.code != 0 || emptyFind.err != "" {
		t.Errorf("empty find emitted unexpected hint: %+v", emptyFind)
	}
}

func checkTransitionAndBatchHints(t *testing.T) {
	t.Helper()
	p := newProject(t)
	p.add("checkpoint", "Ship 1", "--id", "ship-1")

	addR := p.pmo("add", "feature", "Alpha", "--id", "alpha")
	if !strings.Contains(addR.err, "pmo plan alpha --in <checkpoint>") {
		t.Errorf("add hint missing: %q", addR.err)
	}
	claimR := p.pmo("set", "alpha", "status=claimed")
	if !strings.Contains(claimR.err, "status=verified") || !strings.Contains(claimR.err, "pmo add issue") {
		t.Errorf("claimed hint missing: %q", claimR.err)
	}
	noProofR := p.pmo("set", "alpha", "status=verified")
	if !strings.Contains(noProofR.err, "attach proof") {
		t.Errorf("verified-without-proof hint missing: %q", noProofR.err)
	}
	withProofR := p.pmo("set", "alpha", "status=verified", "proof=TestAlpha")
	if !strings.Contains(withProofR.err, `pmo add issue "<title>"`) {
		t.Errorf("verified-with-proof capture hint missing: %q", withProofR.err)
	}

	// JSON stdout stays valid JSON even with hints on stderr.
	jsonR := p.pmo("list", "--json")
	var rows []map[string]any
	if err := json.Unmarshal([]byte(jsonR.out), &rows); err != nil || len(rows) == 0 {
		t.Fatalf("list --json broken by hints: err=%v out=%q", err, jsonR.out)
	}
	if !strings.Contains(jsonR.err, "pmo: hint:") {
		t.Errorf("list --json lost stderr hint: %q", jsonR.err)
	}

	// Batch deduplicates to <= 2 hints and suppresses plan hint when planned in the same batch.
	batchIn := strings.Join([]string{
		`add feature "Beta" --id beta`,
		`plan beta --in ship-1`,
		`add feature "Gamma" --id gamma`,
		`set beta status=claimed`,
		`set gamma status=claimed`,
		`set beta status=verified proof=TestBeta`,
	}, "\n") + "\n"
	batchR := p.pmoIn(batchIn, "batch")
	if batchR.code != 0 {
		t.Fatalf("batch failed: %+v", batchR)
	}
	if got := strings.Count(batchR.err, "pmo: hint:"); got != 2 {
		t.Errorf("expected 2 deduplicated batch hints, got %d:\n%s", got, batchR.err)
	}
}

func checkRuleDocAndVerifiedAddHints(t *testing.T) {
	t.Helper()
	p := newProject(t)

	ruleR := p.pmo("add", "design", "No magic numbers", "--id", "no-magic")
	if ruleR.code != 0 || !strings.Contains(ruleR.err, "pmo add decision") || !strings.Contains(ruleR.err, "shapes no-magic") {
		t.Errorf("add design hint unexpected: %+v", ruleR)
	}
	p.pmoInOK("# Guide\n\nInitial guide text.\n", "add", "doc", "Guide", "--id", "guide", "--path", "GUIDE.md", "--body", "-")
	editR := p.pmo("edit", "guide", "--old", "Initial guide text.", "--new", "Updated guide text.")
	if editR.code != 0 || !strings.Contains(editR.err, "pmo add decision") || !strings.Contains(editR.err, "pmo add issue") {
		t.Errorf("doc edit hint unexpected: %+v", editR)
	}
	verAdd := p.pmo("add", "issue", "Quick fix", "--id", "quick-fix", "--status", "verified", "--proof", "TestQuick")
	if verAdd.code != 0 || !strings.Contains(verAdd.err, "pmo add decision") {
		t.Errorf("verified add hint unexpected: %+v", verAdd)
	}
}

func checkEvalGateHaltAndReopenHints(t *testing.T) {
	t.Helper()
	p := newProject(t)
	p.pmoInOK(`
add checkpoint "Ship 1" --id ship-1
add eval "Quality bar" --id qual-eval --target "all pass"
link ship-1 must-pass qual-eval
add feature "Feat A" --id feat-a --status verified --proof TestA
add feature "Feat B" --id feat-b --status building
add feature "Feat C" --id feat-c --status building
`, "batch")
	if r := p.pmo("set", "ship-1", "status=verified"); r.code != 0 || !strings.Contains(r.err, "1 must-pass eval(s) linked to ship-1") {
		t.Errorf("expected unmet eval hint on closing checkpoint, got %+v", r)
	}
	p.pmoOK("set", "qual-eval", "result=met", "proof=TestQual")
	if r := p.pmo("set", "ship-1", "status=verified"); r.code != 0 || strings.Contains(r.err, "must-pass eval(s)") {
		t.Errorf("unexpected eval hint once eval is met: %+v", r)
	}
	if r := p.pmo("set", "feat-b", "status=halted"); r.code != 0 || !strings.Contains(r.err, "halted item has no note") {
		t.Errorf("expected halted note hint, got %+v", r)
	}
	if r := p.pmo("set", "feat-c", "status=halted", "note=blocked on vendor"); r.code != 0 || strings.Contains(r.err, "halted item has no note") {
		t.Errorf("unexpected halted note hint when note is provided: %+v", r)
	}
	if r := p.pmo("set", "feat-a", "status=building"); r.code != 0 || !strings.Contains(r.err, "reopened verified item (old proof cleared)") {
		t.Errorf("expected reopened hint, got %+v", r)
	}
}

func checkQuietSuppression(t *testing.T) {
	t.Helper()
	p := newProject(t)
	p.add("checkpoint", "Ship 1", "--id", "ship-1")
	for _, args := range [][]string{
		{"--quiet", "summary"},
		{"-q", "list"},
		{"add", "--quiet", "feature", "Quiet feat", "--id", "quiet-feat"},
		{"--quiet", "set", "quiet-feat", "status=claimed"},
	} {
		if r := p.pmo(args...); r.code != 0 || r.err != "" {
			t.Errorf("%v stderr not quiet: %+v", args, r)
		}
	}
	if r := runEnv(p.dir, []string{"PMO_QUIET=1"}, pmoBin, "show", "quiet-feat"); r.code != 0 || r.err != "" {
		t.Errorf("PMO_QUIET=1 stderr not quiet: %+v", r)
	}
	if r := runEnv(p.dir, []string{"PMO_QUIET=true"}, pmoBin, "summary"); r.code != 0 || r.err != "" {
		t.Errorf("PMO_QUIET=true stderr not quiet: %+v", r)
	}
}
