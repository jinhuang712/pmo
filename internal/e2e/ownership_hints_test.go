package e2e

import (
	"strings"
	"testing"
)

func TestOwnershipHintOnLostCoverage(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add checkpoint "Ship parent" --id ship-parent
add checkpoint "Ship detail" --id ship-detail
add feature "Parent" --id parent-feature
add feature "Child" --id child-feature --in parent-feature
add task "Detail" --id detail-task --in child-feature
add task "Already loose" --id already-loose
plan parent-feature --in ship-parent
plan detail-task --in ship-detail
`, "batch")

	// Removing a direct delivery still leaves the task covered through its parent.
	ownershipHint(t, p.pmo("unlink", "ship-detail", "delivers", "detail-task"), "unplanned item")
	// The move now loses inherited coverage for both the child and its task.
	hint := ownershipHint(t, p.pmo("move", "child-feature", "--root"), "already-loose")
	wantAll(t, hint, "2 unplanned items", "child-feature", "detail-task", "pmo plan")

	p.pmoOK("move", "child-feature", "--in", "parent-feature")
	ownershipHint(t, p.pmoIn(`
move child-feature --root
plan child-feature --in ship-detail
`, "batch"), "unplanned item")

	// Removing a delivery from a root task makes it unplanned. Repeating the unlink changes nothing.
	p.pmoOK("plan", "already-loose", "--in", "ship-detail")
	hint = ownershipHint(t, p.pmo("unlink", "ship-detail", "delivers", "already-loose"))
	wantAll(t, hint, "unplanned item", "already-loose", "pmo plan")
	ownershipHint(t, p.pmo("unlink", "ship-detail", "delivers", "already-loose"), "unplanned item")
}

func TestOwnershipHintCountsUnplannedBatchItems(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add checkpoint "Ship work" --id ship-work
add task "Existing" --id existing-loose
`, "batch")
	hint := ownershipHint(t, p.pmoIn(`
add task "Loose alpha" --id loose-alpha
add task "Closed" --id closed-task --status verified --proof TestClosed
add task "Loose beta" --id loose-beta
add feature "Scheduled" --id scheduled-feature
add task "Inherited" --id inherited-task --in scheduled-feature
add bug "Loose gamma" --id loose-gamma
plan scheduled-feature --in ship-work
`, "batch", "--json"), "existing-loose", "closed-task", "scheduled-feature", "inherited-task")
	wantAll(t, hint, "3 unplanned items", "loose-alpha", "loose-beta", "loose-gamma", "pmo plan")
}

func TestOwnershipHintOnSecondDirectAssignment(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add checkpoint "Ship feature" --id ship-feature
add checkpoint "Ship detail" --id ship-detail
add feature "Feature" --id parent-feature
add task "Detail" --id detail-task --in parent-feature
plan parent-feature --in ship-feature
`, "batch")

	// A direct assignment wins over a different inherited assignment without creating an overlap.
	ownershipHint(t, p.pmo("link", "ship-detail", "delivers", "detail-task"), "multiple checkpoints")
	ownershipHint(t, p.pmoIn(`
link ship-feature delivers detail-task
plan detail-task --in ship-detail
`, "batch"), "multiple checkpoints")

	t.Run("forward link", func(t *testing.T) {
		hint := ownershipHint(t, p.pmo("link", "ship-feature", "delivers", "detail-task"))
		wantAll(t, hint, "multiple checkpoints", "detail-task", "ship-feature", "ship-detail", "pmo plan")
	})
	ownershipHint(t, p.pmo("link", "ship-feature", "delivers", "detail-task"), "multiple checkpoints")
	p.pmoOK("unlink", "ship-feature", "delivers", "detail-task")
	t.Run("inverse link in batch", func(t *testing.T) {
		hint := ownershipHint(t, p.pmoIn("link detail-task delivered-by ship-feature\n", "batch"))
		wantAll(t, hint, "multiple checkpoints", "detail-task", "ship-feature", "ship-detail", "pmo plan")
	})
}

func TestOwnershipHintUsesFinalNamesAndOnlyNewConflicts(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add checkpoint First
add checkpoint Later
add checkpoint Old --status archived
add task Shared
add task Spare
plan shared --in first
`, "batch")
	ownershipHint(t, p.pmo("link", "old", "delivers", "shared"), "multiple checkpoints")
	preview := `
link shared delivered-by later
rename shared renamed --forget
rename spare unrelated --forget
add task Extra
rename extra remaining --forget
`
	hint := ownershipHint(t, p.pmoIn(preview, "batch", "--dry-run"), "old,", "shared", "unrelated", "extra")
	wantAll(t, hint, "multiple checkpoints", "renamed", "first", "later", "unplanned item", "remaining")
	if got := p.pmoOK("list", "--kind", "task", "--titles"); !strings.Contains(got, "shared  Shared") || strings.Contains(got, "remaining") {
		t.Fatalf("preview wrote changes: %s", got)
	}
	ownershipHint(t, p.pmoIn(preview, "batch"), "unrelated", "extra")
	ownershipHint(t, p.pmoIn("rename first earlier --forget\nadd task Another\n", "batch"), "multiple checkpoints", "unrelated", "remaining")
}

func ownershipHint(t *testing.T, r result, absent ...string) string {
	t.Helper()
	if r.code != 0 {
		t.Fatalf("command failed with exit %d\nstdout: %s\nstderr: %s", r.code, r.out, r.err)
	}
	if strings.Contains(r.out, "pmo: hint:") || strings.Contains(r.out, "pmo plan") {
		t.Errorf("unexpected hint on stdout: %q", r.out)
	}
	if count := strings.Count(r.err, "pmo: hint:"); count > 2 {
		t.Errorf("got %d hint lines, want at most two:\n%s", count, r.err)
	}
	for _, unwanted := range absent {
		if strings.Contains(r.err, unwanted) {
			t.Errorf("unexpected %q in stderr: %q", unwanted, r.err)
		}
	}
	return r.err
}
