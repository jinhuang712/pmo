package e2e

import (
	"os"
	"strings"
	"testing"
)

// TestBatchHelpExampleRuns runs the example of --jsonl that the help of batch shows, as a person would paste it into a
// shell, so that the example cannot go stale, and finds it in CLI.md too: a long text with quotes and apostrophes reaches the store as it stands.
func TestBatchHelpExampleRuns(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	help := p.pmoOK("help", "batch")
	_, example, ok := strings.Cut(help, "\n  pmo batch --jsonl <<'EOF'\n")
	if !ok {
		t.Fatalf("the help of batch shows no here-document of --jsonl:\n%s", help)
	}
	example, _, ok = strings.Cut(example, "\n  EOF\n")
	if !ok {
		t.Fatalf("the example of batch has no end:\n%s", help)
	}
	root, err := os.OpenRoot(moduleRootOrFail(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	cli, err := root.ReadFile("CLI.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(cli), "  pmo batch --jsonl <<'EOF'\n"+example+"\n  EOF\n") {
		t.Errorf("CLI.md does not show the example of the help of batch:\n%s", example)
	}
	var script strings.Builder
	script.WriteString("pmo batch --jsonl <<'EOF'\n")
	for line := range strings.SplitSeq(example, "\n") {
		script.WriteString(strings.TrimPrefix(line, "  ") + "\n")
	}
	script.WriteString("EOF\n")
	if r := runEnv(p.dir, []string{pathWithPmo(t)}, "sh", "-c", script.String()); r.code != 0 {
		t.Fatalf("the example of the help of batch fails:\n%s\nexit %d\n%s%s", script.String(), r.code, r.out, r.err)
	}
	got := p.pmoOK("show", "parser-edge", "--select", "title,summary,body")
	want := "parser-edge  1  issue\n" +
		"title:    The parser's \"edge\" case\n" +
		"summary:  it's \"quoted\" and long\n" +
		"\nLine one.\n\nIt's line two.\n"
	if got != want {
		t.Errorf("what the example wrote:\n%s\nwant:\n%s", got, want)
	}
}
