package e2e

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// helpWords reads the commands, the terms and the values of the preset that help knows.
func helpWords(t *testing.T, p *project) (commands, words []string) {
	t.Helper()
	var all struct {
		Commands []struct{ Name string }
		Preset   struct {
			Statuses []struct{ Name string }
			Links    []struct{ Name string }
		}
		Terms []struct{ Name string }
	}
	if err := json.Unmarshal([]byte(p.pmoOK("help", "--json")), &all); err != nil {
		t.Fatal(err)
	}
	for _, c := range all.Commands {
		commands = append(commands, c.Name)
	}
	for _, s := range all.Preset.Statuses {
		words = append(words, s.Name)
	}
	for _, l := range all.Preset.Links {
		words = append(words, l.Name)
	}
	for _, term := range all.Terms {
		words = append(words, term.Name)
	}
	return commands, slices.DeleteFunc(words, func(w string) bool { return slices.Contains(commands, w) })
}

// Every level answers --help, and -h, with exit code 0: each command, in text and as JSON the same as help gives it,
// with the flag anywhere on the line, also where a flag waits for its value; each word of a project that is no
// command, a term, a status or a link type, as pmo help <word> prints it; and help itself.
func TestEveryLevelAnswersHelp(t *testing.T) {
	skipIfPacked(t, "help output does not depend on packed store")
	t.Parallel()
	p := newProject(t).inProcess()
	commands, words := helpWords(t, p)
	for _, name := range commands {
		t.Run("cmd-"+name, func(t *testing.T) {
			t.Parallel()
			checkCommandHelpLevel(t, p.withT(t), name)
		})
	}
	if len(words) < 30 {
		t.Fatalf("too few words: %v", words)
	}
	const chunkSize = 10
	for i := 0; i < len(words); i += chunkSize {
		chunk := words[i:min(i+chunkSize, len(words))]
		t.Run("word-"+chunk[0], func(t *testing.T) {
			t.Parallel()
			sub := p.withT(t)
			for _, w := range chunk {
				if got, want := sub.pmo(w, "--help"), sub.pmoOK("help", w); got.code != 0 || got.out != want {
					t.Errorf("pmo %s --help: %+v\nwant:\n%s", w, got, want)
				}
			}
		})
	}
	checkHelpLevelFlagForms(t, p)
}

func checkCommandHelpLevel(t *testing.T, p *project, name string) {
	t.Helper()
	for _, ask := range []string{"--help", "-h"} {
		if r := p.pmo(name, ask); r.code != 0 || !strings.HasPrefix(r.out, "usage: pmo "+name) {
			t.Errorf("pmo %s %s: %+v", name, ask, r)
		}
	}
	if got, want := p.pmoOK(name, "--help", "--json"), p.pmoOK("help", name, "--json"); got != want {
		t.Errorf("pmo %s --help --json:\n%s\nwant:\n%s", name, got, want)
	}
}

func checkHelpLevelFlagForms(t *testing.T, p *project) {
	t.Helper()
	for _, args := range [][]string{{"help", "--help"}, {"help", "terms", "--help"}, {"help", "plan", "-h"}} {
		if r := p.pmo(args...); r.code != 0 || !strings.HasPrefix(r.out, "usage: pmo help [<command> | <term>]\n") {
			t.Errorf("pmo %v: %+v", args, r)
		}
	}
	for _, args := range [][]string{{"list", "--status", "--help"}, {"plan", "ff", "--in", "--help"}, {"tree", "checkpoint", "--by", "-h"}} {
		if r := p.pmo(args...); r.code != 0 || !strings.HasPrefix(r.out, "usage: pmo "+args[0]) {
			t.Errorf("pmo %v: %+v", args, r)
		}
	}
	for _, args := range [][]string{{"-C", "--help"}, {"--select", "-h"}, {"--help"}} {
		if r := p.pmo(args...); r.code != 0 || !strings.HasPrefix(r.out, "usage: pmo [-C <dir>]") {
			t.Errorf("pmo %v: %+v", args, r)
		}
	}
	if r := p.pmo("--json", "-C", "--help"); r.code != 0 || !strings.HasPrefix(r.out, `{"commands":[`) {
		t.Errorf("pmo --json -C --help: %+v", r)
	}
}

