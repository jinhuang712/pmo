package render

import (
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// itemDoc writes the file of a doc or a page. A doc has the title as the heading of level 1, with its
// lead before it and its body after it; a page has no title heading, and its body comes first. Then each section is
// a heading with its anchor and its body. The titles and the bodies are Markdown, and they are written as they are.
func (g *gen) itemDoc(d index.Row) string {
	g.current = d.Path
	body := g.bodies[d.ID]
	var blocks []string
	if k, _ := g.p.Kind(d.Kind); k.Role == preset.RolePage {
		blocks = g.withBanner(body)
	} else {
		blocks = g.docHead(d, body)
	}
	sections := g.docSections(d.ID, 2, map[string]bool{d.ID: true})
	return strings.Join(append(blocks, sections...), "\n\n") + "\n"
}

// docHead writes what comes before the sections of a doc: the lead, with the comment of a generated doc, the title and the body.
func (g *gen) docHead(d index.Row, body string) []string {
	blocks := append(g.withBanner(g.bodies[g.leads[d.ID].ID]), "# "+d.Title)
	if body != "" {
		blocks = append(blocks, g.expandRefs(body))
	}
	return blocks
}

// docSections writes the sections under a parent, depth-first, with headings of the given level.
func (g *gen) docSections(parent string, level int, seen map[string]bool) []string {
	var blocks []string
	for _, s := range g.sections[parent] {
		if seen[s.ID] {
			continue
		}
		seen[s.ID] = true
		blocks = append(blocks, strings.Repeat("#", min(level, maxHeading))+" "+s.Title+"\n"+`<a id="`+s.ID+`"></a>`)
		if body := g.bodies[s.ID]; body != "" {
			blocks = append(blocks, g.expandRefs(body))
		}
		blocks = append(blocks, g.docSections(s.ID, level+1, seen)...)
	}
	return blocks
}
