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
	// Rules are what the preset says of the term: where a kind may sit, or what each type of link joins.
	Rules []string `json:"rules,omitempty"`
}

func infoOfTerm(p *engine.Preset, t engine.Term) termInfo {
	commands := t.Commands
	if commands == nil {
		commands = []string{}
	}
	return termInfo{
		Name: t.Name, Group: t.Group, Fact: string(t.Fact), Source: t.Source, Means: t.Means, Not: t.Not,
		Commands: commands, Stored: t.Stored, Rules: rulesOfTerm(p, t.Name),
	}
}

// rulesOfTerm says what the preset rules of a term: where an item of a kind may sit, or what each type of link joins.
// It is read from the preset each time, so a card never says a rule the program does not keep.
func rulesOfTerm(p *engine.Preset, name string) []string {
	if k, ok := p.Kind(name); ok {
		return []string{k.SitRule()}
	}
	if name != "link" {
		return nil
	}
	out := make([]string, len(p.LinkTypes))
	for i, l := range p.LinkTypes {
		out[i] = l.Rule()
	}
	return out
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
	found := make([]termInfo, 0, len(names))
	for _, n := range names {
		t, ok := c.p.Term(n)
		if !ok {
			return usageErr("no term %q; `pmo help terms` lists the terms", n)
		}
		found = append(found, infoOfTerm(c.p, t))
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
	for i, line := range strings.Split(t.Stored, "\n") {
		label := "  stored:"
		if i > 0 {
			label = "         "
		}
		fmt.Fprintf(&out, "%s %s\n", label, line)
	}
	return out.String()
}
