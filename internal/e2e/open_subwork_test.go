package e2e

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

type openSubworkRow struct {
	ID              string
	Title           string
	Status          string
	Parent          string
	ParentTitle     string `json:"parent_title"`
	Checkpoint      string
	CheckpointTitle string `json:"checkpoint_title"`
}

func unusualPlacements(t *testing.T) *project {
	t.Helper()
	p := newProject(t)
	p.pmoInOK(`
add checkpoint "First" --status agreed
add checkpoint "Retest" --status agreed
add feature "Export" --id parent-work --status archived
add task "Prepare" --in parent-work --status verified --proof checked
add task "Try again" --in prepare --status building
add task "Own plan" --in parent-work
add decision "Scheme" --id rule
add objective "Reach" --id target
add taskset "Checks" --id suite
add milestone "Review" --id sign
add eval "Quality" --id measure --result met --value ok --proof checked
add task "Detail" --in rule
add task "Explain" --in target
add task "Audit" --in suite
add task "Notify" --in sign
add task "Measure again" --in measure
plan parent-work rule target suite sign measure --in first
plan own-plan --in retest
`, "batch")
	p.commitAt(day(1))
	return p
}

func TestInheritedWorkNamesUnusualPlacementsWithoutChangingProgress(t *testing.T) {
	t.Parallel()
	p := unusualPlacements(t)
	out := p.pmoOK("summary", "--no-ids", "--whole")
	wantAll(t, out, "planning, 1 of 2 delivered items verified", "Try again under Prepare through archived feature Export in First",
		"Detail under decision reference Scheme", "Explain under objective reference Reach", "Audit under taskset reference Checks",
		"Notify under milestone Review", "Measure again under Quality in First")
	if strings.Contains(out, "parent-work") || strings.Contains(out, "Own plan under") {
		t.Fatal(out)
	}
	wantAll(t, p.pmoOK("show", "try-again"), "owner=first", "owner_via=parent-work", "through archived feature parent-work")
	wantAll(t, p.pmoOK("check", "prepare"), "prepare  ready", "through archived feature Export")
	wantAll(t, p.reminders(), "a reference or a road stop (5)", "try-again (parent-work, first)", "audit (suite, first)")
	checkPlacementNotes(t, p)
	if p.git("status", "--porcelain") != "" {
		t.Fatal("reading placements changed the plan")
	}
	p.pmoOK("set", "parent-work", "status=not-planned")
	wantAll(t, p.pmoOK("summary"), "through not-planned feature Export")
	p.pmoOK("plan", "try-again", "--in", "retest")
	wantAll(t, p.pmoOK("show", "try-again"), "owner=retest")
	if strings.Contains(p.reminders(), "try-again") || strings.Contains(p.pmoOK("check", "prepare", "--json"), "subwork") {
		t.Fatal("the direct assignment still inherits a placement")
	}
	p.pmoInOK("unlink retest delivers try-again\nset parent-work status=verified proof=seen\n", "batch")
	got := p.pmoOK("check", "parent-work", "--json")
	wantAll(t, got, `"ready":true`, `"id":"try-again"`, `"checkpoint":"first"`)
	if strings.Contains(got, "placement_note") || strings.Contains(p.reminders(), "try-again") {
		t.Fatal(got)
	}
}

func checkPlacementNotes(t *testing.T, p *project) {
	t.Helper()
	const note = `"placement_note":{"id":"parent-work","kind":"feature","status":"archived","title":"Export","reason":"away"}`
	for _, args := range [][]string{{"summary"}, {"check", "prepare"}, {"show", "try-again"}} {
		wantAll(t, p.pmoOK(append(args, "--json")...), note)
	}
	raw := p.pmoOK("summary", "--json")
	wantAll(t, raw, `"reason":"reference"`, `"reason":"road-stop"`)
	if strings.Count(raw, `"placement_note"`) != 5 {
		t.Fatal(raw)
	}
}

func TestOnlyDirectWorkMovesTheCheckpointPhase(t *testing.T) {
	t.Parallel()
	p := subworkProject(t)
	p.pmoOK("set", "export", "status=agreed")
	wantAll(t, p.pmoOK("summary"), "planning, 0 of 1 delivered items verified", "building  Quote titles under Export")
	p.pmoOK("plan", "quote-titles", "--in", "prepare")
	out := p.pmoOK("summary")
	wantAll(t, out, "implementation, 0 of 2 delivered items verified")
	if strings.Contains(out, "subwork:") {
		t.Fatal(out)
	}
}

func openSubworkProject(t *testing.T) *project {
	t.Helper()
	p := newProject(t)
	p.pmoInOK(`
add module Studio --id source-space --path studio
add module Dispatch --id owning-space --path dispatch
add checkpoint "Current lane" --id current-lane --in owning-space --status agreed
add checkpoint "Autumn handoff" --id past-lane --in owning-space --status verified --proof "Autumn signoff"
add checkpoint "Separate lane" --id separate-lane --in source-space --status agreed
add feature "Export report" --id accepted-report --in source-space --status verified --proof "Report review"
add task "Rehearse transfer" --id rehearse-transfer --in accepted-report --status building
add task "Prepare samples" --id prepare-samples --in accepted-report --status verified --proof "Sample review"
add task "Wait for slides" --id wait-slides --in prepare-samples --status on-hold
add task "Verify filters" --id verify-filters --in accepted-report --status verified --proof "Filter review"
add task "Retire draft" --id retire-draft --in accepted-report --status archived
add task "Drop experiment" --id drop-experiment --in accepted-report --status not-planned
add task "Schedule training" --id schedule-training --in accepted-report --status building
plan accepted-report --in past-lane
plan schedule-training --in separate-lane
`, "batch")
	p.commitAt(day(1))
	return p
}

