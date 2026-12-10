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
	commitCodeChange(p, 2)
	env := []string{"PMO_DRIFT_COMMITS=3"}
	if r := runEnv(p.dir, env, pmoBin, "check"); r.code != 0 || strings.Contains(r.err, "commits ahead") {
		t.Fatalf("below threshold should stay quiet: %+v", r)
	}
	if sum := runEnv(p.dir, env, pmoBin, "summary"); sum.code != 0 || strings.Contains(sum.out, "drift:") {
		t.Fatalf("summary below threshold should stay quiet: %+v", sum)
	}

	commitCodeChange(p, 3)
	driftedCheck := runEnv(p.dir, env, pmoBin, "check")
	if driftedCheck.code != 0 {
		t.Fatalf("drift check must remain non-blocking, got exit %d (%s)", driftedCheck.code, driftedCheck.err)
	}
	wantAll(t, driftedCheck.err, "pmo: reminder: code moved 3 commits ahead of project.pmo", "pmo add issue", "pmo set")
	wantAll(t, runEnv(p.dir, env, pmoBin, "summary").out, "drift: 3 commits since project.pmo was updated")
	verifyDriftJSONAndReset(t, p, env)
}

func verifyDriftJSONAndReset(t *testing.T, p *project, env []string) {
	t.Helper()
	var s struct {
		DriftCommits int `json:"drift_commits"`
	}
	sumJSON := runEnv(p.dir, env, pmoBin, "summary", "--json")
	if err := json.Unmarshal([]byte(sumJSON.out), &s); err != nil || s.DriftCommits != 3 {
		t.Fatalf("summary --json drift_commits = %+v, err=%v (%s)", s, err, sumJSON.out)
	}
	runEnv(p.dir, env, pmoBin, "add", "issue", "Found edge case")
	if afterEdit := runEnv(p.dir, env, pmoBin, "check"); afterEdit.code != 0 || strings.Contains(afterEdit.err, "commits ahead") {
		t.Errorf("uncommitted store update should suppress drift reminder: %+v", afterEdit)
	}
	p.git("add", "project.pmo")
	p.git("commit", "-q", "-m", "record edge case")
	if afterCommit := runEnv(p.dir, env, pmoBin, "summary"); strings.Contains(afterCommit.out, "drift:") {
		t.Errorf("committed store update should clear drift: %+v", afterCommit)
	}
}

func checkNoDriftOutsideGit(t *testing.T) {
	t.Helper()
	nogit := &project{t: t, dir: t.TempDir()}
	nogit.pmoOK("init")
	if err := os.WriteFile(filepath.Join(nogit.dir, "a.go"), []byte("package a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if r := runEnv(nogit.dir, []string{"PMO_DRIFT_COMMITS=3"}, pmoBin, "check"); r.code != 0 || strings.Contains(r.err, "commits ahead") {
		t.Errorf("outside git should not warn: %+v", r)
	}
}
