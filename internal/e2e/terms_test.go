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
	t.Parallel()
	p := newProject(t)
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
	t.Parallel()
	p := newProject(t)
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
	t.Parallel()
	p := newProject(t)
	if over := p.pmoOK("help"); !strings.Contains(over, "exit codes: 0 done, 1 failed, 2 called wrongly, 4 a report found something") {
		t.Errorf("overview:\n%s", over)
	}
	for _, cmd := range []string{"check", "render"} {
		if h := p.pmoOK("help", cmd); !strings.Contains(h, "exits 4") || !strings.Contains(h, "a report, not an error") {
			t.Errorf("help %s:\n%s", cmd, h)
		}
	}
}
