package e2e

import (
	"strings"
	"testing"
)

func TestMeasureEvalSatisfiesMustPass(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	p.pmoOK("add", "feature", "Work", "--id", "work", "--status", "verified", "--proof", "TestWork")
	p.pmoOK("add", "checkpoint", "Ship", "--id", "ship")
	p.pmoOK("link", "ship", "delivers", "work")
	p.pmoOK("add", "eval", "Fix rate", "--id", "m1", "--class", "measure")
	p.pmoOK("add", "eval", "Latency", "--id", "e1", "--class", "threshold", "--target", "50ms")
	p.pmoOK("link", "ship", "must-pass", "m1")
	p.pmoOK("link", "ship", "must-pass", "e1")
	p.pmoOK("set", "e1", "value=30ms", "result=met", "proof=bench-1")

	// Without value and proof on measure m1, summary stays in testing and verified checkpoint warns.
	if sum := p.pmoOK("summary"); !strings.Contains(sum, "— testing,") {
		t.Fatalf("expected testing phase before measure recorded:\n%s", sum)
	}
	p.pmoOK("set", "m1", "value=92%")
	if sum := p.pmoOK("summary"); !strings.Contains(sum, "— testing,") {
		t.Fatalf("measure without proof must stay in testing:\n%s", sum)
	}

	// Recording both value and proof satisfies must-pass on measure without forcing target/result=met.
	p.pmoOK("set", "m1", "proof=run-123")
	if sum := p.pmoOK("summary"); !strings.Contains(sum, "— delivery,") {
		t.Fatalf("measure with value and proof should reach delivery:\n%s", sum)
	}
	p.pmoOK("set", "ship", "status=verified", "proof=release-check")
	if r := p.pmo("check"); r.code != 0 || strings.Contains(r.err, "eval that must pass") {
		t.Errorf("check should not remind for recorded measure: code=%d out=%q err=%q", r.code, r.out, r.err)
	}

	// An explicit result=missed still blocks even on a measure eval.
	p.pmoOK("set", "m1", "result=missed", "proof=run-124")
	if r := p.pmo("check"); r.code != 0 || !strings.Contains(r.err, "eval that must pass") {
		t.Errorf("missed measure must still remind: code=%d err=%q", r.code, r.err)
	}

	// Non-measure eval with value and proof still needs result=met.
	p.pmoOK("set", "m1", "result=", "proof=run-123")
	p.pmoOK("set", "e1", "result=")
	if r := p.pmo("check"); r.code != 0 || !strings.Contains(r.err, "eval that must pass") {
		t.Errorf("threshold eval without result=met must still remind: code=%d err=%q", r.code, r.err)
	}
}
