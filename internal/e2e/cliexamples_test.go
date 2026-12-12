package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The examples in CLI.md that show a run, such as the output of `pmo summary --json`, were taken from a real run. They are
// run here, so that an example that goes stale fails the tests. The blocks are read from CLI.md itself: a console block
// that follows the marker below is run, and what each command prints must be the lines shown under it, to the letter.
// Every block starts from the README quick start up to `pmo summary`, in a folder called `tides`.

const cliExampleMarker = "<!-- cli-json-test:"

// markedBlocks returns the lines of each console block that follows the marker in a doc at the top of the module.
func markedBlocks(t *testing.T, name, marker string) [][]string {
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
	var blocks [][]string
	parts := strings.Split(string(data), marker)
	for _, part := range parts[1:] {
		_, block, ok := strings.Cut(part, "```console\n")
		block, _, ok2 := strings.Cut(block, "\n```")
		if !ok || !ok2 {
			t.Fatalf("%s has no console block after %q", name, marker)
		}
		blocks = append(blocks, strings.Split(block, "\n"))
	}
	return blocks
}

// readmeUpToSummary is the commands of the README quick start that make the project the examples are taken from.
func readmeUpToSummary(t *testing.T) []readmeStep {
	t.Helper()
	var out []readmeStep
	for _, s := range readmeSteps(t, readmeSmokeBlock(t, "README.md")) {
		out = append(out, s)
		if s.command == "pmo summary" {
			return out
		}
	}
	t.Fatal("the quick start of the README has no pmo summary")
	return nil
}

func TestCLIExamplesRun(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "the examples are taken from a store in text form, as a newcomer makes it")
	blocks := markedBlocks(t, "CLI.md", cliExampleMarker)
	if len(blocks) < 2 {
		t.Fatalf("CLI.md marks %d examples to run, want the summary and the inbox", len(blocks))
	}
	dir := filepath.Join(t.TempDir(), "tides")
	if err := os.Mkdir(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	if r := run(dir, "", "git", "init", "-q"); r.code != 0 {
		t.Fatalf("git init: %s", r.err)
	}
	env := []string{pathWithPmo(t), "PMO_QUIET=1"}
	for _, s := range readmeUpToSummary(t) {
		if r := runEnv(dir, env, "sh", "-c", s.command); r.code != 0 {
			t.Fatalf("README quick start: $ %s\nexit %d\n%s", s.command, r.code, r.err)
		}
	}
	for _, block := range blocks {
		for _, s := range readmeSteps(t, append([]string{"$ pmo init"}, block...))[1:] {
			r := runEnv(dir, env, "sh", "-c", s.command)
			if r.code != 0 {
				t.Fatalf("CLI.md: $ %s\nexit %d\n%s", s.command, r.code, r.err)
			}
			if got, want := strings.TrimRight(r.out, "\n"), strings.Join(s.shows, "\n"); got != want {
				t.Errorf("CLI.md: $ %s\nthe example shows:\n%s\nthe command printed:\n%s", s.command, want, got)
			}
		}
	}
}
