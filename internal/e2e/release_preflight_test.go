package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const approvedTag = "v" + releaseVersion

// Both entry points use the real guard, the real delivery walk and local
// git. Mock the recursive checks, publication service and its retry delay.
func TestReleasePreflightBothEntries(t *testing.T) {
	extended(t, "exercise the release approval matrix")
	t.Parallel()
	skipIfPacked(t, "release approval requires per-target results and already uses packed stores")
	guard := buildReleaseGuard(t)
	base, err := snapshotDir(releaseBase(t, "").dir)
	if err != nil {
		t.Fatal(err)
	}
	for change, reason := range map[string]string{
		"approved": "", "later duty": "",
		"missing approval":  "PMO_RELEASE_APPROVAL",
		"other commit":      "missing owner authorization",
		"other tag":         "missing owner authorization",
		"checks fail":       "test check failure",
		"missing review":    "missing documentation review",
		"unassigned bug":    "open bug unexpected",
		"missing bug proof": "bug without proof unexpected",
		"open shipment":     "ships export",
		"reopened wait":     "delivery conditions remain open",
		"old omission":      "delivery conditions remain open",
		"explicit omission": "delivery conditions remain open",
		"missing coverage":  "exact coverage review missing",
		"missing evidence":  "candidate proof",
		"unreviewed":        "candidate proof",
		"other version":     "does not match",
		"missing history":   "full history is required",
	} {
		t.Run(change, func(t *testing.T) {
			t.Parallel()
			runReleaseTrial(t, base, guard, change, reason)
		})
	}
}

func releaseBase(t *testing.T, change string) *project {
	t.Helper()
	p := newPackedProject(t)
	p.git("checkout", "-qB", "main")
	p.pmoInOK(`
add release v9.8.7 --id v9-8-7 --status agreed
add release Other --id other --status agreed
add taskset Documentation --id stage-readme-doc-alignment --on release
add taskset Checks --id repo-seven-checks --on release
add taskset Defects --id clear-known-defects
add bug Repaired --id repaired --status verified --proof Checked
link v9-8-7 must-pass clear-known-defects result=met
add checkpoint Prepare --id prepare --status agreed
add checkpoint Export --id export --status agreed
link export waits-for prepare
link v9-8-7 ships export
link other must-pass stage-readme-doc-alignment result=met
link v9-8-7 must-pass stage-readme-doc-alignment result=met
`, "batch")
	if change == "old omission" {
		p.pmoOK("add", "taskset", "Trial", "--id", "trial", "--on", "checkpoint")
	}
	p.commitAt(day(1))
	p.pmoOK("set", "prepare", "status=verified", "proof=Tested")
	if change != "open shipment" {
		p.pmoOK("set", "export", "status=verified", "proof=Tested")
	}
	p.commitAt(day(2))
	return p
}

// Only two cases change the history before the third commit. Restore
// the common first two commits in a private repository for every other case.
func releaseTrial(t *testing.T, base []blankFile, change string) (*project, string) {
	t.Helper()
	var p *project
	if change == "old omission" || change == "open shipment" {
		p = releaseBase(t, change)
	} else {
		p = &project{t: t, dir: t.TempDir()}
		copyBlankFiles(t, p.dir, base)
	}
	switch change {
	case "missing review":
		p.pmoOK("unlink", "v9-8-7", "must-pass", "stage-readme-doc-alignment")
	case "unassigned bug":
		p.pmoOK("add", "bug", "Unexpected", "--id", "unexpected", "--status", "on-hold", "--tag", "later")
	case "missing bug proof":
		p.pmoOK("add", "bug", "Unexpected", "--id", "unexpected", "--status", "verified")
	case "reopened wait":
		p.pmoOK("set", "prepare", "status=building", "proof=")
	case "explicit omission":
		p.pmoOK("add", "taskset", "Trial", "--id", "trial")
		p.pmoOK("link", "prepare", "must-pass", "trial")
	case "later duty", "missing coverage", "missing evidence", "unreviewed":
		p.pmoOK("add", "taskset", "Trial", "--id", "trial", "--on", "checkpoint")
	}
	tools := prepareRehearsal(t, p)
	p.write("internal/cli/cli.go", "var Version = \"9.8.7\"\n")
	p.write(".claude-plugin/plugin.json", `{"version":"9.8.7"}`)
	if change != "other version" {
		p.write(".antigravity-plugin/plugin.json", `{"version":"9.8.7"}`)
	}
	p.commitAt(day(3))
	if change == "missing history" {
		shallow := t.TempDir()
		p.git("clone", "-q", "--no-local", "--depth=1", p.dir, shallow)
		p.dir = shallow
	}
	return p, tools
}

