package e2e

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMergeItems(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoOK("add", "checkpoint", "CP1", "--id", "cp1")
	p.pmoOK("add", "checkpoint", "CP2", "--id", "cp2")
	p.pmoInOK("Original body.", "add", "feature", "Keep", "--id", "keep", "--tag", "core", "--body", "-")
	p.pmoInOK("Merged body referencing [[keep]].", "add", "feature", "Drop", "--id", "drop", "--tag", "extra", "--tag", "core", "--body", "-")
	p.pmoOK("add", "task", "Child task", "--id", "child-task", "--in", "drop")
	p.pmoOK("add", "feature", "Sub feature", "--id", "sub-feature", "--in", "keep")
	p.pmoInOK("Read [[drop]].", "add", "doc", "Notes", "--id", "notes", "--path", "NOTES.md", "--body", "-")
	p.write("a.txt", "a\n")
	p.write("b.txt", "b\n")
	p.pmoOK("attach", "keep", "a.txt")
	p.pmoOK("attach", "drop", "b.txt")
	p.pmoOK("link", "cp1", "delivers", "drop")
	p.pmoOK("link", "cp2", "delivers", "drop")
	p.pmoOK("link", "cp2", "delivers", "keep")
	p.pmoOK("link", "drop", "relates", "notes")
	p.pmoOK("plan", "drop", "--in", "cp1", "--first")

	out := p.pmoOK("merge", "drop", "--into", "keep")
	if out != "merged drop into keep  Keep\n" {
		t.Fatalf("merge output: %q", out)
	}
	// drop is now a former ID of keep, and check/render stay clean.
	shown := p.pmoOK("show", "keep")
	for _, want := range []string{"was:      drop", "tags:     core extra", "files:    a.txt, b.txt", "Original body.\n\nMerged body referencing [[keep]].", "child-task", "cp1", "notes"} {
		if !strings.Contains(shown, want) {
			t.Errorf("show keep missing %q:\n%s", want, shown)
		}
	}
	if showOld := p.pmoOK("show", "drop"); !strings.Contains(showOld, "keep  1  feature") {
		t.Errorf("show drop should resolve to keep:\n%s", showOld)
	}
	if notes := p.read("NOTES.md"); !strings.Contains(notes, "[Keep](FEATURES.md#keep)") && !strings.Contains(notes, "Keep (`keep`)") {
		t.Errorf("NOTES.md did not rewrite ref:\n%s", notes)
	}
	if chk := p.pmoOK("check"); chk != "" {
		t.Errorf("check after merge: %s", chk)
	}
	p.pmoOK("render", "--check")
	assertMergeRefusals(t, p)
	testMergeInBatchJSON(t, p)
}

func assertMergeRefusals(t *testing.T, p *project) {
	t.Helper()
	if r := p.pmo("merge", "keep"); r.code != 2 || !strings.Contains(r.err, "--into") {
		t.Errorf("missing --into: exit %d %q", r.code, r.err)
	}
	if r := p.pmo("merge", "keep", "--into", "keep"); r.code != 1 || !strings.Contains(r.err, "itself") {
		t.Errorf("self-merge: exit %d %q", r.code, r.err)
	}
	if r := p.pmo("merge", "keep", "--into", "sub-feature"); r.code != 1 || !strings.Contains(r.err, "sits under it") {
		t.Errorf("ancestor into descendant: exit %d %q", r.code, r.err)
	}
	// Incompatible link from checkpoint -> feature must be refused cleanly by preset rules.
	p.pmoOK("add", "feature", "Peer", "--id", "peer")
	if r := p.pmo("merge", "cp1", "--into", "peer"); r.code != 1 || !strings.Contains(r.err, "delivers links") {
		t.Errorf("incompatible link: exit %d %q", r.code, r.err)
	}
}

func testMergeInBatchJSON(t *testing.T, p *project) {
	t.Helper()
	p.pmoOK("add", "task", "Extra", "--id", "extra")
	out := p.pmoInOK2("merge extra --into child-task\n", "batch", "--json")
	var lines []string
	if err := json.Unmarshal([]byte(out), &lines); err != nil || len(lines) != 1 || lines[0] != "merged extra into child-task  Child task" {
		t.Errorf("batch merge json = %q err=%v", out, err)
	}
}
