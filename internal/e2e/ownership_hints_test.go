package e2e

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestOnlyAwayOwnersKeepTheirAssignmentsVisible(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add checkpoint Draft --id draft --status archived
add checkpoint Dropped --id dropped --status not-planned
add checkpoint Live --id live --status agreed
add checkpoint Paused --id paused --status on-hold
add checkpoint Accepted --id accepted --status verified
add module Editor --id editor --path editor
add feature Export --id export --in editor
add task "Round trip" --id round-trip --in export --status on-hold
add task "New stage" --id moved --in export
add feature Import --id import
add task "Override" --id override --in import --proof checked
add task Mixed --id mixed
add task "Still placed" --id waiting
add task "Already done" --id done --status verified --proof checked
add feature "Old feature" --id old --status verified --proof checked
add task "Later child" --id later --in old
add task Loose --id loose
plan export mixed done --in draft
link dropped delivers export
plan override --in dropped
plan moved import --in live
link live delivers mixed
plan waiting --in paused
plan old --in accepted
`, "batch")
	p.commitAt(day(1))
	checkAwayAssignments(t, p)
	wantLines(t, p.pmoOK(append(unplannedList, "--titles")...), "loose  Loose")
	wantAll(t, p.pmoOK("list", "--from", "draft", "--follow", "owns", "--depth", "1", "--select", "owner_via"), "round-trip", "owner_via=export")
	wantAll(t, p.pmoOK("show", "override"), "owner=dropped", "proof:    checked")
	wantAll(t, p.pmoOK("check", "override"), "override  ready", "reminder", "(dropped)")
	if got := p.pmoOK("check", "--json"); got != "[]\n" || p.git("status", "--porcelain") != "" {
		t.Fatalf("a reminder broke a check or changed the project: %s", got)
	}
}

func checkAwayAssignments(t *testing.T, p *project) {
	t.Helper()
	const reason = "open work assigned only to archived or dropped checkpoints"
	wantAll(t, p.reminders(), reason+" (3)", "override (dropped)", "round-trip (draft, dropped)")
	var reminders []struct {
		Text   string
		Others map[string][]string
	}
	raw := p.pmoOK("check", "--reminders", "--json")
	if err := json.Unmarshal([]byte(raw), &reminders); err != nil || len(reminders) != 1 || reminders[0].Text != reason {
		t.Fatalf("%v: %s", err, raw)
	}
	others := reminders[0].Others
	if len(others) != 3 || !slices.Equal(others["export"], []string{"draft", "dropped"}) ||
		!slices.Equal(others["round-trip"], others["export"]) || !slices.Equal(others["override"], []string{"dropped"}) {
		t.Fatal(raw)
	}
	text := p.pmoOK("summary", "--in", "editor", "--no-ids")
	wantAll(t, text, reason+" (2)", "Round trip", "Export")
	if strings.Contains(text, "round-trip") || strings.Contains(text, "Override") {
		t.Fatal(text)
	}
	wantAll(t, p.pmoOK("summary", "--in", "editor", "--json"), `"away_only":[{"id":"export"`, `"id":"round-trip"`)
}

func TestOnlyAwayOwnersWarnOnTheFinalPlacement(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	p.pmoInOK(`
add checkpoint Draft --id draft
add feature Export --id export
add task "Round trip" --id round-trip --in export
plan export --in draft
`, "batch")
	const warning = "only archived or dropped checkpoints"
	archive := "set draft status=archived\nrename round-trip retest --forget\n"
	for _, r := range []result{p.pmoIn(archive, "batch", "--dry-run"), p.pmoIn(archive, "batch")} {
		hint := ownershipHint(t, r, "round-trip", "unplanned item")
		wantAll(t, hint, "2 open items", warning, "export", "retest", "pmo check --reminders")
	}
	ownershipHint(t, p.pmo("set", "draft", "status=archived"), warning)
	p.pmoOK("set", "draft", "status=agreed")
	if got := p.reminders(); got != "" {
		t.Fatal(got)
	}
	ownershipHint(t, p.pmoIn("add checkpoint New\nset draft status=not-planned\nplan export --in new\n", "batch"), warning)
	loose := ownershipHint(t, p.pmo("add", "task", "Loose", "--in", "draft"), "schedule it there", "--in draft")
	wantAll(t, loose, "unplanned item", "pmo plan loose --in <checkpoint>")
	hint := ownershipHint(t, p.pmo("plan", "retest", "--in", "draft"), "unplanned item")
	wantAll(t, hint, "1 open item", warning, "retest")
	p.pmoOK("unlink", "draft", "delivers", "retest")
	if got := p.pmoOK("summary", "--json"); strings.Contains(got, "away_only") || p.reminders() != "" {
		t.Fatal(got)
	}
	hint = ownershipHint(t, p.pmo("set", "new", "status=archived"))
	wantAll(t, hint, "2 open items", warning)
}

func TestRemovingCheckpointWarnsAboutNewlyUnplannedWork(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	p.pmoInOK(`
add checkpoint Draft
add checkpoint Later
add feature Export
add task "Round trip" --id round-trip --in export
add task Kept
plan export kept --in draft
link later delivers kept
`, "batch")
	hint := ownershipHint(t, p.pmo("rm", "draft", "--unlink"), "kept")
	wantAll(t, hint, "2 unplanned items", "export", "round-trip")
}

func TestAwayOwnerReminderTracksReopeningAndTheLastLiveLink(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	p.pmoInOK(`
add checkpoint Old --status archived
add checkpoint New
add task Hidden --status not-planned
plan hidden --in old
`, "batch")
	const warning = "only archived or dropped checkpoints"
	hint := ownershipHint(t, p.pmo("set", "hidden", "status=agreed"))
	wantAll(t, hint, "hidden", warning)
	ownershipHint(t, p.pmo("link", "new", "delivers", "hidden"), warning)
	if got := p.reminders(); got != "" {
		t.Fatal(got)
	}
	hint = ownershipHint(t, p.pmo("unlink", "new", "delivers", "hidden"), "unplanned item")
	wantAll(t, hint, "hidden", warning)
	p.pmoOK("set", "hidden", "status=archived")
	if got := p.reminders(); got != "" {
		t.Fatal(got)
	}
}

func TestOwnershipHintOnLostCoverage(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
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
	p := newProject(t).inProcess()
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
	p := newProject(t).inProcess()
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
