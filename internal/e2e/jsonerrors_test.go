package e2e

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"
)

// failure is the error object of a failure under --json.
type failure struct {
	Code    string `json:"code"`
	Exit    int    `json:"exit"`
	Message string `json:"message"`
	Line    int    `json:"line"`
	Close   []struct {
		ID, Number, Title string
	} `json:"close"`
	Refused []struct {
		ID, Message string
	} `json:"refused"`
}

// wantFailure holds that a run failed with the exit code, and that its stderr is the one line of JSON that says the
// code, and nothing else. It returns the object.
func wantFailure(t *testing.T, r result, exit int, code string) failure {
	t.Helper()
	if r.code != exit {
		t.Fatalf("exit %d, want %d (stderr %q)", r.code, exit, r.err)
	}
	if r.out != "" {
		t.Errorf("a failure wrote to stdout: %q", r.out)
	}
	line := strings.TrimSuffix(r.err, "\n")
	var wrapper map[string]json.RawMessage
	if strings.Contains(line, "\n") || json.Unmarshal([]byte(line), &wrapper) != nil || len(wrapper) != 1 {
		t.Fatalf("stderr is not one line with one object %q: %q", "error", r.err)
	}
	var f failure
	if err := json.Unmarshal(wrapper["error"], &f); err != nil {
		t.Fatalf("stderr: %v: %q", err, r.err)
	}
	if f.Code != code || f.Exit != exit || f.Message == "" {
		t.Fatalf("error %+v, want code %s exit %d with a message (stderr %q)", f, code, exit, r.err)
	}
	if strings.HasPrefix(f.Message, "pmo: ") {
		t.Errorf("the message keeps its prefix: %q", f.Message)
	}
	return f
}

// jsonProject is a project with two items whose IDs start the same.
func jsonProject(t *testing.T) *project {
	t.Helper()
	p := newProject(t)
	p.add("task", "Alpha", "--id", "alpha")
	p.add("task", "Alpine", "--id", "alpine")
	return p
}

func TestAFailureIsOneLineOfJSONWithTheFlag(t *testing.T) {
	t.Parallel()
	p := jsonProject(t)

	f := wantFailure(t, p.pmo("show", "alpah", "--json"), 1, "not-found")
	if f.Message != `no item has the ID "alpah"` || len(f.Close) != 1 || f.Close[0].ID != "alpha" || f.Close[0].Number != "1" || f.Close[0].Title != "Alpha" {
		t.Errorf("not-found: %+v", f)
	}

	f = wantFailure(t, p.pmo("--json", "show", "al"), 1, "ambiguous")
	if f.Message != `"al" fits several items; give more of the ID` || len(f.Close) != 2 || f.Close[1].ID != "alpine" || f.Close[1].Number != "2" {
		t.Errorf("ambiguous: %+v", f)
	}

	f = wantFailure(t, p.pmo("link", "alpha", "delivers", "alpine", "--json"), 1, "refused")
	if len(f.Refused) != 1 || f.Refused[0].ID != "alpha" || !strings.Contains(f.Refused[0].Message, "delivers links may start only at") ||
		f.Message != "refused: alpha: "+f.Refused[0].Message {
		t.Errorf("refused: %+v", f)
	}

	// a failure that is none of the others
	f = wantFailure(t, p.pmo("add", "task", "--json", "!"), 1, "failed")
	if !strings.Contains(f.Message, "no ID can be made") {
		t.Errorf("failed: %+v", f)
	}
}

func TestEveryUsageErrorIsSaidAsJSON(t *testing.T) {
	t.Parallel()
	p := jsonProject(t).inProcess()
	for _, args := range [][]string{
		{"nosuchcommand", "--json"},
		{"--json", "nosuchcommand"},
		{"show", "--nosuchflag", "--json"},
		{"show", "--json"},
		{"--json", "list", "extra"},
		{"set", "alpha", "--json", "nonsense"},
		{"--json"},
		{"--json=true", "list", "--bogus"},
	} {
		wantFailure(t, p.pmo(args...), 2, "usage")
	}
}