func TestOpenSubworkInCheckAndSummary(t *testing.T) {
	t.Parallel()
	p := openSubworkProject(t)
	rehearsal := openSubworkRow{
		ID: "rehearse-transfer", Title: "Rehearse transfer", Status: "building",
		Parent: "accepted-report", ParentTitle: "Export report",
		Checkpoint: "past-lane", CheckpointTitle: "Autumn handoff",
	}
	slides := openSubworkRow{
		ID: "wait-slides", Title: "Wait for slides", Status: "on-hold",
		Parent: "prepare-samples", ParentTitle: "Prepare samples",
		Checkpoint: "past-lane", CheckpointTitle: "Autumn handoff",
	}

	for _, tc := range []struct {
		id   string
		want []openSubworkRow
	}{
		{"accepted-report", []openSubworkRow{rehearsal, slides}},
		{"prepare-samples", []openSubworkRow{slides}},
		{"past-lane", []openSubworkRow{rehearsal, slides}},
	} {
		var got struct {
			readyJSON
			Subwork []openSubworkRow
		}
		out := p.pmoOK("check", tc.id, "--json")
		if err := json.Unmarshal([]byte(out), &got); err != nil || got.ID != tc.id || !got.Ready || len(got.Gaps) != 0 {
			t.Errorf("check %s: %v\n%s", tc.id, err, out)
		}
		wantOpenSubwork(t, tc.id, got.Subwork, tc.want)
	}

	for _, id := range []string{"accepted-report", "past-lane"} {
		out := p.pmoOK("check", id)
		if ready := id + "  ready\n"; !strings.HasPrefix(out, ready) {
			t.Errorf("check %s should begin with %q:\n%s", id, ready, out)
		}
		wantSubworkLine(t, out, "subwork", rehearsal)
	}

	checkSubworkScope(t, p, rehearsal, slides)
	checkSubworkGates(t, p, rehearsal)
}

func checkSubworkScope(t *testing.T, p *project, rehearsal, slides openSubworkRow) {
	t.Helper()
	var summary struct {
		Scopes []struct {
			Module     string
			Checkpoint *struct{ ID string }
			Subwork    []openSubworkRow
		}
	}
	out := p.pmoOK("summary", "--json")
	if err := json.Unmarshal([]byte(out), &summary); err != nil {
		t.Fatalf("summary: %v\n%s", err, out)
	}
	var foundOwningScope bool
	for _, scope := range summary.Scopes {
		if scope.Module == "owning-space" {
			foundOwningScope = true
			if scope.Checkpoint == nil || scope.Checkpoint.ID != "current-lane" {
				t.Errorf("summary should still show the current checkpoint:\n%s", out)
			}
			wantOpenSubwork(t, scope.Module, scope.Subwork, []openSubworkRow{rehearsal, slides})
		} else {
			wantOpenSubwork(t, scope.Module, scope.Subwork, nil)
		}
	}
	if !foundOwningScope {
		t.Errorf("summary omitted the owning module:\n%s", out)
	}
	out = p.pmoOK("summary", "--in", "owning-space", "--no-ids")
	wantSubworkLine(t, out, "", rehearsal)
	for _, id := range []string{rehearsal.ID, rehearsal.Parent, rehearsal.Checkpoint} {
		if strings.Contains(out, id) {
			t.Errorf("summary --no-ids exposed %q:\n%s", id, out)
		}
	}

}

func checkSubworkGates(t *testing.T, p *project, rehearsal openSubworkRow) {
	t.Helper()
	out := p.pmoOK("check", "past-lane", "--delivery", "--full")
	if strings.Count(out, rehearsal.Title) != 1 {
		t.Errorf("delivery should observe the rehearsal once:\n%s", out)
	}

	p.pmoInOK(`
add issue "Resolve format" --id format-choice --status agreed
link format-choice blocks accepted-report
`, "batch")
	blocked := p.pmo("check", "accepted-report")
	if blocked.code != 4 || !strings.Contains(blocked.out, "blocked-by  format-choice") {
		t.Errorf("check should report the actual blocker: %+v", blocked)
	}
	wantSubworkLine(t, blocked.out, "subwork", rehearsal)
}

func wantOpenSubwork(t *testing.T, context string, got, want []openSubworkRow) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("%s subwork: got %+v, want %+v", context, got, want)
		return
	}
	for _, row := range want {
		if !slices.Contains(got, row) {
			t.Errorf("%s subwork: missing %+v in %+v", context, row, got)
		}
	}
}

func wantSubworkLine(t *testing.T, out, label string, row openSubworkRow) {
	t.Helper()
	for line := range strings.SplitSeq(out, "\n") {
		if strings.Contains(line, label) && strings.Contains(line, row.Title) &&
			strings.Contains(line, row.Status) && strings.Contains(line, row.ParentTitle) &&
			strings.Contains(line, row.CheckpointTitle) {
			return
		}
	}
	t.Errorf("no subwork line for %+v:\n%s", row, out)
}
