package cli

import (
	"fmt"
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
)

// termInfo is a term as `pmo help terms --json` says it.
type termInfo struct {
	Name     string   `json:"name"`
	Group    string   `json:"group"`
	Fact     string   `json:"fact"`
	Source   string   `json:"source"`
	Means    string   `json:"means"`
	Not      string   `json:"not"`
	Commands []string `json:"commands"`
	Stored   string   `json:"stored"`
	// Rules are what the preset keeps on the term: where a kind may sit, what each type of link joins, the values of a field.
	Rules []string `json:"rules,omitempty"`
	// ValueOf is set when the word asked for is a value of the term, such as verified of status.
	ValueOf string `json:"value_of,omitempty"`
	// Word is the word asked for, when it is a value rather than the name of the term.
	Word string `json:"word,omitempty"`
}

func infoOfTerm(p *engine.Preset, t engine.Term) termInfo {
	commands := t.Commands
	if commands == nil {
		commands = []string{}
	}
	return termInfo{
		Name: t.Name, Group: t.Group, Fact: string(t.Fact), Source: t.Source, Means: t.Means, Not: t.Not,
		Commands: commands, Stored: t.Stored, Rules: p.TermRules(t.Name),
	}
}

// termInfos are the terms of the preset in the order of the preset.
func (a *app) termInfos() []termInfo {
	out := make([]termInfo, 0, len(a.p.Terms))
	for _, t := range a.p.Terms {
		out = append(out, infoOfTerm(a.p, t))
	}
	return out
}

// helpTerms answers `pmo help terms [<term>...]`: every term with what it means, by group, or the named terms in full.
func (c *call) helpTerms(names []string) error {
	if len(names) == 0 {
		if c.json {
			return c.printJSON(c.termInfos())
		}
		c.printf("%s", termList(c.p))
		return nil
	}
	found, err := c.findTerms(names)
	if err != nil {
		return err
	}
	if c.json {
		return c.printJSON(found)
	}
	texts := make([]string, len(found))
	for i, t := range found {
		texts[i] = termText(t)
	}
	c.printf("%s", strings.Join(texts, "\n"))
	return nil
}

// findTerms finds the term each word names, by its name or as one of its values.
func (c *call) findTerms(words []string) ([]termInfo, error) {
	found := make([]termInfo, 0, len(words))
	for _, w := range words {
		t, of, ok := c.p.TermOf(w)
		if !ok {
			return nil, usageErr("no term %q; `pmo help terms` lists the terms", w)
		}
		info := infoOfTerm(c.p, t)
		if of != "" {
			info.ValueOf, info.Word = of, w
		}
		found = append(found, info)
	}
	return found, nil
}

// termList is every term with what it means, one a line, under its group, from the project down to one field.
func termList(p *engine.Preset) string {
	width := 0
	for _, t := range p.Terms {
		width = max(width, len(t.Name))
	}
	var out strings.Builder
	for _, g := range engine.TermGroups {
		head := false
		for _, t := range p.Terms {
			if t.Group != g {
				continue
			}
			if !head {
				fmt.Fprintf(&out, "%s:\n", g)
				head = true
			}
			fmt.Fprintf(&out, "  %-*s  %s\n", width, t.Name, t.Means)
		}
	}
	out.WriteString("\n`pmo help terms <term>...` adds what a term is not, how pmo knows it, its commands, the rules on it and how the store keeps it\n")
	return out.String()
}

// termText is one term in full.
func termText(t termInfo) string {
	var out strings.Builder
	if t.ValueOf != "" {
		fmt.Fprintf(&out, "%s is a value of %s:\n", t.Word, t.ValueOf)
	}
	fmt.Fprintf(&out, "%s  (%s: %s)\n  %s\n  not: %s\n", t.Name, t.Fact, t.Source, t.Means, t.Not)
	for i, cmd := range t.Commands {
		label := "      "
		if i == 0 {
			label = "  cli:"
		}
		fmt.Fprintf(&out, "%s %s\n", label, cmd)
	}
	for i, rule := range t.Rules {
		label := "        "
		if i == 0 {
			label = "  rules:"
		}
		fmt.Fprintf(&out, "%s %s\n", label, rule)
	}
	// A recorded fact is shown by an example of how the store keeps it; a fact that pmo works out is kept nowhere.
	stored := "  stored:"
	if t.Fact == string(engine.Recorded) {
		stored = "  stored, e.g.:"
	}
	for i, line := range strings.Split(t.Stored, "\n") {
		label := stored
		if i > 0 {
			label = strings.Repeat(" ", len(stored))
		}
		fmt.Fprintf(&out, "%s %s\n", label, line)
	}
	return out.String()
}
