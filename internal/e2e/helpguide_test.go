package e2e

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// guidedCommand is what pmo help --json says of a command that the test of its guide needs.
type guidedCommand struct {
	Name, Args, Arguments, Prints string
	Examples                      []struct{ Command, Does, Stdin string }
	See                           []string
}

// termProject is the project of termFixture with the files that its commands read, ready for examples.
func termProject(t *testing.T) *project {
	t.Helper()
	p := newProject(t)
	for name, text := range map[string]string{"notes.md": "# Notes\n\nhello\n", "why.md": "why\n", "file.md": "hello\n", "text.md": "hello\n"} {
		p.write(name, text)
	}
	p.pmoInOK(termFixture, "batch")
	p.pmoInOK("hello\n", "set", "ss", "--body", "-")
	return p
}

// A read shares the fixture. Each write gets its own copy of the same starting files.
type exampleProject struct {
	p     *project
	files []blankFile
}

func examplesFrom(t *testing.T, p *project) exampleProject {
	t.Helper()
	files, err := snapshotDir(p.dir)
	if err != nil {
		t.Fatal(err)
	}
	return exampleProject{p, files}
}

func (f exampleProject) copyOf(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	copyBlankFiles(t, dir, f.files)
	return dir
}

// runExample fills the placeholders of a command in a guide or a term.
func (f exampleProject) runExample(t *testing.T, line, stdin string) (result, string) {
	t.Helper()
	filled, left := fillTermCommand(line)
	if left != "" {
		return result{code: -1}, left
	}
	args := strings.Fields(filled)[1:]
	dir := f.p.dir
	if stdin == "" && isPureHelpArgs(args) {
		return runCLI(dir, "", args...), ""
	}
	if len(args) == 0 || wantRisk[args[0]] != "read" {
		dir = f.copyOf(t)
	}
	return run(dir, stdin, pmoBin, args...), ""
}

func isPureHelpArgs(args []string) bool {
	if end := slices.Index(args, "--"); end >= 0 {
		args = args[:end]
	}
	return len(args) > 0 && (args[0] == "help" || slices.Contains(args, "--help") || slices.Contains(args, "-h"))
}

func TestExampleWithALiteralHelpFlagUsesItsOwnProject(t *testing.T) {
	skipIfPacked(t, "the option separator is independent of the store format")
	t.Parallel()
	p := newProject(t)
	f := examplesFrom(t, p)
	before := p.read("project.pmo")
	r, left := f.runExample(t, "pmo add task -- --help", "")
	if left != "" || r.code != 0 || !strings.Contains(r.out, "--help") {
		t.Fatalf("literal title: leftover %q, result %+v", left, r)
	}
	if p.read("project.pmo") != before {
		t.Fatal("the example wrote to the shared project")
	}
}

// The help of every command but the git merge drivers says what its arguments are, what it prints, how it is used
// and what to read next, and every example and every command it names runs as written on a project with an item of
// each kind, so that help never teaches a command that a run refuses.
func TestTheHelpOfEveryCommandGuidesItsUse(t *testing.T) {
	t.Parallel()
	p := termProject(t)
	p.git("add", "-A")
	p.git("commit", "-qm", "the items")
	p.pmoOK("set", "tt", "priority=P1")
	p.git("commit", "-qam", "a priority")
	f := examplesFrom(t, p)
	var all struct{ Commands []guidedCommand }
	if err := json.Unmarshal([]byte(p.inProcess().pmoOK("help", "--json")), &all); err != nil {
		t.Fatal(err)
	}
	for _, cmd := range all.Commands {
		if strings.HasPrefix(cmd.Name, "merge-") {
			continue
		}
		t.Run(cmd.Name, func(t *testing.T) {
			t.Parallel()
			checkGuidedCommand(t, f, cmd)
		})
	}
}

func checkGuidedCommand(t *testing.T, f exampleProject, cmd guidedCommand) {
	t.Helper()
	if cmd.Prints == "" || len(cmd.Examples) == 0 || len(cmd.See) == 0 || (cmd.Args != "" && cmd.Arguments == "") {
		t.Errorf("%s: the help says no prints, examples, see or arguments: %+v", cmd.Name, cmd)
		return
	}
	for _, ex := range cmd.Examples {
		if !strings.HasPrefix(ex.Command, "pmo "+cmd.Name) || ex.Does == "" {
			t.Errorf("%s: an example of another command, or one that says nothing: %+v", cmd.Name, ex)
		}
		checkHelpLine(t, f, cmd.Name, ex.Command, ex.Stdin)
	}
	for _, see := range cmd.See {
		if strings.HasPrefix(see, "pmo ") {
			checkHelpLine(t, f, cmd.Name, see, "")
		}
	}
}

// checkHelpLine runs a line that the help of a command gives, and says when it does not run.
func checkHelpLine(t *testing.T, f exampleProject, name, line, stdin string) {
	t.Helper()
	r, left := f.runExample(t, line, stdin)
	switch {
	case left != "":
		t.Errorf("%s: %q has the placeholder %s, which no item stands for", name, line, left)
	case r.code != 0 && r.code != 4:
		t.Errorf("%s: %q exits %d: %s", name, line, r.code, strings.TrimSpace(r.err))
	}
}
