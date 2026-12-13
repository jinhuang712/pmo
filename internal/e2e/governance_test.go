package e2e

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMultiCheckpointDeliveryReminder(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add module "App" --id app --path docs/app
add module "Web" --id web --path docs/web
add checkpoint "App 1" --id app-1 --in app --status verified
add checkpoint "App 2" --id app-2 --in app --status building
add checkpoint "App 3" --id app-3 --in app --status not-planned
add checkpoint "Web 1" --id web-1 --in web --status building
add feature "Shared widget" --id widget --in app --status verified --proof TestWidget
add feature "Cross module" --id cross --in app --status building
link app-1 delivers widget
link app-2 delivers widget
link app-1 delivers cross
link web-1 delivers cross
link app-3 delivers cross
`, "batch")

	rem := p.reminders()
	if !strings.Contains(rem, "delivered by more than one checkpoint (2): widget (app-1, app-2), cross (app-1, web-1)") {
		t.Fatalf("expected the reminder for widget in one module and cross in two, got:\n%s", rem)
	}
	// a checkpoint that was put away delivers nothing
	p.pmoOK("unlink", "web-1", "delivers", "cross")
	if rem := p.reminders(); !strings.Contains(rem, "delivered by more than one checkpoint (1): widget (app-1, app-2)") {
		t.Fatalf("a not-planned checkpoint must not count, got:\n%s", rem)
	}
	// it reminds and never refuses: a link made by hand stays
	p.pmoOK("link", "web-1", "delivers", "cross")
	p.pmoOK("plan", "widget", "--in", "app-2")
	p.pmoOK("plan", "cross", "--in", "web-1")
	if remAfter := p.reminders(); strings.Contains(remAfter, "more than one checkpoint") {
		t.Fatalf("pmo plan should leave one checkpoint for each item, got:\n%s", remAfter)
	}
	p.wantWork("app-1", "")
	p.wantWork("app-3", "")
	p.wantWork("web-1", "cross")
}

func TestRegressedEvalClarity(t *testing.T) {
	t.Parallel()
	checkRegressedSnapshotAndReopen(t)
	checkRegressedLegacyGitHistory(t)
}

func checkRegressedSnapshotAndReopen(t *testing.T) {
	t.Helper()
	p := newProject(t)
	if !packedRun() {
		p.pmoOK("upgrade")
	}
	p.pmoInOK(`
add objective "Fast" --id obj-fast
add eval "Speed" --id speed --in obj-fast --class threshold --target "50 ms" --value "18 ms" --result met --proof bench-1
add checkpoint "Ship 1" --id ship-1
add feature "Core" --id core --status verified --proof TestCore
link ship-1 delivers core
link ship-1 must-pass speed
`, "batch")
	p.pmoOK("set", "ship-1", "status=verified", "proof=release-1")
	if show := p.pmoOK("show", "ship-1"); !strings.Contains(show, "must-pass  speed") || !strings.Contains(show, "result=met") {
		t.Fatalf("closing checkpoint in v2 did not snapshot satisfied eval:\n%s", show)
	}
	p.pmoOK("set", "speed", "value=98 ms", "result=missed", "proof=bench-2")
	rem := p.reminders()
	if !strings.Contains(rem, "an eval that must pass regressed after verification (1): ship-1") {
		t.Fatalf("expected regressed eval reminder, got:\n%s", rem)
	}
	if strings.Contains(rem, "verified while an eval that must pass has not") {
		t.Fatalf("regressed eval must not appear as unmet at closure:\n%s", rem)
	}
	// Reopening clears the eval snapshot; re-verifying while missed reports unmet at closure.
	p.pmoOK("set", "ship-1", "status=building")
	if show := p.pmoOK("show", "ship-1"); strings.Contains(show, "result=met") {
		t.Fatalf("reopening checkpoint did not clear eval link snapshot:\n%s", show)
	}
	p.pmoOK("set", "ship-1", "status=verified", "proof=release-2")
	remRe := p.reminders()
	if !strings.Contains(remRe, "verified while an eval that must pass has not (1): ship-1") || strings.Contains(remRe, "regressed after verification") {
		t.Fatalf("re-closed while missed should warn unmet at closure, got:\n%s", remRe)
	}
	// Reopening via a side status (verified -> archived -> building) also clears the snapshot.
	p.pmoOK("set", "speed", "value=18 ms", "result=met", "proof=bench-3")
	p.pmoOK("set", "ship-1", "status=verified", "proof=release-3")
	p.pmoOK("set", "ship-1", "status=archived")
	p.pmoOK("set", "ship-1", "status=building")
	if show := p.pmoOK("show", "ship-1"); strings.Contains(show, "result=met") {
		t.Fatalf("reopening via side status did not clear eval link snapshot:\n%s", show)
	}
}

func checkRegressedLegacyGitHistory(t *testing.T) {
	t.Helper()
	p := newProject(t)
	p.pmoInOK(`
add objective "Fast" --id obj-fast
add eval "Speed" --id speed --in obj-fast --class threshold --target "50 ms" --value "18 ms" --result met --proof bench-1
add checkpoint "Ship 1" --id ship-1
add feature "Core" --id core --status verified --proof TestCore
link ship-1 delivers core
link ship-1 must-pass speed
set ship-1 status=verified proof=release-1
`, "batch")
	if packedRun() {
		p.pmoOK("link", "ship-1", "must-pass", "speed", "result=")
	}
	p.git("add", "-A")
	commitEnv := []string{"GIT_AUTHOR_DATE=2026-01-01T10:00:00Z", "GIT_COMMITTER_DATE=2026-01-01T10:00:00Z"}
	if r := runEnv(p.dir, commitEnv, "git", "commit", "-q", "-m", "ship verified"); r.code != 0 {
		t.Fatalf("git commit 1 failed: %s", r.err)
	}
	p.pmoOK("set", "speed", "value=98 ms", "result=missed", "proof=bench-2")
	p.git("add", "-A")
	laterEnv := []string{"GIT_AUTHOR_DATE=2026-02-01T10:00:00Z", "GIT_COMMITTER_DATE=2026-02-01T10:00:00Z"}
	if r := runEnv(p.dir, laterEnv, "git", "commit", "-q", "-m", "speed regressed"); r.code != 0 {
		t.Fatalf("git commit 2 failed: %s", r.err)
	}
	rem := p.reminders()
	if !strings.Contains(rem, "an eval that must pass regressed after verification (1): ship-1") {
		t.Fatalf("legacy git history regression not detected:\n%s", rem)
	}
	if strings.Contains(rem, "verified while an eval that must pass has not") {
		t.Fatalf("legacy regression misclassified as unmet at closure:\n%s", rem)
	}
}

func TestTagsInventoryAuditRenameAndReminder(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add module "App" --id app --path docs/app
add feature "Group" --id grp --in app
add feature "Format A" --id fmt-a --in grp --tag file-form,cp1,doc
add feature "Format B" --id fmt-b --in grp --tag file-format,cp2 --status verified --proof TestB
add bug "Crash" --id crash-1 --in app --tag bug,file-form
add issue "No tags" --id no-tags
`, "batch")

	checkTagsInventoryAndAudit(t, p)
	checkTagRenameMergeAndReminder(t, p)
}

