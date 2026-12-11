package e2e

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func commitCodeChange(p *project, n int) {
	p.t.Helper()
	p.write(fmt.Sprintf("code_%d.go", n), fmt.Sprintf("package app\nconst V%d = %d\n", n, n))
	p.git("add", fmt.Sprintf("code_%d.go", n))
	p.git("commit", "-q", "-m", fmt.Sprintf("code change %d", n))
}

func TestLazinessDriftReminder(t *testing.T) {
	t.Parallel()
	checkDriftInGit(t)
	checkNoDriftOutsideGit(t)
}

func checkDriftInGit(t *testing.T) {
	t.Helper()
	p := newProject(t)
	p.add("feature", "Core work", "--id", "core-work")
	p.git("add", "-A")
	p.git("commit", "-q", "-m", "initial plan")

	commitCodeChange(p, 1)
	if r := p.pmo("--quiet", "check"); r.code != 0 || r.err != "" {
		t.Fatalf("pmo check must stay quiet on commit lag: %+v", r)
	}
	wantAll(t, p.pmoOK("summary"), "store: 1 commit behind HEAD (last updated ")

	commitCodeChange(p, 2)
	commitCodeChange(p, 3)
	if r := p.pmo("--quiet", "check"); r.code != 0 || r.err != "" {
		t.Fatalf("pmo check must not guess commit thresholds: %+v", r)
	}
	wantAll(t, p.pmoOK("summary"), "store: 3 commits behind HEAD (last updated ")
	verifyDriftJSONAndReset(t, p)
}

func verifyDriftJSONAndReset(t *testing.T, p *project) {
	t.Helper()
	var s struct {
		Store *struct {
			CommitsBehind int   `json:"commits_behind"`
			LastUpdatedAt int64 `json:"last_updated_at"`
		} `json:"store"`
	}
	sumJSON := p.pmoOK("summary", "--json")
	if err := json.Unmarshal([]byte(sumJSON), &s); err != nil || s.Store == nil || s.Store.CommitsBehind != 3 || s.Store.LastUpdatedAt <= 0 {
		t.Fatalf("summary --json store = %+v, err=%v (%s)", s, err, sumJSON)
	}
	p.pmoOK("add", "issue", "Found edge case")
	if afterEdit := p.pmoOK("summary"); strings.Contains(afterEdit, "store:") {
		t.Errorf("uncommitted store update should clear store lag: %s", afterEdit)
	}
	p.git("add", "project.pmo")
	p.git("commit", "-q", "-m", "record edge case")
	if afterCommit := p.pmoOK("summary"); strings.Contains(afterCommit, "store:") {
		t.Errorf("committed store update should clear store lag: %s", afterCommit)
	}
}

func checkNoDriftOutsideGit(t *testing.T) {
	t.Helper()
	nogit := &project{t: t, dir: t.TempDir()}
	nogit.pmoOK("init")
	if err := os.WriteFile(filepath.Join(nogit.dir, "a.go"), []byte("package a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if sum := nogit.pmoOK("summary"); strings.Contains(sum, "store:") {
		t.Errorf("outside git should not report store lag: %s", sum)
	}
	if r := nogit.pmo("--quiet", "check"); r.code != 0 || r.err != "" {
		t.Errorf("outside git should stay quiet: %+v", r)
	}
}

func TestShadowWorkCommitLag(t *testing.T) {
	t.Parallel()
	p := seedShadowWorkRepo(t)
	checkShadowLagDuringNonWorkEdits(t, p)
	checkTrackedEditsClearShadowLag(t, p)
}

func seedShadowWorkRepo(t *testing.T) *project {
	t.Helper()
	p := newProject(t)
	p.pmoInOK(`
add feature "Core work" --id core-work
add design "Rule A" --id rule-a
add release "v0.1.0" --id rel-1 --status agreed
`, "batch")
	p.pmoInOK("Line 1.\n", "add", "doc", "Notes", "--id", "notes", "--path", "NOTES.md", "--body", "-")
	p.git("add", "-A")
	p.git("commit", "-q", "-m", "initial plan")
	return p
}

func checkShadowLagDuringNonWorkEdits(t *testing.T, p *project) {
	t.Helper()
	p.write("code_1.go", "package app\nconst A = 1\n")
	p.pmoOK("add", "design", "Rule B", "--id", "rule-b")
	p.pmoOK("edit", "notes", "--old", "Line 1.", "--new", "Line 2.")
	p.git("add", "-A")
	p.git("commit", "-q", "-m", "code plus design and doc only")

	wantAll(t, p.pmoOK("summary"), "store: 1 code commit since last work-item update (last work update ")
	assertShadowJSON(t, p, 0, 1)

	// A commit touching only pmo rules/docs without code must not raise code commit lag.
	p.pmoOK("add", "design", "Rule C", "--id", "rule-c")
	p.git("add", "-A")
	p.git("commit", "-q", "-m", "docs and design only")
	assertShadowJSON(t, p, 0, 1)

	// Uncommitted non-work edits keep work lag visible; uncommitted work item clears it immediately.
	p.pmoOK("add", "design", "Rule D", "--id", "rule-d")
	assertShadowJSON(t, p, 0, 1)
}

func checkTrackedEditsClearShadowLag(t *testing.T, p *project) {
	t.Helper()
	p.pmoOK("add", "issue", "Tracked gap", "--id", "tracked-gap")
	if sum := p.pmoOK("summary"); strings.Contains(sum, "store:") {
		t.Errorf("uncommitted tracked issue should clear store lag: %s", sum)
	}
	p.git("add", "-A")
	p.git("commit", "-q", "-m", "record tracked gap")
	if sum := p.pmoOK("summary"); strings.Contains(sum, "store:") {
		t.Errorf("committed tracked issue should keep store clear: %s", sum)
	}

	p.write("code_2.go", "package app\nconst B = 2\n")
	p.pmoOK("set", "rel-1", "status=verified", "proof=TestRel")
	p.git("add", "-A")
	p.git("commit", "-q", "-m", "ship release with code")
	if sum := p.pmoOK("summary"); strings.Contains(sum, "store:") {
		t.Errorf("tracked release update alongside code should leave store clear: %s", sum)
	}
}

func assertShadowJSON(t *testing.T, p *project, wantBehind, wantWorkBehind int) {
	t.Helper()
	var s struct {
		Store *struct {
			CommitsBehind     int   `json:"commits_behind"`
			WorkCommitsBehind int   `json:"work_commits_behind"`
			WorkUpdatedAt     int64 `json:"work_updated_at"`
		} `json:"store"`
	}
	raw := p.pmoOK("summary", "--json")
	if err := json.Unmarshal([]byte(raw), &s); err != nil || s.Store == nil {
		t.Fatalf("summary --json store nil/err (%v): %s", err, raw)
	}
	if s.Store.CommitsBehind != wantBehind || s.Store.WorkCommitsBehind != wantWorkBehind || s.Store.WorkUpdatedAt <= 0 {
		t.Fatalf("unexpected store JSON = %+v, want behind=%d work=%d", s.Store, wantBehind, wantWorkBehind)
	}
}