func TestTheFlagIsReadOnlyWhereItIsAFlag(t *testing.T) {
	t.Parallel()
	p := jsonProject(t).inProcess()
	for _, args := range [][]string{
		{"show", "zzz"},
		{"show", "zzz", "--json=false"},
		{"show", "--", "--json"},
	} {
		r := p.pmo(args...)
		if r.code != 1 || !strings.HasPrefix(r.err, "pmo: no item has the ID ") {
			t.Errorf("pmo %v: %+v", args, r)
		}
	}
	wantFailure(t, p.pmo("show", "zzz", "--json=true"), 1, "not-found")
}

// Without --json the text of a failure lists the items that are close, and only those, and says the cause last. stdout
// says in one line that the command failed and why.
func TestTheTextOfAFailureWithoutTheFlag(t *testing.T) {
	t.Parallel()
	p := jsonProject(t)
	for _, c := range []struct {
		args []string
		code int
		err  string
		out  string
	}{
		{[]string{"show", "zzz"}, 1, "pmo: no item has the ID \"zzz\"\n", "pmo: failed: no item has the ID \"zzz\"\n"},
		{
			[]string{"show", "alpah"},
			1, "pmo: close to \"alpah\":\n  alpha  1  Alpha\nno item has the ID \"alpah\"\n",
			"pmo: failed: no item has the ID \"alpah\"\n",
		},
		{
			[]string{"show", "al"},
			1, "pmo: close to \"al\":\n  alpha  1  Alpha\n  alpine  2  Alpine\n\"al\" fits several items; give more of the ID\n",
			"pmo: failed: \"al\" fits several items; give more of the ID\n",
		},
		{
			[]string{"link", "alpha", "delivers", "alpine"},
			1, "pmo: refused: alpha: link delivers alpine: delivers links may start only at: checkpoint\n",
			"pmo: failed: refused: alpha: link delivers alpine: delivers links may start only at: checkpoint\n",
		},
		{[]string{"show", "--nosuchflag"}, 2, "pmo: show: unknown flag --nosuchflag\n", "pmo: failed: show: unknown flag --nosuchflag\n"},
		{
			[]string{"nosuchcommand"},
			2, "pmo: unknown command \"nosuchcommand\"; run `pmo help`\n",
			"pmo: failed: unknown command \"nosuchcommand\"; run `pmo help`\n",
		},
	} {
		if r := p.pmo(c.args...); r.code != c.code || r.err != c.err || r.out != c.out {
			t.Errorf("pmo %v: %+v, want exit %d, stderr %q and stdout %q", c.args, r, c.code, c.err, c.out)
		}
	}
	checkBodyRefFailure(t, p)
	if r := p.pmo(); r.code != 2 || !strings.HasPrefix(r.err, "usage: pmo ") || r.out != "pmo: failed: no command given; run `pmo help`\n" {
		t.Errorf("pmo with no command: %+v", r)
	}
	if r := p.pmoIn("set alpha bogus\n", "batch"); r.code != 2 || r.err != "pmo: line 1: set: expected <field>=<value>, found \"bogus\"\n" ||
		r.out != "pmo: failed: line 1: set: expected <field>=<value>, found \"bogus\"\n" {
		t.Errorf("batch: %+v", r)
	}
}

