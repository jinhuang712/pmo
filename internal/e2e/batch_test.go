package e2e

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// mixedCommands is 30 commands of every kind that a batch runs, each as a list of arguments.
func mixedCommands() [][]string {
	return [][]string{
		{"add", "module", "App", "--path", "docs/app"},
		{"add", "feature", "Push back", "--in", "app", "--priority", "P1", "--tag", "ux"},
		{"add", "feature", "Keep the context", "--in", "app", "--class", "magical", "--effort", "M"},
		{"add", "feature", "Sub feature", "--in", "push-back"},
		{"add", "checkpoint", "First checkpoint", "--in", "app"},
		{"link", "first-checkpoint", "delivers", "push-back"},
		{"link", "first-checkpoint", "delivers", "keep-the-context"},
		{"add", "issue", "It is slow", "--in", "app", "--summary", "very slow, says \"the user\""},
		{"add", "bug", "It crashes", "--priority", "P0"},
		{"tag", "it-crashes", "crash", "p0"},
		{"set", "sub-feature", "status=building", "summary=a sub feature"},
		{"move", "sub-feature", "--root"},
		{"add", "task", "Write tests", "--in", "sub-feature"},
		{"edit", "push-back", "--old", "x", "--new", "y"}, // replaced below: needs a body first
		{"set", "keep-the-context", "title=Keep the whole context"},
		{"rename", "keep-the-context", "keep-context"},
		{"untag", "push-back", "ux"},
		{"add", "doc", "Notes", "--path", "docs/app/NOTES.md", "--in", "app"},
		{"add", "section", "Intro", "--in", "notes", "--id", "notes-intro"},
		{"add", "section", "More", "--in", "notes", "--after", "notes-intro", "--id", "notes-more"},
		{"tag", "keep-context", "core"},
		{"unlink", "first-checkpoint", "delivers", "push-back"},
		{"link", "push-back", "relates", "keep-context"},
		{"set", "it-is-slow", "priority=P2", "effort=L"},
		{"move", "it-crashes", "--in", "app"},
		{"add", "feature", "Last one", "--tag", "late"},
		{"rm", "write-tests"},
		{"set", "last-one", "status=agreed"},
		{"rename", "last-one", "final-one", "--forget"},
		{"add", "task", "Quoted 'title' with \\ and $x"},
	}
}

// withBody replaces the command that needs a body with two that set and edit it.
func batchCommands() [][]string {
	var out [][]string
	for _, c := range mixedCommands() {
		if c[0] == "edit" {
			out = append(out, []string{"set", "push-back", "--body", "@body.md"}, []string{"edit", "push-back", "--old", "Needs the old text.", "--new", "Has the new text."})
			continue
		}
		out = append(out, c)
	}
	return out
}

