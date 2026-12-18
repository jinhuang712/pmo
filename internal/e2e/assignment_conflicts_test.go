package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestSummaryReportsAssignmentConflictsAfterMerge(t *testing.T) {
	t.Parallel()
	forms := []string{"v2-packed"}
	if !packedRun() {
		forms = []string{"v1-text", "v2-text", "v2-packed"}
	}
	for _, form := range forms {
		t.Run(form, func(t *testing.T) {
			m := mergeCompetingAssignments(t, form)
			currentPlan := "backup shared"
			if form == "v1-text" {
				currentPlan = "shared backup"
			}
			m.wantWork("current", currentPlan)
			m.wantWork("later", "shared anchor")
			wantAll(t, m.pmoOK("check", "--reminders"), "delivered by more than one checkpoint")
			checkConflictingSummary(t, m.project)
			if changes := m.git("status", "--porcelain"); changes != "" {
				t.Fatalf("reading the conflict changed the project:\n%s", changes)
			}
			m.pmoOK("plan", "shared", "--in", "later")
			checkResolvedSummary(t, m.project)
		})
	}
}

func mergeCompetingAssignments(t *testing.T, form string) *mergeFixture {
	t.Helper()
	var p *project
	switch form {
	case "v2-packed":
		p = newPackedProject(t)
	default:
		p = newProject(t)
		if form == "v2-text" {
			name := filepath.Join(t.TempDir(), "empty.pmo")
			if err := os.WriteFile(name, []byte("pmo 2\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			p.pmoOK("replace", name)
		}
	}
	p.pmoInOK(`
add checkpoint Current --id current --status agreed
add checkpoint Later --id later --status agreed
add feature Backup --id backup --status agreed
add feature Anchor --id anchor --status agreed
add feature Shared --id shared --status agreed
plan backup --in current --first
plan anchor --in later --first
`, "batch")
	m := &mergeFixture{project: p}
	m.commit("base")
	m.main = strings.TrimSpace(m.git("branch", "--show-current"))
	m.git("checkout", "-q", "-b", "other")
	m.pmoOK("plan", "shared", "--in", "later", "--before", "anchor")
	m.commit("place Shared before Anchor")
	m.git("checkout", "-q", m.main)
	m.pmoOK("plan", "shared", "--in", "current")
	m.commit("assign Shared to Current without a position")
	m.mergeOther()
	return m
}

func checkConflictingSummary(t *testing.T, p *project) {
	t.Helper()
	out := p.pmoOK("summary")
	wantAll(t, out, "0 of 2 delivered items verified", "  next: backup  -  agreed  Backup\n")
	wantAssignmentLine(t, out, "Shared [shared]", "Current [current]", "Later [later]")
	wantAssignmentLine(t, p.pmoOK("summary", "--no-ids"), "Shared", "Current", "Later")

	out = p.pmoOK("summary", "--json")
	c := parseAssignmentSummary(t, out)
	if c.Next == nil || c.Next.ID != "backup" || c.Delivered != 2 {
		t.Fatalf("expected Backup to be next and both deliveries to count:\n%s", out)
	}
	checkSharedAssignment(t, c, out)
}

func wantAssignmentLine(t *testing.T, text, item, first, second string) {
	t.Helper()
	prefix := "\n  assignment conflict: " + item + " in "
	if !strings.Contains(text, prefix+first+", "+second+"\n") &&
		!strings.Contains(text, prefix+second+", "+first+"\n") {
		t.Errorf("summary does not name %s and its competing checkpoints %s and %s:\n%s", item, first, second, text)
	}
}

func checkResolvedSummary(t *testing.T, p *project) {
	t.Helper()
	p.wantWork("current", "backup")
	p.wantWork("later", "shared anchor")
	out := p.pmoOK("summary")
	wantAll(t, out, "0 of 1 delivered items verified", "  next: backup  -  agreed  Backup\n")
	if strings.Contains(out, "assignment conflict") {
		t.Errorf("summary still reports a resolved conflict:\n%s", out)
	}
	out = p.pmoOK("summary", "--json")
	c := parseAssignmentSummary(t, out)
	if c.Next == nil || c.Next.ID != "backup" || c.Delivered != 1 || strings.Contains(out, "\"assignment_conflicts\"") {
		t.Errorf("expected Backup to be next without a conflict after resolution:\n%s", out)
	}
}

func TestSummaryExplainsWhenOnlyConflictingWorkRemains(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add checkpoint Current --id current --status agreed
add checkpoint Later --id later --status agreed
add feature Shared --id shared --status agreed
plan shared --in current
link later delivers shared
`, "batch")

	out := p.pmoOK("summary")
	_, rest, found := strings.Cut(out, "\n  no next: ")
	line, _, _ := strings.Cut(rest, "\n")
	if !found || !strings.Contains(line, "assignment conflict") || strings.Contains(out, "--first") {
		t.Errorf("expected the conflict to explain why there is no next item without offering to reorder:\n%s", out)
	}
	wantAssignmentLine(t, out, "Shared [shared]", "Current [current]", "Later [later]")

	out = p.pmoOK("summary", "--json")
	c := parseAssignmentSummary(t, out)
	if c.Next != nil || c.Unordered != 0 {
		t.Errorf("expected the conflict to keep Shared out of next work and unordered work:\n%s", out)
	}
	checkSharedAssignment(t, c, out)
}

type assignmentSummaryItem struct {
	ID, Title string
}

type assignmentSummaryCheckpoint struct {
	Next      *assignmentSummaryItem
	Delivered int
	Unordered int
	Conflicts []struct {
		ID, Title   string
		Checkpoints []assignmentSummaryItem
	} `json:"assignment_conflicts"`
}

func parseAssignmentSummary(t *testing.T, text string) assignmentSummaryCheckpoint {
	t.Helper()
	var s struct {
		Scopes []struct{ Checkpoint assignmentSummaryCheckpoint }
	}
	if err := json.Unmarshal([]byte(text), &s); err != nil || len(s.Scopes) != 1 {
		t.Fatalf("expected one project scope: %v\n%s", err, text)
	}
	return s.Scopes[0].Checkpoint
}

func checkSharedAssignment(t *testing.T, c assignmentSummaryCheckpoint, text string) {
	t.Helper()
	if len(c.Conflicts) != 1 || c.Conflicts[0].ID != "shared" || c.Conflicts[0].Title != "Shared" {
		t.Fatalf("expected one assignment conflict for Shared:\n%s", text)
	}
	owners := c.Conflicts[0].Checkpoints
	current := assignmentSummaryItem{ID: "current", Title: "Current"}
	later := assignmentSummaryItem{ID: "later", Title: "Later"}
	if len(owners) != 2 || !slices.Contains(owners, current) || !slices.Contains(owners, later) {
		t.Errorf("expected Current and Later to deliver Shared:\n%s", text)
	}
}
