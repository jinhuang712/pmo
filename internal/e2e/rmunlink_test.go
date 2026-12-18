package e2e

import (
	"strings"
	"testing"
)

func TestRemoveWithUnlink(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	p.pmoOK("add", "checkpoint", "CP", "--id", "cp")
	p.pmoOK("add", "feature", "Keep", "--id", "keep")
	p.pmoOK("add", "issue", "Gone", "--id", "gone")
	p.pmoInOK("Mentions [[gone]].", "add", "issue", "Citer", "--id", "citer", "--body", "-")
	p.pmoOK("add", "issue", "Parent", "--id", "parent")
	p.pmoOK("add", "task", "Sub", "--id", "sub", "--in", "parent")
	p.pmoOK("link", "cp", "delivers", "gone")
	p.pmoOK("link", "keep", "relates", "gone")
	p.pmoOK("link", "gone", "blocks", "keep")

	p.pmoOK("link", "keep", "relates", "parent")
	if r := p.pmo("rm", "parent"); r.code != 1 || !failedOnly(r.out, "parent is still in use") ||
		!strings.Contains(r.err, "child  sub") || !strings.Contains(r.err, "linked from  keep") {
		t.Errorf("cause and removal details: %+v", r)
	}

	// Plain rm refuses while links exist; --unlink still refuses while a body cites [[gone]] or children exist.
	if r := p.pmo("rm", "gone"); r.code != 1 || !strings.Contains(r.err, "linked from") {
		t.Errorf("plain rm: exit %d %q", r.code, r.err)
	}
	if r := p.pmo("rm", "--unlink", "gone"); r.code != 1 || !strings.Contains(r.err, "referred to by") || strings.Contains(r.err, "linked from") {
		t.Errorf("unlink while cited: exit %d %q", r.code, r.err)
	}
	if r := p.pmo("rm", "--unlink", "parent"); r.code != 1 || !failedOnly(r.out, "parent is still in use") || !strings.Contains(r.err, "child  sub") {
		t.Errorf("unlink with child: exit %d %q", r.code, r.err)
	}
	if r := p.pmo("rm", "--force", "--unlink", "keep"); r.code != 2 || !strings.Contains(r.err, "contradict") {
		t.Errorf("--force --unlink: exit %d %q", r.code, r.err)
	}

	// Clearing the body reference lets rm --unlink delete gone cleanly with zero broken links in check.
	p.pmoInOK("", "set", "citer", "--body", "-")
	if out := p.pmoOK("rm", "--unlink", "gone"); out != "removed gone  Gone\n" {
		t.Fatalf("rm --unlink output: %q", out)
	}
	if got := p.pmoOK("show", "cp"); strings.Contains(got, "gone") {
		t.Errorf("cp still links to gone:\n%s", got)
	}
	if got := p.pmoOK("show", "keep"); strings.Contains(got, "gone") {
		t.Errorf("keep still links to gone:\n%s", got)
	}
	if chk := p.pmoOK("check"); chk != "" {
		t.Errorf("check reported problems:\n%s", chk)
	}
	// Works inside batch too.
	p.pmoOK("link", "cp", "delivers", "citer")
	p.pmoInOK("rm --unlink citer\n", "batch")
}