func approvalForTrial(t *testing.T, change, head string) string {
	t.Helper()
	approved := map[string]any{"commit": head, "tag": approvedTag, "approved": true}
	coverage := map[string]any{"targets": []string{"prepare", "export"}, "proof": "Trial run", "reviewed": true}
	switch change {
	case "missing approval":
		return ""
	case "other commit":
		approved["commit"] = strings.Repeat("0", len(head))
	case "other tag":
		approved["tag"] = "v9.8.6"
	case "missing coverage":
		coverage["targets"] = []string{"prepare"}
	case "missing evidence":
		coverage["proof"] = ""
	case "unreviewed":
		coverage["reviewed"] = false
	}
	switch change {
	case "later duty", "missing coverage", "missing evidence", "unreviewed":
		approved["coverage"] = map[string]any{"trial": coverage}
	}
	data, err := json.Marshal(approved)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func runReleaseTrial(t *testing.T, base []blankFile, guard, change, reason string) {
	t.Helper()
	p, tools := releaseTrial(t, base, change)
	head := strings.TrimSpace(p.git("rev-parse", "HEAD"))
	checkExit := "0"
	if change == "checks fail" {
		checkExit = "1"
	}
	tmp := t.TempDir()
	env := []string{
		"TMPDIR=" + tmp, "PATH=" + tools + string(os.PathListSeparator) + os.Getenv("PATH"),
		"TEST_PMO=" + pmoBin, "TEST_GUARD=" + guard, "TEST_CHECK_EXIT=" + checkExit,
		"PMO_RELEASE_APPROVAL=" + approvalForTrial(t, change, head),
	}
	want := reason == ""
	local := runEnv(p.dir, env, "bash", "scripts/release.sh", releaseVersion)
	wantAll(t, local.out+local.err, reason)
	tagged := strings.TrimSpace(p.git("tag", "--list")) == approvedTag
	if (local.code == 0) != want || tagged != want {
		t.Fatalf("local: tagged=%t %+v", tagged, local)
	}
	if !tagged {
		p.git("tag", approvedTag) // simulate the direct workflow path
	}
	calls := filepath.Join(tmp, "build")
	env = append(env, "CALLS="+calls, "GITHUB_REF_NAME="+approvedTag)
	ci := runEnv(p.dir, env, "bash", "-ec", `scripts/release-preflight.sh check "$GITHUB_REF_NAME"
echo called >>"$CALLS"`)
	wantAll(t, ci.out+ci.err, reason)
	data, _ := os.ReadFile(filepath.Clean(calls))
	if (ci.code == 0) != want || (string(data) == "called\n") != want {
		t.Fatalf("workflow: calls=%q %+v", data, ci)
	}
	t.Logf("revision=%s local exit=%d created tag=%t workflow preflight exit=%d reached build=%t reason=%q", head, local.code, tagged, ci.code, len(data) > 0, reason)
	verifyGuardMode(t, p.dir, env, change, reason)
	if want {
		exercisePublication(t, p, head, change)
	}
	if change == "later duty" {
		wantAll(t, ci.out, "added after acceptance: trial on 2 targets")
		if check := p.pmo("check", "v9-8-7", "--delivery"); check.code != 4 {
			t.Fatal("candidate review rewrote historical results")
		}
	}
	if p.git("status", "--porcelain") != "" || strings.TrimSpace(p.git("rev-parse", "HEAD")) != head {
		t.Fatal("preflight changed the release or checkout")
	}
}

func verifyGuardMode(t *testing.T, dir string, env []string, change, reason string) {
	t.Helper()
	if change == "checks fail" {
		return
	}
	guardRun := runEnv(dir, env, "bash", "-ec", `scripts/release-preflight.sh guard "$GITHUB_REF_NAME"`)
	wantAll(t, guardRun.out+guardRun.err, reason)
	if (guardRun.code == 0) != (reason == "") {
		t.Fatalf("guard: %+v", guardRun)
	}
}

func TestTaggedWorkflowChecksBeforePublishing(t *testing.T) {
	skipIfPacked(t, "checks the workflow file without a project store")
	root, err := moduleRoot()
	if err != nil {
		t.Fatal(err)
	}
	p := project{t: t, dir: root}
	workflow := p.read(".github/workflows/release.yml")
	gates := []string{
		"scripts/ci-check.sh core full",
		`scripts/ci-check.sh e2e-packed "${{ matrix.shard }}/2" full`,
		`scripts/ci-check.sh e2e "${{ matrix.shard }}/6" full`,
		"scripts/ci-check.sh race-core",
		"scripts/ci-check.sh race-pack",
		`scripts/ci-check.sh race-e2e "${{ matrix.shard }}/6"`,
	}
	releaseIdx := strings.Index(workflow, "\n  release:\n")
	if releaseIdx < 0 {
		t.Fatal("tag workflow must define a release job")
	}
	for _, gate := range gates {
		if idx := strings.Index(workflow, gate); idx < 0 || idx >= releaseIdx {
			t.Fatalf("tag workflow must run %q before the release job", gate)
		}
	}
	if strings.Count(workflow, "shard: [1, 2]") != 1 || strings.Count(workflow, "shard: [1, 2, 3, 4, 5, 6]") != 2 {
		t.Fatal("tag workflow must shard packed e2e across 2 shards and normal/race e2e across 6 shards")
	}
	releaseJob := workflow[releaseIdx:]
	guard := strings.Index(releaseJob, `scripts/release-preflight.sh guard "$GITHUB_REF_NAME"`)
	build := strings.Index(releaseJob, "scripts/build-release.sh")
	inspect := strings.Index(releaseJob, "scripts/release-receipt.sh inspect")
	publish := strings.Index(releaseJob, "gh release create")
	receipt := strings.Index(releaseJob, "scripts/release-receipt.sh confirm")
	if guard < 0 || guard >= build || build >= inspect || inspect >= publish || publish >= receipt ||
		strings.Contains(workflow, "continue-on-error") || strings.Contains(workflow, "always()") {
		t.Fatal("tag workflow must require preflight and gate jobs before build and publication")
	}
	wantAll(t, releaseJob,
		"needs: [core, e2e-packed, e2e, race-core, race-pack, race-e2e]",
		"fetch-depth: 0", "vars.PMO_RELEASE_APPROVAL", "--verify-tag",
		"steps.review.outputs.commit", "steps.build.outputs.digest",
	)
}
