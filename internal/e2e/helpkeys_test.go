package e2e

import (
	"bytes"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// keyCase is one run of a command with --json, and what the run needs: the words of the command, stdin, and the
// commands that make the store ready first. A command has one case for each shape of its result.
type keyCase struct {
	args  []string
	stdin string
	prep  [][]string
	// fresh runs the command in an empty git repository, where no store is yet.
	fresh bool
	// inProc runs an isolated CLI contract. Reads can share the fixture. Writes still get a private copy.
	// Cases involving paths, stdin, executable identity, Git or HOME use the real binary.
	inProc bool
}

// keyCases are the runs of every command that `pmo help --json` lists, on the project of termFixture, with its items.
// A prep of upgrade makes the store format 2, which a value on a link, a role of a file, the settings of the docs and
// those of the design need.
var keyCases = map[string][]keyCase{
	"init":   {{args: []string{"init"}, fresh: true}},
	"add":    {{args: []string{"add", "task", "Another", "--id", "another", "--in", "ff"}, inProc: true}},
	"set":    {{args: []string{"set", "tt", "summary=hi"}, inProc: true}},
	"edit":   {{args: []string{"edit", "tt", "--old", "hello", "--new", "bye"}, inProc: true}},
	"import": {{args: []string{"import", "why.md"}}},
	"rename": {{args: []string{"rename", "tt", "tt-new"}, inProc: true}},
	"move":   {{args: []string{"move", "t2", "--before", "tt"}, inProc: true}},
	"order":  {{args: []string{"order", "tt", "t2"}, inProc: true}},
	"plan":   {{args: []string{"plan", "tt", "--in", "cc"}, inProc: true}, {args: []string{"plan", "tt", "--in", "cc", "--changes"}, inProc: true}},
	"link": {
		{args: []string{"link", "dec", "shapes", "des"}, inProc: true},
		{args: []string{"link", "cc", "must-pass", "ee", "result=met"}, inProc: true, prep: [][]string{{"upgrade"}}},
	},
	"unlink": {{args: []string{"unlink", "cc", "must-pass", "ts"}, inProc: true}},
	"merge":  {{args: []string{"merge", "t2", "--into", "tt"}, inProc: true}},
	"tag": {
		{args: []string{"tag", "tt", "newtag"}, inProc: true},
		{args: []string{"tag", "--rename", "tagged", "renamed"}, inProc: true},
	},
	"untag": {
		{args: []string{"untag", "tt", "tagged"}, inProc: true},
		{args: []string{"untag", "--everywhere", "tagged"}, inProc: true},
	},
	"attach": {
		{args: []string{"attach", "tt", "why.md"}},
		{args: []string{"attach", "tt", "why.md", "--role", "prototype"}, prep: [][]string{{"upgrade"}}},
	},
	"detach": {{args: []string{"detach", "tt", "notes.md"}}},
	"rm":     {{args: []string{"rm", "bb"}, inProc: true}},
	"batch":  {{args: []string{"batch"}, stdin: "add task Batched --id batched\n"}},
	"show": {
		{args: []string{"show", "tt"}, inProc: true},
		{args: []string{"show", "tt", "t2"}, inProc: true},
		{args: []string{"show", "tt", "--at", "HEAD"}},
	},
	"list": {
		{args: []string{"list"}, inProc: true},
		{args: []string{"list", "--count"}, inProc: true},
		{args: []string{"list", "--by", "kind"}, inProc: true},
		{args: []string{"list", "--from", "c2", "--follow", "owns", "--depth", "1"}, inProc: true},
	},
	"tree": {
		{args: []string{"tree"}, inProc: true},
		{args: []string{"tree", "--count"}, inProc: true},
	},
	"find":    {{args: []string{"find", "hello"}, inProc: true}},
	"history": {{args: []string{"history", "tt"}}},
	"diff":    {{args: []string{"diff"}}},
	"summary": {{args: []string{"summary"}, inProc: true}},
	// dashboard --i18n-keys prints the catalog of words, whose keys are the words and no part of the result. It
	// ignores --json, so it has no case.
	"dashboard": {{args: []string{"dashboard"}}},
	"render": {
		{args: []string{"render"}},
		{args: []string{"render", "--check"}},
	},
	"docs": {
		{args: []string{"docs"}},
		{args: []string{"docs", "--unmanaged"}},
		{args: []string{"docs", "--write", "GOALS.md"}, prep: [][]string{{"upgrade"}}},
	},
	"uiux": {{args: []string{"uiux", "--base", "notes.md"}, prep: [][]string{{"upgrade"}}}},
	"check": {
		{args: []string{"check"}},
		{args: []string{"check", "tt"}},
		{args: []string{"check", "--reminders"}},
	},
	"conflicts": {{args: []string{"conflicts"}}},
	"upgrade":   {{args: []string{"upgrade"}}},
	"text":      {{args: []string{"text"}, inProc: true}},
	"replace":   {{args: []string{"replace", "project.pmo"}}},
	"version":   {{args: []string{"version"}}},
	"skills": {
		{args: []string{"skills"}},
		{args: []string{"skills", "install", "--dry-run"}},
	},
}

// keySkipped are the commands that have no case, and why.
var keySkipped = map[string]string{
	"merge-file":  "git runs it with the files of a merge, and it prints no result",
	"merge-doc":   "git runs it with the files of a merge, and it prints no result",
	"merge-attrs": "git runs it with the files of a merge, and it prints no result",
}

// helpedCommand is what `pmo help --json` says of a command that a test needs.
type helpedCommand struct {
	Name string
	Keys []string
}

// keyFixture is the project of termFixture, with a change after its commit, so that diff has lines to print. The reads
// run in the project, and git writes its index there while they do, so the copies for the writes come from a snapshot.
type keyFixture struct {
	exampleProject
	commands []helpedCommand
}

// helpedCommands reads what `pmo help --json` says of every command.
func helpedCommands(t *testing.T, p *project) []helpedCommand {
	t.Helper()
	var all struct{ Commands []helpedCommand }
	if err := json.Unmarshal([]byte(p.pmoOK("help", "--json")), &all); err != nil {
		t.Fatal(err)
	}
	return all.Commands
}

// newKeyFixture makes the project and reads what help says of every command.
func newKeyFixture(t *testing.T) *keyFixture {
	t.Helper()
	if !packedRun() {
		extended(t, "repeat the JSON key matrix on legacy projects")
	}
	p := termProject(t)
	p.git("add", "-A")
	p.git("commit", "-q", "-m", "fixture")
	p.pmoOK("set", "ff", "summary=changed after the commit")
	return &keyFixture{exampleProject: examplesFrom(t, p), commands: helpedCommands(t, p.inProcess())}
}

// emptyRepo is a git repository that has no store.
func emptyRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if r := run(dir, "", "git", "init", "-q", "--template="); r.code != 0 {
		t.Fatalf("git init: %s", r.err)
	}
	return dir
}

