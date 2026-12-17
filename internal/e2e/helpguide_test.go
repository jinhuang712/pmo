package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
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

// termProject is the project of termFixture with the files that its commands read, committed twice, as a project
// in use is, so that the commands that read git have a history to read.
func termProject(t *testing.T) *project {
	t.Helper()
	p := newProject(t)
	for name, text := range map[string]string{"notes.md": "# Notes\n\nhello\n", "why.md": "why\n", "file.md": "hello\n", "text.md": "hello\n"} {
		p.write(name, text)
	}
	p.pmoInOK(termFixture, "batch")
	p.pmoInOK("hello\n", "set", "ss", "--body", "-")
	p.git("add", "-A")
	p.git("commit", "-qm", "the items")
	p.pmoOK("set", "tt", "priority=P1")
	p.git("commit", "-qam", "a priority")
	return p
}

// runOnCopy runs a command line of help, its placeholders filled, on a copy of the project.
func runOnCopy(t *testing.T, p *project, line, stdin string) (result, string) {
	t.Helper()
	filled, left := fillTermCommand(line)
	if left != "" {
		return result{code: -1}, left
	}
	args := strings.Fields(filled)[1:]
	if isPureHelpArgs(args) {
		return p.pmoIn(stdin, args...), ""
	}
	w := &project{t: t, dir: filepath.Join(t.TempDir(), "w")}
	if err := os.CopyFS(w.dir, os.DirFS(p.dir)); err != nil {
		t.Fatal(err)
	}
	return w.pmoIn(stdin, args...), ""
}

func isPureHelpArgs(args []string) bool {
	return len(args) > 0 && (args[0] == "help" || args[0] == "version" || slices.Contains(args, "--help") || slices.Contains(args, "-h"))
}

// The help of every command but the git merge drivers says what its arguments are, what it prints, how it is used
// and what to read next, and every example and every command it names runs as written on a project with an item of
// each kind, so that help never teaches a command that a run refuses.
func TestTheHelpOfEveryCommandGuidesItsUse(t *testing.T) {
	t.Parallel()
	p := termProject(t)
	var all struct{ Commands []guidedCommand }
	if err := json.Unmarshal([]byte(p.pmoOK("help", "--json")), &all); err != nil {
		t.Fatal(err)
	}
	for _, cmd := range all.Commands {
		if strings.HasPrefix(cmd.Name, "merge-") {
			continue
		}
		t.Run(cmd.Name, func(t *testing.T) {
			t.Parallel()
			checkGuidedCommand(t, p.withT(t), cmd)
		})
	}
}

func checkGuidedCommand(t *testing.T, p *project, cmd guidedCommand) {
	t.Helper()
	if cmd.Prints == "" || len(cmd.Examples) == 0 || len(cmd.See) == 0 || (cmd.Args != "" && cmd.Arguments == "") {
		t.Errorf("%s: the help says no prints, examples, see or arguments: %+v", cmd.Name, cmd)
		return
	}
	for _, ex := range cmd.Examples {
		if !strings.HasPrefix(ex.Command, "pmo "+cmd.Name) || ex.Does == "" {
			t.Errorf("%s: an example of another command, or one that says nothing: %+v", cmd.Name, ex)
		}
		checkHelpLine(t, p, cmd.Name, ex.Command, ex.Stdin)
	}
	for _, see := range cmd.See {
		if strings.HasPrefix(see, "pmo ") {
			checkHelpLine(t, p, cmd.Name, see, "")
		}
	}
}

// checkHelpLine runs a line that the help of a command gives, and says when it does not run.
func checkHelpLine(t *testing.T, p *project, name, line, stdin string) {
	t.Helper()
	r, left := runOnCopy(t, p, line, stdin)
	switch {
	case left != "":
		t.Errorf("%s: %q has the placeholder %s, which no item stands for", name, line, left)
	case r.code != 0 && r.code != 4:
		t.Errorf("%s: %q exits %d: %s", name, line, r.code, strings.TrimSpace(r.err))
	}
}
