package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// termFill gives each placeholder of the commands of the terms the items of termFixture to stand for, in order, one
// for each time it comes in a command.
var termFill = map[string][]string{
	"<id>": {"tt", "t2"}, "<new-id>": {"renamed"}, "<title>": {"New"}, "<kind>": {"task"}, "<parent>": {"ff"},
	"<checkpoint>": {"cc", "c2"}, "<feature>": {"ff"}, "<bug>": {"bb"}, "<story>": {"st"}, "<screen>": {"sc"},
	"<milestone>": {"mi"}, "<release>": {"re"}, "<objective>": {"ob"}, "<eval>": {"ee"}, "<taskset>": {"ts"},
	"<decision>": {"dec"}, "<new>": {"des"}, "<old>": {"des2"}, "<item>": {"tt"}, "<doc>": {"dd"}, "<section>": {"ss"},
	"<module>": {"mm"}, "<type>": {"blocks"}, "<target>": {"1"}, "<value>": {"1"}, "<run>": {"run1"}, "<text>": {"hello", "goodbye"},
	"<words>": {"hello"}, "<tag>": {"tagged"}, "<folder>": {"mx"}, "<file>": {"notes.md"}, "<test>": {"TestThis"},
}

// termFresh puts a new name in the place of a placeholder that a command means to be new: the ID of an item it adds,
// and the file of a doc it adds or moves.
var termFresh = strings.NewReplacer("--id <id>", "--id fresh", "--path <file>", "--path New.md", "path=<file>", "path=Moved.md")

// termFixture is a project with an item of each kind that the commands of the terms name, and the files they read.
const termFixture = `
add feature F --id ff
add task T --id tt --in ff
add task T2 --id t2 --in ff
add checkpoint C --id cc
add checkpoint C2 --id c2
add taskset TS --id ts
add eval E --id ee
add doc D --id dd --path D.md
add section S --id ss --in dd
add module M --id mm --path mm
add issue I --id ii --class todo
add decision Dec --id dec
add design Des --id des
add design Des2 --id des2
add bug B --id bb
add story St --id st
add screen Sc --id sc
add milestone Mi --id mi
add release Re --id re
add objective Ob --id ob
link cc must-pass ts
tag tt tagged
set tt --body @text.md
plan t2 --in cc
plan ff --in c2
attach tt notes.md
`

var termPlaceholder = regexp.MustCompile(`<[a-z][a-z-]*>`)

type helpTerm struct {
	Name                       string
	Source, Means, Not, Stored string
	Commands                   []string
}

// Every command that a term names works as it is written, with its placeholders filled, on a project with an item of
// each kind: a term must not teach a command that a run refuses. In a store of version 1 a command may be refused
// for a value on a link only when its term says that such a value needs version 2.
func TestEveryCommandOfTheTermsRuns(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	for name, text := range map[string]string{"notes.md": "# Notes\n\nhello\n", "why.md": "why\n", "file.md": "hello\n", "text.md": "hello\n"} {
		p.write(name, text)
	}
	p.pmoInOK(termFixture, "batch")
	p.pmoInOK("hello\n", "set", "ss", "--body", "-")
	var terms []helpTerm
	if err := json.Unmarshal([]byte(p.pmoOK("help", "terms", "--json")), &terms); err != nil {
		t.Fatal(err)
	}
	for _, term := range terms {
		t.Run(term.Name, func(t *testing.T) {
			t.Parallel()
			checkTermCommands(t, p.withT(t), term)
		})
	}
}

func checkTermCommands(t *testing.T, p *project, term helpTerm) {
	t.Helper()
	says := term.Source + term.Means + term.Not + term.Stored
	for _, command := range term.Commands {
		line, left := fillTermCommand(command)
		if left != "" {
			t.Errorf("term %s: %q has the placeholder %s, which no item stands for", term.Name, command, left)
			continue
		}
		w := &project{t: t, dir: filepath.Join(t.TempDir(), "w")}
		if err := os.CopyFS(w.dir, os.DirFS(p.dir)); err != nil {
			t.Fatal(err)
		}
		r := w.pmo(strings.Fields(line)[1:]...)
		if r.code == 0 || r.code == 4 {
			continue
		}
		if strings.Contains(r.err, "require format 2") && strings.Contains(says, "version 2") {
			continue
		}
		t.Errorf("term %s: %q exits %d: %s", term.Name, line, r.code, strings.TrimSpace(r.err))
	}
}

// fillTermCommand puts the items of termFill in the place of the placeholders of a command, and names the first
// placeholder that it cannot fill.
func fillTermCommand(command string) (line, left string) {
	command = termFresh.Replace(command)
	used := map[string]int{}
	line = termPlaceholder.ReplaceAllStringFunc(command, func(ph string) string {
		vals := termFill[ph]
		if used[ph] >= len(vals) {
			if left == "" {
				left = ph
			}
			return ph
		}
		used[ph]++
		return vals[used[ph]-1]
	})
	return line, left
}