// Help is answered before any word of the line is read, so no word takes it as its value and nothing is changed: a
// field of set followed by --help gives the help of set and leaves the store as it was.
func TestHelpChangesNothingWhereAWordWaitsForAValue(t *testing.T) {
	skipIfPacked(t, "help output does not depend on packed store")
	t.Parallel()
	p := newProject(t)
	p.pmoOK("add", "feature", "F", "--id", "ff")
	before := p.pmoOK("text")
	for _, args := range [][]string{{"set", "ff", "--title", "--help"}, {"set", "ff", "title", "--help"}, {"set", "ff", "--status", "--help"}, {"set", "ff", "--priority", "-h"}, {"add", "task", "--title", "--help"}} {
		if r := p.pmo(args...); r.code != 0 || !strings.HasPrefix(r.out, "usage: pmo "+args[0]) {
			t.Errorf("pmo %v: %+v", args, r)
		}
	}
	// help before a command reads the word asked about and leaves out the rest of the line, which it never runs
	for _, args := range [][]string{{"--help", "set", "ff", "title=x"}, {"-C", "--help", "set", "ff", "title=x"}, {"-h", "plan", "ff", "--in", "cc"}} {
		want := "usage: pmo " + args[slices.IndexFunc(args, func(a string) bool { return a == "set" || a == "plan" })]
		if r := p.pmo(args...); r.code != 0 || !strings.HasPrefix(r.out, want) {
			t.Errorf("pmo %v: %+v", args, r)
		}
	}
	if r := p.pmo("feature", "x", "--help"); r.code != 0 || !strings.HasPrefix(r.out, "feature  (") {
		t.Errorf("pmo feature x --help: %+v", r)
	}
	if r := p.pmo("--help", "--json", "plan", "ff"); r.code != 0 || !strings.HasPrefix(r.out, `{"name":"plan"`) {
		t.Errorf("pmo --help --json plan ff: %+v", r)
	}
	if p.pmoOK("text") != before {
		t.Error("asking for help changed the store")
	}
}

// A word that is no command is refused, and a term among them with the way to ask for it; a line of a batch that
// asks for help is refused with the command that gives it.
func TestAWordThatAsksNoHelpSaysWhereHelpIs(t *testing.T) {
	skipIfPacked(t, "help output does not depend on packed store")
	t.Parallel()
	p := newProject(t)
	if r := p.pmo("feature"); r.code != 2 || !strings.Contains(r.err, "feature is a term of the project, and `pmo feature --help` says what it means") {
		t.Errorf("pmo feature: %+v", r)
	}
	if r := p.pmo("bogus", "--help"); r.code != 2 || !strings.Contains(r.err, "unknown command \"bogus\"; run `pmo help`") {
		t.Errorf("pmo bogus --help: %+v", r)
	}
	for _, line := range []string{"add task T --help\n", "add task T --class -h\n"} {
		if r := p.pmoIn(line, "batch"); r.code != 2 || !strings.Contains(r.err, "a line of a batch asks for no help; run `pmo add --help`") {
			t.Errorf("batch %q: %+v", line, r)
		}
	}
}

func TestHelpItselfCanBeReadAsJSON(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "help needs no store")
	p := &project{t: t, dir: t.TempDir(), inProc: true}
	plain := p.pmoOK("help", "--help")
	wantAll(t, plain, "usage: pmo help [<command> | <term>]", "risk: read", "pmo help terms <term>...")
	if got := p.pmoOK("help", "-h"); got != plain {
		t.Errorf("help -h:\n%s\nwant:\n%s", got, plain)
	}
	for _, args := range [][]string{{"help", "--help", "--json"}, {"--json", "help", "-h"}, {"help", "terms", "-h", "--json"}} {
		cmd := helpJSON1(t, p, args...)
		if cmd.Name != "help" || cmd.Args != "[<command> | <term>]" || cmd.Group != "read" || cmd.Risk != "read" {
			t.Errorf("pmo %v: %+v", args, cmd)
		}
		checkFlags(t, cmd, plain)
	}
}

func TestShowHelpDescribesItemReferences(t *testing.T) {
	t.Parallel()
	fx := newFixture(t)
	plain := fx.pmoOK("show", "--help")
	var cmd struct{ Arguments string }
	if err := json.Unmarshal([]byte(fx.pmoOK("show", "--help", "--json")), &cmd); err != nil {
		t.Fatal(err)
	}
	wantAll(t, cmd.Arguments, "full ID", "former ID", "unique ID prefix", "title", "Tree numbers are for display")
	wantAll(t, plain, "arguments: "+cmd.Arguments)

	want := `{"id":"` + fx.f11 + `","number":"1.1"}` + "\n"
	for _, ref := range []string{fx.f11, "Push back"} {
		if got := fx.pmoOK("show", ref, "--json", "--select", "id,number"); got != want {
			t.Errorf("show %q: got %s, want %s", ref, got, want)
		}
	}
	if got := fx.pmo("show", "1.1", "--json"); got.code != 1 || got.out != "" || !strings.Contains(got.err, "no item has the ID") {
		t.Errorf("show by tree number: %+v", got)
	}
}
