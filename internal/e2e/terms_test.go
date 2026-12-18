package e2e

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

type helpWithTerms struct {
	Commands []struct {
		Name  string `json:"name"`
		Flags []struct {
			Name string `json:"name"`
		} `json:"flags"`
	} `json:"commands"`
	Terms []struct {
		Name     string   `json:"name"`
		Means    string   `json:"means"`
		Commands []string `json:"commands"`
	} `json:"terms"`
}

// Each command a term names is a command of pmo, with flags that command offers: a card never teaches a call that fails.
func TestTheCommandsOfTheTermsExist(t *testing.T) {
	skipIfPacked(t, "help output does not depend on packed store")
	t.Parallel()
	p := newProject(t).inProcess()
	var help helpWithTerms
	if err := json.Unmarshal([]byte(p.pmoOK("help", "--json")), &help); err != nil {
		t.Fatal(err)
	}
	flags := map[string][]string{}
	for _, c := range help.Commands {
		for _, f := range c.Flags {
			flags[c.Name] = append(flags[c.Name], f.Name)
		}
		flags[c.Name] = append(flags[c.Name], "") // a command with no flag of its own is still a command
	}
	if len(help.Terms) < 40 {
		t.Fatalf("%d terms", len(help.Terms))
	}
	for _, term := range help.Terms {
		for _, cmd := range term.Commands {
			words := strings.Fields(cmd)
			offered, ok := flags[words[1]]
			if words[0] != "pmo" || !ok {
				t.Errorf("%s: %q names no command", term.Name, cmd)
				continue
			}
			for _, w := range words[2:] {
				if strings.HasPrefix(w, "--") && !slices.Contains(offered, w) {
					t.Errorf("%s: %q: %s does not offer %s", term.Name, cmd, words[1], w)
				}
			}
		}
	}
}

// The list of terms goes from the project down to one field, and a word that names no command shows its term.
func TestHelpTermsReadsFromTheProjectDown(t *testing.T) {
	skipIfPacked(t, "help output does not depend on packed store")
	t.Parallel()
	p := newProject(t).inProcess()
	list := p.pmoOK("help", "terms")
	if !strings.HasPrefix(list, "project:\n  project ") || strings.Index(list, "module ") > strings.Index(list, "note ") {
		t.Errorf("list:\n%s", list)
	}
	card := p.pmoOK("help", "note")
	for _, want := range []string{"note  (recorded: the field note of one item)", "  not: ", "  cli: pmo set <id> note=<text>", "  stored, e.g.: note: "} {
		if !strings.Contains(card, want) {
			t.Errorf("card lacks %q:\n%s", want, card)
		}
	}
	if value := p.pmoOK("help", "verified"); !strings.HasPrefix(value, "verified is a value of status:\nstatus  (") || !strings.Contains(value, "verified: proven (closed)") {
		t.Errorf("a value shows the card of its field with the rules:\n%s", value)
	}
	if blocks := p.pmoOK("help", "blocked-by", "--json"); !strings.Contains(blocks, `"value_of":"link","word":"blocked-by"`) {
		t.Errorf("the inverse of a link type leads to the link: %s", blocks)
	}
	if r := p.pmo("help", "terms", "nothing-such"); r.code != 2 || !strings.Contains(r.err, `no term "nothing-such"`) {
		t.Errorf("exit %d\n%s", r.code, r.err)
	}
}

// Help says what the exit codes mean, since an agent that meets a 4 takes it for an error otherwise.
func TestHelpSaysTheExitCodes(t *testing.T) {
	skipIfPacked(t, "help output does not depend on packed store")
	t.Parallel()
	p := newProject(t).inProcess()
	if over := p.pmoOK("help"); !strings.Contains(over, "exit codes: 0 done, 1 failed, 2 called wrongly, 4 a report found something") {
		t.Errorf("overview:\n%s", over)
	}
	for _, cmd := range []string{"check", "render"} {
		if h := p.pmoOK("help", cmd); !strings.Contains(h, "exits 4") || !strings.Contains(h, "a report, not an error") {
			t.Errorf("help %s:\n%s", cmd, h)
		}
	}
}

// What the terms subwork and ready say of an open child holds: a feature is ready with a task under it still being
// built, the checkpoint that delivers the feature is ready too, and the task stays out of the unplanned work, as
// subwork-shown-not-gated decides.
func TestAnOpenChildStandsNotBetweenItsParentAndVerified(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add feature Export --id export
add task Rehearse --id rehearse --in export
set rehearse status=building
add checkpoint Cut --id cut
set cut status=agreed
plan export --in cut
set export status=verified "proof=round-trip run"
`, "batch")
	if r := p.pmo("check", "export", "cut"); r.code != 0 || !strings.HasPrefix(r.out, "export  ready\n") || !strings.Contains(r.out, "\ncut  ready\n") {
		t.Errorf("check of a verified parent with an open child: %+v", r)
	}
	if r := p.pmo(unplannedList...); strings.Contains(r.out, "rehearse") {
		t.Errorf("a covered child reads as unplanned:\n%s", r.out)
	}
	for _, term := range []string{"card", "subwork"} {
		if r := p.pmo("help", "terms", term); r.code != 0 || !strings.HasPrefix(r.out, term+"  (derived: ") {
			t.Errorf("help terms %s: %+v", term, r)
		}
	}
}

// The cards and the flags of the queries say what they do: owns and its inverse lead to one card, the command that
// the card of unplanned names lists the screens and the groups of features, and the flags --evidence and --missing
// say the words and the items they keep.
func TestTheHelpOfTheQueriesSaysWhatTheyDo(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	p.pmoInOK(`
add checkpoint Ship --id ship
add feature Group --id grp
add feature Leaf --id leaf --in grp
add screen Main --id main
add task Work --id work
add milestone Mile --id mile
`, "batch")
	for _, word := range []string{"owns", "owned-by"} {
		card := p.pmoOK("help", "terms", word)
		for _, want := range []string{"owns  (derived:", "the fact owner is this relation read one step", "pmo list --from <id> --follow owned-by"} {
			if !strings.Contains(card, want) {
				t.Errorf("help terms %s lacks %q:\n%s", word, want, card)
			}
		}
	}
	if card := p.pmoOK("help", "terms", "unplanned"); !strings.Contains(card, "pmo list screen feature --open --schedulable false --owner :none lists those") {
		t.Errorf("the card of unplanned:\n%s", card)
	}
	const want = "grp  1  idea  -  feature  Group\nmain  1  idea  -  screen  Main\n"
	if got := p.pmoOK("list", "screen", "feature", "--open", "--schedulable", "false", "--owner", ":none"); got != want {
		t.Errorf("the screens and groups of features that no checkpoint delivers:\n%s", got)
	}
	if all := p.pmoOK("list", "--open", "--schedulable", "false", "--owner", ":none", "--select", "kind"); !strings.Contains(all, "kind=checkpoint") || !strings.Contains(all, "kind=milestone") {
		t.Errorf("the same list of every kind gives the stops too:\n%s", all)
	}
	if card := p.pmoOK("help", "terms", "screen"); !strings.Contains(card, "the walk along owns lists a screen under delivered work") || strings.Contains(card, "the lists say what they leave out") {
		t.Errorf("the card of screen:\n%s", card)
	}
	help := p.pmoOK("list", "--help")
	for _, want := range []string{"takes an ID, proof, :none for none or :any for any", "keep the open work items that lack this field"} {
		if !strings.Contains(help, want) {
			t.Errorf("list --help lacks %q", want)
		}
	}
}