// A failure says why on stdout too, for an agent that throws stderr away: one line, however many lines stderr has. With
// --json stdout stays empty, since a script reads it, and stderr is the one line of JSON.
func TestAFailureSaysWhyOnStdout(t *testing.T) {
	t.Parallel()
	p := jsonProject(t)
	p.add("doc", "First", "--path", "docs/first.md")
	before := p.storeText()
	for _, c := range []struct {
		what  string
		args  []string
		code  int
		out   string
		jcode string
	}{
		{"a usage error", []string{"set", "alpha"}, 2, "pmo: failed: set: nothing to change; give <field>=<value>, --body or --append\n", "usage"},
		{
			"a refused write of two rules",
			[]string{"add", "doc", "Second", "--path", "docs/first.md"},
			1,
			"pmo: failed: refused: first: path docs/first.md is held by first, second; refused: second: path docs/first.md is held by first, second\n", "refused",
		},
		{
			"a value ruled out, in a dry run",
			[]string{"set", "alpha", "status=bogus", "--dry-run"},
			1,
			"pmo: failed: status \"bogus\" is not one of: idea, agreed, specced, building, claimed, on-hold, halted, verified, not-planned, archived\n", "failed",
		},
	} {
		if r := p.pmo(c.args...); r.code != c.code || r.out != c.out {
			t.Errorf("%s: exit %d, stdout %q, want exit %d and %q", c.what, r.code, r.out, c.code, c.out)
		}
		wantFailure(t, p.pmo(append(c.args, "--json")...), c.code, c.jcode)
	}
	r := p.pmoIn("add task One --id one\nset alpha status=bogus\n", "batch")
	if r.code != 1 || r.out != "pmo: failed: line 2: status \"bogus\" is not one of: idea, agreed, specced, building, claimed, on-hold, halted, verified, not-planned, archived\n" {
		t.Errorf("a batch whose second line fails: exit %d, stdout %q, stderr %q", r.code, r.out, r.err)
	}
	wantFailure(t, p.pmoIn("add task One --id one\nset alpha status=bogus\n", "batch", "--json"), 1, "failed")
	if p.storeText() != before {
		t.Error("a failure wrote the store")
	}
}

// An ID that fits no item is not-found whichever command looked for it: the kind of the error survives the commands
// that say it in their own words.
func TestNotFoundSurvivesEveryCommandThatLooksUpAnID(t *testing.T) {
	t.Parallel()
	p := jsonProject(t).inProcess()
	for _, args := range [][]string{
		{"show", "nope"},
		{"set", "nope", "title=X"},
		{"edit", "nope", "--old", "a", "--new", "b"},
		{"rm", "nope"},
		{"rename", "nope", "other"},
		{"move", "nope", "--in", "alpha"},
		{"move", "alpha", "--in", "nope"},
		{"link", "nope", "blocks", "alpha"},
		{"link", "alpha", "blocks", "nope"},
		{"unlink", "alpha", "blocks", "nope"},
		{"merge", "nope", "--into", "alpha"},
		{"merge", "alpha", "--into", "nope"},
		{"tag", "nope", "later"},
		{"order", "nope", "alpha"},
		{"plan", "nope", "--in", "alpha"},
		{"list", "--in", "nope"},
		{"tree", "--in", "nope"},
		{"attach", "nope", "x.png"},
	} {
		r := p.pmo(append(args, "--json")...)
		if r.code != 1 || !strings.Contains(r.err, `"code":"not-found"`) {
			t.Errorf("pmo %v: %+v", args, r)
		}
	}
}

func TestABatchLineSaysItsNumberInTheError(t *testing.T) {
	t.Parallel()
	p := jsonProject(t)
	before := p.storeText()

	f := wantFailure(t, p.pmoIn("set alpha title=Fine\n\n# a comment\nset nope title=X\n", "batch", "--json"), 1, "not-found")
	if f.Line != 4 || f.Message != `no item has the ID "nope"` || len(f.Close) != 0 {
		t.Errorf("a line that names no item: %+v", f)
	}
	f = wantFailure(t, p.pmoIn("set alpha bogus\n", "batch", "--json"), 2, "usage")
	if f.Line != 1 || strings.Contains(f.Message, "line 1") {
		t.Errorf("a line that cannot be read: %+v", f)
	}
	f = wantFailure(t, p.pmoIn("link alpha delivers alpine\n", "--json", "batch"), 1, "refused")
	if f.Line != 1 || len(f.Refused) != 1 {
		t.Errorf("a line that the rules refuse: %+v", f)
	}
	f = wantFailure(t, p.pmoIn("{\"cmd\":\"set\",\"args\":[\"nope\",\"title=X\"]}\n", "batch", "--jsonl", "--json"), 1, "not-found")
	if f.Line != 1 {
		t.Errorf("a jsonl line: %+v", f)
	}
	f = wantFailure(t, p.pmoIn("show alpha\n", "batch", "--json"), 2, "usage")
	if f.Line != 1 {
		t.Errorf("a command a batch does not run: %+v", f)
	}
	if p.storeText() != before {
		t.Error("a failed batch changed the store")
	}
	// no JSON, no field: the text keeps its line number in the message
	if r := p.pmoIn("set nope title=X\n", "batch"); r.code != 1 || r.err != "pmo: line 1: no item has the ID \"nope\"\n" {
		t.Errorf("text mode: %+v", r)
	}
}

