package e2e

import (
	"encoding/json"
	"strings"
	"testing"
)

// contextProject is the starting scenario of a first read: a task under a planned feature, with a local note, text
// that names a decision and a rule, a question that blocks it, a decision that shapes its feature and that another
// replaces, rules by its scope with a replacement, one rule for all work, a chain of blockers that loops back to it,
// what it holds back, an eval it must pass, one that checks it, one it watches and one its checkpoint must pass, and a
// second task with its title.
func contextProject(t *testing.T) *project {
	t.Helper()
	p := newProject(t)
	p.pmoInOK(`
add checkpoint "First stop" --id c1 --status agreed
add feature Export --id export --status agreed --scope internal/export
plan export --in c1
add task "Write the file" --id write --in export --status building --note "the old writer must keep working until c1 closes"
add task "Write the file" --id write-2
add decision "Keep files on disk" --id keep-files
add decision "Old records" --id old-records
link old-records shapes write
add decision "Write whole records" --id whole-records
link whole-records shapes write
link whole-records replaces old-records
add decision "Keep data in memory" --id keep-memory
link keep-memory replaces keep-files
link keep-files shapes export
add design "Use memory only" --id memory-only --scope internal/export
add design "Temporary files are allowed" --id temp-files --scope internal/export
link memory-only replaces temp-files
add design "Name things plainly" --id plain
add design "Other place" --id other --scope internal/import
add issue "Which format to write?" --id which-format --class discussion
link which-format blocks write
add issue "Ask the reader" --id ask
link ask blocks which-format
add bug "Loop one" --id l1
add bug "Loop two" --id l2
link l1 blocks write
link l2 blocks l1
link write blocks l2
add task "Ship it" --id ship --status agreed
link write blocks ship
add eval Speed --id speed
link write must-pass speed
add eval "Whole check" --id whole
link c1 must-pass whole
add eval Coverage --id cover --result missed --proof "a run"
link cover checks write
add eval Latency --id latency
link write watches latency
`, "batch")
	p.pmoInOK("Write the export file. It follows [[keep-files]] for now; see [[temp-files]].", "set", "write", "--body", "-")
	return p
}

// The first read of an item names the checkpoint that owns it, the decisions and rules that bind it, each replaced one
// marked with what is current, what it waits on and holds back as chains with a loop said, the checks it must pass and
// the items its text names; the note stays its own line, apart from the settled guidance.
func TestTheFirstReadOfAnItemSaysWhatBindsIt(t *testing.T) {
	t.Parallel()
	p := contextProject(t)
	got := p.pmoOK("show", "write", "--context")
	if !strings.Contains(got, "note:     the old writer must keep working until c1 closes\n") {
		t.Errorf("the note is not its own line:\n%s", got)
	}
	want := `context:
  work:
    c1  checkpoint  ⬜ agreed  First stop  phase planning  through export
  decisions:
    whole-records  decision  Write whole records  shapes write
    old-records  decision  Old records  replaced by whole-records  shapes write
    keep-files  decision  Keep files on disk  replaced by keep-memory  shapes export
  rules:
    memory-only  design  Use memory only  scope internal/export
    temp-files  design  Temporary files are allowed  replaced by memory-only  scope internal/export
    and 1 rule for all work; every rule that binds it: pmo tree design --for internal/export --full
  waits on:
    l1  bug  💭 idea  Loop one  ←  l2  bug  💭 idea  Loop two  ←  write  task  🟨 building  Write the file  (a loop)
    which-format  issue discussion  💭 idea  Which format to write?  ←  ask  issue  💭 idea  Ask the reader
  holds back:
    l2  bug  💭 idea  Loop two  →  l1  bug  💭 idea  Loop one  →  write  task  🟨 building  Write the file  (a loop)
    ship  task  ⬜ agreed  Ship it
  checks:
    speed  eval  Speed  must-pass  not passed
    cover  eval  Coverage  checks it  not passed: missed
    latency  eval  Latency  watched  not passed
    whole  eval  Whole check  for c1  not passed
  named in its text:
    keep-files  decision  Keep files on disk  replaced by keep-memory
    temp-files  design  Temporary files are allowed  replaced by memory-only
`
	if !strings.Contains(got, want) {
		t.Errorf("show --context:\n%s\nwant within it:\n%s", got, want)
	}
	var shown struct {
		Context struct {
			Work []struct {
				Checkpoint struct{ ID string } `json:"checkpoint"`
				Via        string              `json:"via"`
			} `json:"work"`
			Rules []struct {
				ID       string `json:"id"`
				Via      string `json:"via"`
				Replaced *struct {
					Current []string `json:"current"`
				} `json:"replaced"`
			} `json:"rules"`
			RulesForAll int `json:"rules_for_all"`
			Waits       []struct {
				Loop bool `json:"loop"`
			} `json:"waits"`
		} `json:"context"`
	}
	if err := json.Unmarshal([]byte(p.pmoOK("show", "write", "--context", "--json")), &shown); err != nil {
		t.Fatal(err)
	}
	c := shown.Context
	if len(c.Work) != 1 || c.Work[0].Checkpoint.ID != "c1" || c.Work[0].Via != "export" || len(c.Rules) != 2 ||
		c.Rules[1].Replaced == nil || c.Rules[1].Replaced.Current[0] != "memory-only" || c.RulesForAll != 1 || len(c.Waits) != 2 || !c.Waits[0].Loop {
		t.Errorf("JSON: %+v", c)
	}
	if got := p.pmoOK("--no-ids", "show", "write", "--context"); !strings.Contains(got, "    checkpoint  ⬜ agreed  First stop  phase planning  through Export\n") ||
		strings.Contains(got, "c1  checkpoint") || strings.Contains(got, "which-format") {
		t.Errorf("--no-ids:\n%s", got)
	}
}

