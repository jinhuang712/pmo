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