func checkTagsInventoryAndAudit(t *testing.T, p *project) {
	t.Helper()
	out := p.pmoOK("tags")
	wantAll(t, out,
		"file-form", "(bug:1, feature:1)",
		"file-format", "[near: file-form]",
		"bug", "[matches kind]",
		"doc", "[matches kind]",
		"6 tags (5 single-use, 1 near pair, 2 built-in overlaps); 1 open work item untagged",
	)
	if strings.Contains(out, "[near: cp2]") || strings.Contains(out, "[near: cp1]") {
		t.Fatalf("numbered sibling tags should not be marked near:\n%s", out)
	}
	auditOut := p.pmoOK("tags", "--audit", "--open")
	if strings.Contains(auditOut, "file-format") || !strings.Contains(auditOut, "bug") {
		t.Fatalf("tags --audit --open unexpected:\n%s", auditOut)
	}
	var inv struct {
		Tags  []struct{ Tag string } `json:"tags"`
		Audit struct {
			Distinct     int `json:"distinct"`
			SingleUse    int `json:"single_use"`
			NearPairs    int `json:"near_pairs"`
			OverlapCount int `json:"overlap_count"`
			UntaggedOpen int `json:"untagged_open"`
		} `json:"audit"`
	}
	if err := json.Unmarshal([]byte(p.pmoOK("tags", "--json")), &inv); err != nil {
		t.Fatal(err)
	}
	if inv.Audit.Distinct != 6 || inv.Audit.NearPairs != 1 || inv.Audit.OverlapCount != 2 || inv.Audit.UntaggedOpen != 1 {
		t.Fatalf("tags --json audit unexpected: %+v", inv.Audit)
	}
	// Same-item redundancy triggers check reminder only on crash-1 (bug tagged bug), not fmt-a (feature tagged doc).
	rem := p.reminders()
	if !strings.Contains(rem, "tag duplicates the item's own field value (1): crash-1") || strings.Contains(rem, "fmt-a") {
		t.Fatalf("redundant tag reminder unexpected:\n%s", rem)
	}
}

func checkTagRenameMergeAndReminder(t *testing.T, p *project) {
	t.Helper()
	ren := p.pmoOK("tag", "--rename", "bug", "stability")
	wantLines(t, ren, "crash-1  file-form stability")
	merged := p.pmoOK("tag", "--into", "file-format", "file-form")
	wantAll(t, merged, "crash-1  file-format stability", "fmt-a  cp1 doc file-format")
	if rem := p.reminders(); strings.Contains(rem, "duplicates the item's own field value") {
		t.Fatalf("renaming overlapping tag should clear reminder, got:\n%s", rem)
	}
	var res struct {
		From  []string `json:"from"`
		To    string   `json:"to"`
		Items []struct {
			ID   string   `json:"id"`
			Tags []string `json:"tags"`
		} `json:"items"`
	}
	batchOut := p.pmoInOK2("tag --into milestone cp1 cp2\n", "batch", "--json")
	var batchArr []json.RawMessage
	if err := json.Unmarshal([]byte(batchOut), &batchArr); err != nil || len(batchArr) != 1 {
		t.Fatalf("batch tag --into json: %q err=%v", batchOut, err)
	}
	if raw := p.pmoOK("tag", "--into", "cp", "milestone", "--json"); json.Unmarshal([]byte(raw), &res) != nil || res.To != "cp" || len(res.Items) != 2 {
		t.Fatalf("tag --into --json unexpected: %q err", raw)
	}
	if r := p.pmo("tag", "--rename", "--into", "cp", "stability"); r.code != 2 {
		t.Fatalf("conflicting --rename and --into must fail usage, got %+v", r)
	}
}