// A part says "none" when it is empty, and why when the reason is a missing fact: no checkpoint owns the item, or no
// scope lets a scoped rule match. A part with more than five entries is cut, and the read says what it left out and
// how to read it whole.
func TestTheFirstReadSaysWhatIsMissingAndWhatItLeftOut(t *testing.T) {
	t.Parallel()
	p := contextProject(t)
	got := p.pmoOK("show", "write-2", "--context")
	for _, want := range []string{
		"  work: none  no checkpoint delivers it or an item above it\n",
		"  decisions: none\n",
		"    and 1 rule for all work: pmo tree design --full\n",
		"    and 2 rules with a scope, unmatched since neither it nor an item above it has a scope: pmo tree design --for <path>\n",
		"  waits on: none\n",
		"  named in its text: none\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("show write-2 --context has no %q:\n%s", want, got)
		}
	}
	var refs []string
	for i := range 7 {
		id := "m" + string(rune('a'+i))
		p.pmoOK("add", "issue", "Mention "+id, "--id", id)
		refs = append(refs, "[["+id+"]]")
	}
	p.pmoInOK("See "+strings.Join(refs, " "), "set", "write-2", "--body", "-")
	if got := p.pmoOK("show", "write-2", "--context"); !strings.Contains(got, "  left out: 2 mentions; pmo show write-2 --context --whole prints every part\n") ||
		strings.Contains(got, "Mention mf") {
		t.Errorf("a cut part:\n%s", got)
	}
	if got := p.pmoOK("show", "c1", "--context"); !strings.Contains(got, "  work: none\n") {
		t.Errorf("a checkpoint is said to lack a checkpoint:\n%s", got)
	}
	if got := p.pmoOK("show", "write-2", "--context", "--whole"); !strings.Contains(got, "Mention mg") || strings.Contains(got, "left out") {
		t.Errorf("--whole:\n%s", got)
	}
}

// The first read follows the item through a rename, by its new ID and its former one, and a question that blocks it
// leaves what it waits on when it is resolved and comes back when it is reopened.
func TestTheFirstReadFollowsARenameAndAReopenedQuestion(t *testing.T) {
	t.Parallel()
	p := contextProject(t)
	p.pmoOK("rename", "keep-files", "files-on-disk")
	p.pmoOK("rename", "write", "write-export")
	for _, ref := range []string{"write-export", "write"} {
		got := p.pmoOK("show", ref, "--context")
		if !strings.Contains(got, "write-export  1.1  task") || !strings.Contains(got, "    files-on-disk  decision  Keep files on disk  replaced by keep-memory  shapes export\n") ||
			!strings.Contains(got, "  named in its text:\n    files-on-disk  decision") {
			t.Errorf("show %s --context after a rename:\n%s", ref, got)
		}
	}
	p.pmoOK("set", "which-format", "status=verified", "proof=asked the owner")
	if got := p.pmoOK("show", "write-export", "--context"); strings.Contains(got, "Which format to write?  ←") || strings.Contains(got, "    which-format") {
		t.Errorf("a resolved question still waits:\n%s", got)
	}
	p.pmoOK("set", "which-format", "status=idea")
	if got := p.pmoOK("show", "write-export", "--context"); !strings.Contains(got, "    which-format  issue discussion  💭 idea  Which format to write?  ←  ask") {
		t.Errorf("a reopened question does not wait again:\n%s", got)
	}
}

// show reads a title when no ID fits: one item with the title is shown with a note that names its ID, and a title
// that several items have fails with each of them, told apart by kind, status and parent.
func TestShowReadsATitleWhenNoIDFits(t *testing.T) {
	t.Parallel()
	p := contextProject(t)
	r := p.pmo("show", "keep files on disk")
	if r.code != 0 || !strings.HasPrefix(r.out, "keep-files  1  decision\n") || !strings.Contains(r.err, `pmo: note: "keep files on disk" is the title of keep-files; its ID names it for certain`) {
		t.Errorf("one item with the title: %+v", r)
	}
	if r := p.pmo("--no-ids", "show", "keep files on disk"); r.code != 0 || strings.Contains(r.err, "is the title of") {
		t.Errorf("under --no-ids the note names the item by the title it was given: %+v", r)
	}
	r = p.pmo("show", "Write the file")
	if r.code != 1 || !strings.Contains(r.err, "pmo: titled \"Write the file\":\n  write  1.1  task  building  under export\n  write-2  1  task  idea\n\"Write the file\" is the title of 2 items; name one by its ID") {
		t.Errorf("two items with the title: %+v", r)
	}
	r = p.pmo("--json", "show", "Write the file")
	if r.code != 1 || !strings.Contains(r.err, `{"id":"write","number":"1.1","title":"Write the file","kind":"task","status":"building","parent":"export"}`) {
		t.Errorf("JSON: %+v", r)
	}
	if r := p.pmo("show", "Write the fil"); r.code == 0 || !strings.Contains(r.err, `no item has the ID "write the fil"`) {
		t.Errorf("no title fits: %+v", r)
	}
}
