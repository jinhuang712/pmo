package render

import (
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// itemDoc writes the file of a doc or a page. A doc has the title as the heading of level 1, with its
// lead before it and its body after it; a page has no title heading, and its body comes first. Then each section is
// a heading with its anchor and its body. The titles and the bodies are Markdown, and they are written as they are.
func (g *gen) itemDoc(d index.Row, all []index.Row) (string, error) {
	g.current = d.Path
	body, err := g.x.Body(d.ID)
	if err != nil {
		return "", err
	}
	children, lead := g.groupDocParts(d, all)
	var blocks []string
	if k, _ := g.p.Kind(d.Kind); k.Role == preset.RolePage {
		blocks = g.withBanner(body)
	} else if blocks, err = g.docHead(d, lead, body); err != nil {
		return "", err
	}
	sections, err := g.sections(d.ID, 2, children, map[string]bool{d.ID: true})
	if err != nil {
		return "", err
	}
	return strings.Join(append(blocks, sections...), "\n\n") + "\n", nil
}

// groupDocParts sorts the items under a doc: its sections by parent, and its lead.
func (g *gen) groupDocParts(d index.Row, all []index.Row) (map[string][]index.Row, *index.Row) {
	children := map[string][]index.Row{}
	var lead *index.Row
	for i, r := range all {
		switch k, _ := g.p.Kind(r.Kind); {
		case k.Role == preset.RoleSection:
			children[r.EParent] = append(children[r.EParent], r)
		case k.Role == preset.RoleLead && r.EParent == d.ID && lead == nil:
			lead = &all[i]
		}
	}
	return children, lead
}

// docHead writes what comes before the sections of a doc: the lead, with the comment of a generated doc, the title and the body.
func (g *gen) docHead(d index.Row, lead *index.Row, body string) ([]string, error) {
	leadText := ""
	if lead != nil {
		var err error
		if leadText, err = g.x.Body(lead.ID); err != nil {
			return nil, err
		}
	}
	blocks := append(g.withBanner(leadText), "# "+d.Title)
	if body != "" {
		blocks = append(blocks, g.expandRefs(body))
	}
	return blocks, nil
}

// sections writes the sections under a parent, depth-first, with headings of the given level.
func (g *gen) sections(parent string, level int, children map[string][]index.Row, seen map[string]bool) ([]string, error) {
	var blocks []string
	for _, s := range children[parent] {
		if seen[s.ID] {
			continue
		}
		seen[s.ID] = true
		blocks = append(blocks, strings.Repeat("#", min(level, maxHeading))+" "+s.Title+"\n"+`<a id="`+s.ID+`"></a>`)
		body, err := g.x.Body(s.ID)
		if err != nil {
			return nil, err
		}
		if body != "" {
			blocks = append(blocks, g.expandRefs(body))
		}
		sub, err := g.sections(s.ID, level+1, children, seen)
		if err != nil {
			return nil, err
		}
		blocks = append(blocks, sub...)
	}
	return blocks, nil
}
