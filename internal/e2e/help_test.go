package e2e

import (
	"strings"
	"testing"
)

// A project that has no copy of CLI.md can still learn what a command takes.
func TestACommandSaysWhichFlagsItTakes(t *testing.T) {
	skipIfPacked(t, "help output does not depend on packed store")
	t.Parallel()
	p := newProject(t)
	asked := p.pmoOK("help", "move")
	for _, want := range []string{"usage: pmo move <id>\n", "  --before <value>   put it before this sibling\n", "  --root             give it no parent\n"} {
		if !strings.Contains(asked, want) {
			t.Errorf("help move lacks %q:\n%s", want, asked)
		}
	}
	for _, args := range [][]string{{"move", "--help"}, {"move", "-h"}, {"move", "some-item", "--help"}} {
		if got := p.pmoOK(args...); got != asked {
			t.Errorf("%v:\n%s\nwant:\n%s", args, got, asked)
		}
	}
	if r := p.pmo("help", "fly"); r.code != 2 || !strings.Contains(r.err, `unknown command "fly"`) {
		t.Errorf("help for no command: %+v", r)
	}
	if r := p.pmoIn("move --help\n", "batch"); r.code != 2 || !strings.Contains(r.err, "line 1") {
		t.Errorf("help in a batch: %+v", r)
	}
}

// Every command can be asked, so a new one cannot be left out.
func TestEveryCommandCanBeAsked(t *testing.T) {
	skipIfPacked(t, "help output does not depend on packed store")
	t.Parallel()
	p := newProject(t).inProcess()
	for line := range strings.SplitSeq(p.pmoOK("help"), "\n") {
		name, ok := strings.CutPrefix(line, "  ")
		if !ok {
			continue
		}
		name = strings.Fields(name)[0]
		if got := p.pmoOK("help", name); !strings.HasPrefix(got, "usage: pmo "+name) {
			t.Errorf("help %s:\n%s", name, got)
		}
	}
}

// A number moves when an item is added before it, so a doc that only refers to the item must not hold it.
func TestAnItemAddedInTheMiddleLeavesOtherDocsAlone(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoOK("add", "design", "Second", "--id", "second")
	p.pmoInOK("See [[second]].", "add", "doc", "Notes", "--id", "notes", "--path", "NOTES.md", "--body", "-")
	before := p.read("NOTES.md")
	if !strings.Contains(before, "See [Second](DESIGNS.md#second).") {
		t.Fatalf("NOTES.md does not refer to the design by its title:\n%s", before)
	}
	p.pmoOK("add", "design", "First", "--before", "second")
	if after := p.read("NOTES.md"); after != before {
		t.Errorf("a design added before another changed NOTES.md:\n%s", after)
	}
	if got := p.read("DESIGNS.md"); !strings.Contains(got, "2 Second") {
		t.Errorf("DESIGNS.md lost its own numbers:\n%s", got)
	}
}