// pmoAt runs pmo in a folder, with a home folder of its own so that nothing reads or writes the real one.
func pmoAt(dir, stdin, home string, args ...string) result {
	cmd := startEnv(dir, stdin, []string{"HOME=" + home, "CLAUDE_CONFIG_DIR="}, pmoBin, args...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	return result{out: out.String(), err: errb.String(), code: exitCode(err)}
}

// ready gives the folder where a case runs, made ready: the project itself for a read, which changes nothing, and a
// copy of it for the rest. Use the expected risk: an error in help must not let a write change the shared project.
func (f *keyFixture) ready(t *testing.T, c keyCase) string {
	t.Helper()
	switch {
	case c.fresh:
		return emptyRepo(t)
	case wantRisk[c.args[0]] == "read" && len(c.prep) == 0:
		return f.p.dir
	}
	dir := f.copyOf(t)
	for _, step := range c.prep {
		if r := pmoAt(dir, "", t.TempDir(), step...); r.code != 0 {
			t.Fatalf("pmo %v: exit %d: %s", step, r.code, r.err)
		}
	}
	return dir
}

// runCase runs a case with --json and the extra arguments, in a folder that ready made.
func (f *keyFixture) runCase(t *testing.T, c keyCase, extra ...string) result {
	t.Helper()
	dir := f.ready(t, c)
	args := append(append(slices.Clone(c.args), "--json"), extra...)
	if c.inProc && c.stdin == "" && explicitTestBinary() == "" {
		return runCLI(dir, "", args...)
	}
	return pmoAt(dir, c.stdin, t.TempDir(), args...)
}

// resultKeys gives the top-level keys of an output that is an object, or an array of objects. Any other output has none.
func resultKeys(out string) []string {
	var keys []string
	add := func(o map[string]json.RawMessage) {
		for k := range o {
			if !slices.Contains(keys, k) {
				keys = append(keys, k)
			}
		}
	}
	var one map[string]json.RawMessage
	var many []map[string]json.RawMessage
	if json.Unmarshal([]byte(out), &one) == nil {
		add(one)
	} else if json.Unmarshal([]byte(out), &many) == nil {
		for _, o := range many {
			add(o)
		}
	}
	slices.Sort(keys)
	return keys
}

// eachCommand runs a test for every command that help lists, as a subtest. A command that has no case and no reason to
// have none fails the test, so that a new command cannot go unchecked.
func (f *keyFixture) eachCommand(t *testing.T, test func(t *testing.T, cmd helpedCommand, cases []keyCase)) {
	t.Helper()
	for _, cmd := range f.commands {
		cases, ok := keyCases[cmd.Name]
		if _, skipped := keySkipped[cmd.Name]; !ok && !skipped {
			t.Errorf("%s: help lists it, and no case runs it and no reason skips it", cmd.Name)
			continue
		}
		t.Run(cmd.Name, func(t *testing.T) {
			t.Parallel()
			test(t, cmd, cases)
		})
	}
}

// A command's JSON result has only the top-level keys that help declares for it, in each shape the command has.
func TestEveryKeyOfAJSONResultIsDeclaredInHelp(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	f.eachCommand(t, func(t *testing.T, cmd helpedCommand, cases []keyCase) {
		for _, c := range cases {
			r := f.runCase(t, c)
			if r.code != 0 && r.code != 4 {
				t.Errorf("pmo %v --json: exit %d: %s%s", c.args, r.code, r.out, r.err)
				continue
			}
			for _, k := range resultKeys(r.out) {
				if !slices.Contains(cmd.Keys, k) {
					t.Errorf("pmo %v --json has the key %q, which help does not declare: %v", c.args, k, cmd.Keys)
				}
			}
		}
	})
}

// Try the declared keys together. On a shape mismatch use the keys in
// the diagnostic to group the retry, then verify that selection for real.
func (f *keyFixture) refused(t *testing.T, c keyCase, keys []string) []string {
	t.Helper()
	if len(keys) == 0 {
		return nil
	}
	r := f.runCase(t, c, "--select", strings.Join(keys, ","))
	if r.code == 0 || r.code == 4 {
		return nil
	}
	m := selectKeysRe.FindStringSubmatch(r.out + r.err)
	if m == nil {
		return keys
	}
	offered := strings.Split(m[1], ", ")
	var retry, left []string
	for _, k := range keys {
		if slices.Contains(offered, k) {
			retry = append(retry, k)
		} else {
			left = append(left, k)
		}
	}
	if len(retry) == len(keys) {
		t.Errorf("%v rejected its listed keys %v: %s%s", c.args, keys, r.out, r.err)
		return keys
	}
	return append(left, f.refused(t, c, retry)...)
}

// Every key that help declares for a command is a key that --select takes on some shape of its result.
func TestSelectTakesEveryKeyThatHelpDeclares(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	f.eachCommand(t, func(t *testing.T, cmd helpedCommand, cases []keyCase) {
		left := slices.Clone(cmd.Keys)
		for _, c := range cases {
			left = f.refused(t, c, left)
		}
		if len(left) > 0 {
			t.Errorf("--select takes no shape of %s with the keys %v, which help declares", cmd.Name, left)
		}
	})
}

// selectKeysRe reads the keys that a usage error of --select names: those that the shape of the result can have.
var selectKeysRe = regexp.MustCompile(`the keys are ([a-z_, ]+)`)

// Every key that --select takes on a shape of a result is one that help declares: a usage error of --select names the
// keys of the shape it refused, and help lists them all.
func TestHelpDeclaresEveryKeyThatSelectTakes(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	f.eachCommand(t, func(t *testing.T, cmd helpedCommand, cases []keyCase) {
		if len(cmd.Keys) == 0 {
			return
		}
		for _, c := range cases {
			r := f.runCase(t, c, "--select", "no_such_key")
			m := selectKeysRe.FindStringSubmatch(r.out + r.err)
			if m == nil {
				continue // a shape that is no object, or a run that failed before it read --select
			}
			for k := range strings.SplitSeq(m[1], ", ") {
				if !slices.Contains(cmd.Keys, k) {
					t.Errorf("%s %v: --select takes %q, which help does not declare", cmd.Name, c.args, k)
				}
			}
		}
	})
}

// `pmo help <command> --json` and `pmo help --json` give the same keys, and the text of help says them on one line
// for a command that has keys, and says nothing for one that has none.
func TestHelpSaysTheKeysOfACommandInEveryForm(t *testing.T) {
	skipIfPacked(t, "help output does not depend on packed store")
	t.Parallel()
	p := newProject(t).inProcess()
	for _, cmd := range helpedCommands(t, p) {
		t.Run(cmd.Name, func(t *testing.T) {
			t.Parallel()
			checkCommandKeysHelp(t, p.withT(t), cmd)
		})
	}
}

func checkCommandKeysHelp(t *testing.T, p *project, cmd helpedCommand) {
	t.Helper()
	var one helpedCommand
	if err := json.Unmarshal([]byte(p.pmoOK("help", cmd.Name, "--json")), &one); err != nil {
		t.Fatal(err)
	}
	if one.Keys == nil || !slices.Equal(one.Keys, cmd.Keys) {
		t.Errorf("%s: help --json gives %v and help %s --json gives %v", cmd.Name, cmd.Keys, cmd.Name, one.Keys)
	}
	line := "result keys, of all its shapes: " + strings.Join(cmd.Keys, ", ") + "\n"
	if got := strings.Contains(p.pmoOK("help", cmd.Name), line); got != (len(cmd.Keys) > 0) {
		t.Errorf("%s: the text of help has the line %q: %v, and it has %d keys", cmd.Name, line, got, len(cmd.Keys))
	}
}