func TestNoStoreIsSaidAsNoStore(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "runs in an empty directory with no project store")
	r := run(t.TempDir(), "", pmoBin, "list", "--json")
	f := wantFailure(t, r, 1, "no-store")
	if !strings.Contains(f.Message, "no project.pmo") {
		t.Errorf("no-store: %+v", f)
	}
}

// packedProject is a project whose store is packed, in whatever form the run gives it.
func packedProject(t *testing.T) *project {
	t.Helper()
	p := jsonProject(t)
	if !packedRun() {
		p.pmoOK("upgrade")
	}
	return p
}

func TestADamagedStoreIsSaidAsDamagedAndRecoveryCommandsWork(t *testing.T) {
	t.Parallel()
	p := packedProject(t)
	good := p.read("project.pmo")
	p.write("project.pmo", flipAt(good, 6))

	for _, args := range [][]string{{"check"}, {"text"}, {"list"}, {"show", "alpha"}, {"add", "task", "X"}} {
		f := wantFailure(t, p.pmo(append(args, "--json")...), 1, "damaged")
		if !strings.Contains(f.Message, "pack: header: ") {
			t.Errorf("pmo %v: the message does not name the part: %+v", args, f)
		}
		// and in text it is the same words
		r := p.pmo(args...)
		if r.code != 1 || r.err != "pmo: "+f.Message+"\n" {
			t.Errorf("pmo %v: text %+v, json message %q", args, r, f.Message)
		}
	}
	// the commands that need no store, or that read git, go on
	for _, args := range [][]string{{"help"}, {"version"}, {"conflicts"}, {"help", "check"}} {
		if r := p.pmo(args...); r.code != 0 || r.err != "" || r.out == "" {
			t.Errorf("pmo %v on a damaged store: %+v", args, r)
		}
	}
	if p.read("project.pmo") != flipAt(good, 6) {
		t.Error("a command changed the damaged file")
	}
}

// A store of a newer format is named by version: help and version work, check and text say what the file is.
func TestAStoreOfANewerFormatIsNamed(t *testing.T) {
	t.Parallel()
	p := jsonProject(t)
	if packedRun() {
		b := []byte(p.read("project.pmo"))
		b[4] = 9
		p.write("project.pmo", string(b))
	} else {
		p.write("project.pmo", regexp.MustCompile(`^pmo \d+\n`).ReplaceAllString(p.read("project.pmo"), "pmo 9\n"))
	}
	for _, args := range [][]string{{"help"}, {"version"}, {"conflicts"}} {
		if r := p.pmo(args...); r.code != 0 || r.err != "" {
			t.Errorf("pmo %v on a newer store: %+v", args, r)
		}
	}
	for _, args := range [][]string{{"check"}, {"list"}} {
		r := p.pmo(args...)
		if r.code != 1 || !strings.Contains(r.err, "9") || !strings.Contains(r.err, "format") {
			t.Errorf("pmo %v on a newer store: %+v", args, r)
		}
	}
	// text prints a text store, whatever its version, and names the version of a packed one
	r := p.pmo("text")
	if packedRun() {
		if r.code != 1 || !strings.Contains(r.err, "the format is 9") {
			t.Errorf("text of a newer packed store: %+v", r)
		}
	} else if r.code != 0 || !strings.HasPrefix(r.out, "pmo 9\n") {
		t.Errorf("text of a newer text store: %+v", r)
	}
	wantFailure(t, p.pmo("check", "--json"), 1, map[bool]string{true: "damaged", false: "failed"}[packedRun()])
}

