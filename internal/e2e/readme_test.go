package e2e

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The quick start of the README is run here as a newcomer would run it, so that an example that no longer works fails
// the tests. The commands are read from README.md itself, from the console block after the marker below, so the test and
// the README cannot drift apart. The block holds only commands that need no network and no agent: installing pmo and
// its skills, and talking to an agent, stand outside it, in prose.

const readmeSmokeMarker = "<!-- readme-smoke-test:"

// readmeStep is one command of the block and the lines of its output that the README shows.
type readmeStep struct {
	command string
	shows   []string
}

// readmeSmokeBlock returns the lines of the console block that follows the marker in a doc at the top of the module.
func readmeSmokeBlock(t *testing.T, name string) []string {
	t.Helper()
	// The doc is read through the module root, so that its name can lead to no file outside it.
	root, err := os.OpenRoot(moduleRootOrFail(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	data, err := root.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	_, after, ok := strings.Cut(string(data), readmeSmokeMarker)
	if !ok {
		t.Fatalf("%s has no line %q before its quick start", name, readmeSmokeMarker)
	}
	_, block, ok := strings.Cut(after, "```console\n")
	block, _, ok2 := strings.Cut(block, "\n```")
	if !ok || !ok2 {
		t.Fatalf("%s has no console block after %q", name, readmeSmokeMarker)
	}
	return strings.Split(block, "\n")
}

// readmeSteps splits the block into commands, each a line that starts with "$ ", and the output lines under each.
func readmeSteps(t *testing.T, lines []string) []readmeStep {
	t.Helper()
	var steps []readmeStep
	for _, line := range lines {
		if cmd, ok := strings.CutPrefix(line, "$ "); ok {
			steps = append(steps, readmeStep{command: cmd})
			continue
		}
		if len(steps) == 0 {
			t.Fatalf("the quick start shows output before any command: %q", line)
		}
		last := &steps[len(steps)-1]
		last.shows = append(last.shows, line)
	}
	if len(steps) == 0 || steps[0].command != "pmo init" {
		t.Fatal("the quick start must start with pmo init")
	}
	return steps
}

// pathWithPmo makes a folder where `pmo` is the program under test, and returns a PATH that finds it first.
func pathWithPmo(t *testing.T) string {
	t.Helper()
	bin := t.TempDir()
	if err := os.Symlink(pmoBin, filepath.Join(bin, "pmo")); err != nil {
		t.Fatal(err)
	}
	return "PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH")
}

// showsInOrder says whether every line that the README shows is in the output, in the same order. The README may leave
// lines out, such as the lines of pmo init about git, but it may not show a line that the command does not print.
func showsInOrder(out string, shows []string) bool {
	got := strings.Split(strings.TrimRight(out, "\n"), "\n")
	for _, want := range shows {
		i := slices.Index(got, want)
		if i < 0 {
			return false
		}
		got = got[i+1:]
	}
	return true
}

// Each command of the quick start runs in a new git repository, in order, exits 0 and prints the lines the README shows.
func TestReadmeQuickStartRuns(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "the quick start makes a store in text form, as a newcomer does")
	steps := readmeSteps(t, readmeSmokeBlock(t, "README.md"))
	dir := t.TempDir()
	if r := run(dir, "", "git", "init", "-q"); r.code != 0 {
		t.Fatalf("git init: %s", r.err)
	}
	env := []string{pathWithPmo(t), "PMO_QUIET=1"}
	for _, s := range steps {
		r := runEnv(dir, env, "sh", "-c", s.command)
		if r.code != 0 {
			t.Fatalf("README quick start: $ %s\nexit %d\nstdout: %s\nstderr: %s", s.command, r.code, r.out, r.err)
		}
		if !showsInOrder(r.out, s.shows) {
			t.Fatalf("README quick start: $ %s\nthe README shows:\n%s\nthe command printed:\n%s",
				s.command, strings.Join(s.shows, "\n"), r.out)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "pmo.html")); err != nil {
		t.Errorf("the quick start ends with pmo dashboard, and there is no pmo.html: %v", err)
	}
}

// README_CN.md says the same as README.md, so its quick start is the same block, which the test above runs.
func TestReadmeQuickStartIsTheSameInChinese(t *testing.T) {
	t.Parallel()
	en := readmeSmokeBlock(t, "README.md")
	cn := readmeSmokeBlock(t, "README_CN.md")
	if !slices.Equal(en, cn) {
		t.Errorf("the quick start of README_CN.md differs from that of README.md:\n%s\n---\n%s",
			strings.Join(cn, "\n"), strings.Join(en, "\n"))
	}
}