// quote writes one argument so that the shell-like reader of batch gives it back.
func quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func batchText(cmds [][]string) string {
	var b strings.Builder
	b.WriteString("# a batch of mixed commands\n\n")
	for _, c := range cmds {
		for i, a := range c {
			if i > 0 {
				b.WriteByte(' ')
			}
			b.WriteString(quote(a))
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func TestBatchOfThirtyLandsAtomicallyAndEqualsOneByOne(t *testing.T) {
	t.Parallel()
	cmds := batchCommands()
	if len(cmds) < 30 {
		t.Fatalf("only %d commands", len(cmds))
	}
	one := newProject(t)
	one.write("body.md", "Needs the old text.\n")
	var want strings.Builder
	for _, c := range cmds {
		want.WriteString(one.pmoOK(c...))
	}

	batch := newProject(t)
	batch.write("body.md", "Needs the old text.\n")
	r := batch.pmoIn(batchText(cmds), "batch")
	if r.code != 0 {
		t.Fatalf("batch: exit %d\n%s", r.code, r.err)
	}
	if r.out != want.String() {
		t.Errorf("the batch printed:\n%s\nthe same commands one by one printed:\n%s", r.out, want.String())
	}
	if batch.storeText() != one.storeText() {
		t.Error("the store of the batch differs from the store of the commands one by one")
	}
	for _, doc := range one.docFiles() {
		if batch.read(doc) != one.read(doc) {
			t.Errorf("%s differs", doc)
		}
	}
	if got := batch.docFiles(); len(got) != len(one.docFiles()) || len(got) == 0 {
		t.Errorf("docs: %v", got)
	}
	if out := batch.pmoOK("check"); out != "" {
		t.Errorf("check: %q", out)
	}
	batch.pmoOK("render", "--check")
}

func TestBatchThatFailsWritesNothingAndNamesTheLine(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.add("feature", "Existing")
	p.add("screen", "Home")
	stored, screens := p.storeText(), p.read("UIUX.md")
	var lines []string
	for i := 1; i <= 30; i++ {
		lines = append(lines, fmt.Sprintf("add screen 'Item %d' --tag t%d", i, i))
	}
	lines[16] = "set no-such-item title=x" // line 17 of the batch
	r := p.pmoIn(strings.Join(lines, "\n")+"\n", "batch")
	if r.code != 1 || !strings.Contains(r.err, "line 17:") || !strings.Contains(r.err, "no item has the ID") ||
		r.out != "pmo: failed: line 17: no item has the ID \"no-such-item\"\n" {
		t.Fatalf("exit %d, stdout %q, stderr %q", r.code, r.out, r.err)
	}
	if p.storeText() != stored || p.read("UIUX.md") != screens {
		t.Error("a failed batch must write nothing")
	}
	// a line that breaks a rule of the preset names its line too, and the items before it are not kept
	r = p.pmoIn("add feature 'Fine'\nadd feature 'Bad' --class great\n", "batch")
	if r.code != 1 || !strings.Contains(r.err, "line 2:") || p.storeText() != stored {
		t.Errorf("rule: exit %d %q", r.code, r.err)
	}
	// a usage error is exit 2; so is a line that is not a command of a batch, and neither writes anything
	for text, line := range map[string]string{
		"add feature 'Alpha'\nadd\n":                         "line 2:",
		"add feature 'Alpha'\nshow existing\n":               "line 2:",
		"add feature 'unclosed\n":                            "line 1:",
		"add feature 'Alpha' --nope\n":                       "line 1:",
		"add feature 'Alpha' --body -\n":                     "--body @<file>",
		"add feature Alpha\nedit existing --old - --new x\n": "line 2:",
	} {
		r := p.pmoIn(text, "batch")
		if r.code != 2 || !strings.Contains(r.err, line) || p.storeText() != stored {
			t.Errorf("%q: exit %d %q, want exit 2 mentioning %q", text, r.code, r.err, line)
		}
	}
}

func TestBatchLaterLinesUseEarlierItemsAndQuoting(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	text := strings.Join([]string{
		"# comment",
		"",
		"add feature 'It''s one' --summary \"say \\\"hi\\\" \\\\ there\"",
		"add feature Two\\ words --id two-words",
		`add task "double 'single' inside" --in its-one`,
		"  set   two-words   summary=\"a   b\"  ",
		"link its-one blocks two-words",
	}, "\n")
	r := p.pmoIn(text, "batch")
	if r.code != 0 {
		t.Fatalf("exit %d\n%s", r.code, r.err)
	}
	lines := strings.Split(strings.TrimSpace(r.out), "\n")
	if len(lines) != 5 || lines[0] != "its-one  idea  Its one" || lines[1] != "two-words  idea  Two words" ||
		lines[2] != "double-single-inside  idea  double 'single' inside" || lines[4] != "its-one blocks two-words" {
		t.Errorf("output:\n%s", r.out)
	}
	if out := p.pmoOK("show", "its-one"); !strings.Contains(out, `summary:  say "hi" \ there`) {
		t.Errorf("show:\n%s", out)
	}
	if out := p.pmoOK("show", "two-words"); !strings.Contains(out, "summary:  a   b") {
		t.Errorf("show:\n%s", out)
	}
	// stdin is the batch's, so a body comes from a file
	p.write("b.md", "Body from a file.\n")
	if r := p.pmoIn("add feature 'With body' --body @b.md\n", "batch"); r.code != 0 {
		t.Errorf("--body @file in a batch: %d %s", r.code, r.err)
	}
	if r := p.pmoIn("", "batch"); r.code != 0 || r.out != "" {
		t.Errorf("an empty batch: %d %q", r.code, r.out)
	}
}

func TestBatchBodyMayNameAnItemOfALaterLine(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.write("first.md", "Read [[second-thing]] and [[third]] first.\n")
	p.write("edit.md", "And [[fourth-thing]].\n")
	r := p.pmoIn(strings.Join([]string{
		"add feature 'First thing' --body @first.md",
		"add feature 'Second thing'",
		"add feature 'Third thing' --id third-thing",
		"set second-thing --body @edit.md",
		"add feature 'Fourth thing'",
	}, "\n")+"\n", "batch")
	if r.code != 0 {
		t.Fatalf("exit %d\n%s", r.code, r.err)
	}
	// the short form of an ID is written in full, as it is outside a batch
	if out := p.pmoOK("show", "first-thing"); !strings.Contains(out, "Read [[second-thing]] and [[third-thing]] first.") {
		t.Errorf("show:\n%s", out)
	}
	if out := p.pmoOK("show", "fourth-thing"); !strings.Contains(out, "second-thing") {
		t.Errorf("the later item must know who names it:\n%s", out)
	}
	if out := p.pmoOK("check"); out != "" {
		t.Errorf("check: %s", out)
	}
	// an item that no line makes is refused at the line that named it, and nothing is written
	stored := p.storeText()
	p.write("bad.md", "Read [[no-such-thing]].\n")
	r = p.pmoIn("add feature 'Fifth thing'\nadd feature 'Sixth thing' --body @bad.md\nadd feature 'Seventh thing'\n", "batch")
	if r.code != 1 || !strings.Contains(r.err, "line 2:") || !strings.Contains(r.err, "[[no-such-thing]]") || p.storeText() != stored {
		t.Errorf("exit %d, stderr %q", r.code, r.err)
	}
	// outside a batch a body is checked at once, as before
	if r := p.pmo("add", "feature", "Eighth thing", "--body", "@bad.md"); r.code != 1 || !strings.Contains(r.err, "[[no-such-thing]]") {
		t.Errorf("one command: exit %d, stderr %q", r.code, r.err)
	}
}

// A body that names an item no line makes is refused at its line even when a later line renames or merges the item
// that holds it, and nothing is written. A body whose item is renamed and whose target a later line makes is taken.
func TestBatchFollowsABodyThroughARenameOrAMerge(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoOK("add", "feature", "Keeper")
	stored := p.storeText()
	add := `{"cmd":"add","args":["feature","One","--id","one"],"body":"See [[missing-target]]."}`
	for name, next := range map[string]string{
		"rename":          `{"cmd":"rename","args":["one","two"]}`,
		"rename --forget": `{"cmd":"rename","args":["--forget","one","two"]}`,
		"merge":           `{"cmd":"merge","args":["one","--into","keeper"]}`,
	} {
		r := p.pmoIn(add+"\n"+next+"\n", "batch", "--jsonl")
		if r.code != 1 || !strings.Contains(r.err, "line 1:") || !strings.Contains(r.err, "[[missing-target]]") {
			t.Errorf("%s: exit %d, stderr %q", name, r.code, r.err)
		}
		if p.storeText() != stored {
			t.Fatalf("%s: a refused batch changed the store", name)
		}
	}
	ok := add + "\n" + `{"cmd":"rename","args":["one","two"]}` + "\n" + `{"cmd":"add","args":["feature","Later","--id","missing-target"]}` + "\n"
	if r := p.pmoIn(ok, "batch", "--jsonl"); r.code != 0 {
		t.Fatalf("exit %d\n%s", r.code, r.err)
	}
	if out := p.pmoOK("check"); out != "" {
		t.Errorf("check: %s", out)
	}
}

func TestBatchJSONLInlineBody(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	in := strings.Join([]string{
		`{"cmd":"add","args":["feature","Alpha","--status","agreed"],"body":"Line 1\n\nSee [[beta]]."}`,
		"",
		`{"cmd":"add","args":["feature","Beta","--body","-"],"body":"Beta line 1\nBeta line 2"}`,
		`{"cmd":"set","args":["beta","summary=updated"],"body":"New\nMultiline\nBody"}`,
		`{"cmd":"edit","args":["alpha","--old","Line 1\n\nSee [[beta]].","--new","Edited line 1\n\nSee [[beta]]."]}`,
	}, "\n") + "\n"
	out := p.pmoInOK2(in, "batch", "--jsonl", "--json")
	var results []string
	if err := json.Unmarshal([]byte(out), &results); err != nil || len(results) != 4 {
		t.Fatalf("batch --jsonl --json: %v %q", err, out)
	}
	if s := p.pmoOK("show", "alpha"); !strings.Contains(s, "Edited line 1\n\nSee [[beta]].") {
		t.Errorf("alpha body:\n%s", s)
	}
	if s := p.pmoOK("show", "beta"); !strings.Contains(s, "New\nMultiline\nBody") || !strings.Contains(s, "updated") {
		t.Errorf("beta:\n%s", s)
	}
	checkBatchJSONLErrors(t, p)
}

func checkBatchJSONLErrors(t *testing.T, p *project) {
	t.Helper()
	before := p.storeText()
	for _, tc := range []struct{ in, want string }{
		{`{"cmd":"show","args":["alpha"]}`, "line 1:"},
		{`{"cmd":"add","args":["feature","G"],"unknown":1}`, "line 1:"},
		{`{"cmd":"tag","args":["alpha","ui"],"body":"x"}`, "only add and set take body"},
		{`{"cmd":"add","args":["feature","Bad"],"body":"See [[missing-item]]"}`, "line 1:"},
	} {
		r := p.pmoIn(tc.in+"\n", "batch", "--jsonl")
		if r.code == 0 || !strings.Contains(r.err, tc.want) || p.storeText() != before {
			t.Errorf("%q: exit %d %q", tc.in, r.code, r.err)
		}
	}
}