// unmergedProject is a project that git holds with an unmerged store.
func unmergedProject(t *testing.T) *project {
	t.Helper()
	p := newProject(t)
	p.pmoOK("add", "feature", "Base", "--id", "base")
	p.git("add", "-A")
	p.git("commit", "-qm", "base")
	p.git("checkout", "-qb", "other")
	p.pmoOK("set", "base", "title=Theirs")
	p.git("commit", "-qam", "theirs")
	p.git("checkout", "-q", "-")
	p.pmoOK("set", "base", "title=Ours")
	p.git("commit", "-qam", "ours")
	if r := run(p.dir, "", "git", "merge", "-q", "other"); r.code == 0 {
		t.Fatal("the merge was meant to conflict")
	}
	return p
}

func TestAnUnmergedStoreIsSaidAsUnmergedAndConflictsWorks(t *testing.T) {
	t.Parallel()
	p := unmergedProject(t)
	f := wantFailure(t, p.pmo("upgrade", "--json"), 1, "unmerged")
	if !strings.Contains(f.Message, "unmerged; finish the merge") {
		t.Errorf("unmerged: %+v", f)
	}
	for _, args := range [][]string{{"conflicts"}, {"conflicts", "--json"}, {"help"}, {"version"}} {
		if r := p.pmo(args...); r.code != 0 || r.out == "" {
			t.Errorf("pmo %v on an unmerged store: %+v", args, r)
		}
	}
	// the store is damaged as well as unmerged: git still holds the three versions, so conflicts still lists
	p.write("project.pmo", "not a store\n")
	if r := p.pmo("conflicts"); r.code != 0 || !strings.Contains(r.out, "is unmerged in git") {
		t.Errorf("conflicts on an unmerged store that cannot be read: %+v", r)
	}
	if r := p.pmo("check"); r.code != 1 || !strings.Contains(r.err, "project.pmo") {
		t.Errorf("check on an unmerged store that cannot be read: %+v", r)
	}
}

// What check and render --check find is a report: the exit code is 4, with or without the flag, and stderr has no error.
func TestAReportIsNotAnError(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.add("design", "A rule", "--id", "rule")
	p.write("DESIGNS.md", "changed by hand\n")
	for _, args := range [][]string{{"render", "--check"}, {"render", "--check", "--json"}} {
		r := p.pmo(args...)
		if r.code != 4 || strings.Contains(r.err, `"error"`) {
			t.Errorf("pmo %v: %+v", args, r)
		}
	}
	for _, args := range [][]string{{"help", "show", "--json"}, {"show", "--help", "--json"}} {
		if r := p.pmo(args...); r.code != 0 || r.err != "" || r.out == "" {
			t.Errorf("pmo %v: %+v", args, r)
		}
	}
}

// A body that names an item not yet added says so on its last line, with how two items that name each other are added
// and how a reference is quoted as text; both ways work.
func checkBodyRefFailure(t *testing.T, p *project) {
	t.Helper()
	r := p.pmoIn("See [[alpah]].", "add", "task", "Gamma", "--body", "-")
	lines := strings.Split(strings.TrimSuffix(r.err, "\n"), "\n")
	last := lines[len(lines)-1]
	if r.code != 1 || lines[0] != `pmo: close to "alpah":` || !strings.HasPrefix(last, `in the body, [[alpah]]: no item has the ID "alpah"; `) ||
		!strings.Contains(last, "one batch") || !strings.Contains(last, "code span") {
		t.Errorf("a body that names an item not yet added: %+v", r)
	}
	p.pmoIn("Quoted: `[[nope]]`.", "add", "task", "Quoted", "--id", "quoted", "--body", "-")
	p.pmoIn(`{"cmd":"add","args":["task","Ping","--id","ping"],"body":"[[pong]]"}
{"cmd":"add","args":["task","Pong","--id","pong"],"body":"[[ping]]"}
`, "batch", "--jsonl")
	if !strings.Contains(p.pmoOK("show", "quoted"), "`[[nope]]`") || !strings.Contains(p.pmoOK("show", "ping"), "pong") {
		t.Errorf("a quoted reference and two items that name each other:\n%s", p.pmoOK("list"))
	}
}
