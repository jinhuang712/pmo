package pack

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// gitCost commits each file in turn to a new repository and returns what
// its objects take, in KB, before a git gc and after a plain one.
func gitCost(t *testing.T, files [][]byte) (loose, packed int) {
	t.Helper()
	dir := t.TempDir()
	run := func(args ...string) string {
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "gc.auto=0"}, args...)...)
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=pack", "GIT_AUTHOR_EMAIL=pack@example.invalid",
			"GIT_COMMITTER_NAME=pack", "GIT_COMMITTER_EMAIL=pack@example.invalid",
			"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		return string(out)
	}
	run("init", "-q")
	for k, data := range files {
		if err := os.WriteFile(filepath.Join(dir, "project.pmo"), data, 0o600); err != nil {
			t.Fatal(err)
		}
		run("add", "project.pmo")
		run("commit", "-q", "-m", "version "+strconv.Itoa(k))
	}
	loose = countObjects(t, run("count-objects", "-v"), "size")
	run("gc", "-q")
	packed = countObjects(t, run("count-objects", "-v"), "size-pack")
	return loose, packed
}

func countObjects(t *testing.T, out, key string) int {
	for line := range strings.SplitSeq(out, "\n") {
		if k, v, ok := strings.Cut(line, ": "); ok && k == key {
			n, err := strconv.Atoi(v)
			if err != nil {
				t.Fatal(err)
			}
			return n
		}
	}
	t.Fatalf("no %s in %q", key, out)
	return 0
}

// TestBenchGitCost replays the history of PMO_BENCH_REPO into a scratch
// repository twice, as text and packed, and compares what git keeps.
func TestBenchGitCost(t *testing.T) {
	versions := history(t, benchRepo(t))
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	texts := make([][]byte, len(versions))
	for k, v := range versions {
		texts[k] = v.text
	}
	textLoose, textPacked := gitCost(t, texts)
	loose, packed := gitCost(t, replay(t, versions))
	t.Logf("before gc: packed %d KB, text %d KB, %.2f times", loose, textLoose, float64(loose)/float64(textLoose))
	t.Logf("after gc:  packed %d KB, text %d KB, %.2f times", packed, textPacked, float64(packed)/float64(textPacked))
	if float64(loose) > 0.8*float64(textLoose) {
		t.Errorf("before gc the packed history takes %d KB, over 0.8 times %d KB", loose, textLoose)
	}
	if float64(packed) > 1.05*float64(textPacked) {
		t.Errorf("after gc the packed history takes %d KB, over 1.05 times %d KB", packed, textPacked)
	}
}
