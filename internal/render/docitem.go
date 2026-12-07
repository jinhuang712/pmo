package render

import (
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// itemDoc writes a doc item: the title as the heading of level 1, the body,
// and then each section as a heading with its anchor and its body. The titles
// and the bodies are Markdown, and they are written as they are.
func (g *gen) itemDoc(d index.Row, all []index.Row) (string, error) {
	g.current = d.Path
	body, err := g.x.Body(d.ID)
	if err != nil {
		return "", err
	}
	blocks := []string{Banner, "# " + d.Title}
	if body != "" {
		blocks = append(blocks, g.expandRefs(body))
	}
	children := map[string][]index.Row{}
	for _, r := range all {
		if k, ok := g.p.Kind(r.Kind); ok && k.Role == preset.RoleSection {
			children[r.EParent] = append(children[r.EParent], r)
		}
	}
	sections, err := g.sections(d.ID, 2, children, map[string]bool{d.ID: true})
	if err != nil {
		return "", err
	}
	return strings.Join(append(blocks, sections...), "\n\n") + "\n", nil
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
