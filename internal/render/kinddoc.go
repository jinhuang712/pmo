package render

import (
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// kindDoc writes a doc that shows the trees of kinds: FEATURES.md, ROADMAP.md or ISSUES.md.
func (g *gen) kindDoc(d preset.Doc, parts []part) (string, error) {
	blocks := []string{Banner, "# " + d.Title, g.legend()}
	multi := len(d.Parts) > 1
	if !multi {
		blocks = append(blocks, "## Summary")
	}
	for _, pt := range parts {
		roots := forest(pt.rows)
		label := d.Title
		if multi {
			label = pt.Title
			blocks = append(blocks, "## "+pt.Title)
		}
		blocks = append(blocks, g.summary(label, roots))
		for _, n := range roots {
			blocks = append(blocks, "---")
			sec, err := g.section(n, 1, headingOffset(d))
			if err != nil {
				return "", err
			}
			blocks = append(blocks, sec...)
		}
	}
	return strings.Join(blocks, "\n\n") + "\n", nil
}

// headingOffset is how many levels deeper the items of a doc with several parts are headed.
func headingOffset(d preset.Doc) int {
	if len(d.Parts) > 1 {
		return 1
	}
	return 0
}

func (g *gen) legend() string {
	var parts []string
	for _, s := range g.p.Statuses {
		parts = append(parts, s.Mark+" "+preset.Display(s.Name))
	}
	return "Status: " + strings.Join(parts, " · ") + "."
}

func (g *gen) summary(label string, roots []*node) string {
	lines := []string{label}
	var walk func(ns []*node, prefix string)
	walk = func(ns []*node, prefix string) {
		for i, n := range ns {
			branch, next := "├── ", "│   "
			if i == len(ns)-1 {
				branch, next = "└── ", "    "
			}
			lines = append(lines, prefix+branch+g.treeLine(n.row))
			walk(n.children, prefix+next)
		}
	}
	walk(roots, "")
	return "```\n" + strings.Join(lines, "\n") + "\n```"
}

// treeLine is the line of an item in the summary tree.
func (g *gen) treeLine(r index.Row) string {
	s := g.p.Mark(r.Status) + " " + r.NumberOrMark() + " " + r.Title
	if r.Summary != "" {
		s += " — " + r.Summary
	}
	return s + "  [" + r.ID + "]"
}

// section writes the blocks of one item and then of its children.
func (g *gen) section(n *node, depth, extra int) ([]string, error) {
	r := n.row
	level := min(depth+1+extra, maxHeading)
	blocks := []string{
		strings.Repeat("#", level) + " " + r.NumberOrMark() + " " + r.Title + "\n" + `<a id="` + r.ID + `"></a>`,
		g.facts(r),
	}
	if r.Summary != "" {
		blocks = append(blocks, r.Summary)
	}
	body, err := g.x.Body(r.ID)
	if err != nil {
		return nil, err
	}
	if body != "" {
		blocks = append(blocks, g.expandRefs(body))
	}
	links, err := g.linkBlocks(r.ID)
	if err != nil {
		return nil, err
	}
	blocks = append(blocks, links...)
	for _, c := range n.children {
		sub, err := g.section(c, depth+1, extra)
		if err != nil {
			return nil, err
		}
		blocks = append(blocks, sub...)
	}
	return blocks, nil
}

func (g *gen) facts(r index.Row) string {
	parts := []string{"`" + r.ID + "`"}
	if r.Status != "" {
		parts = append(parts, g.p.Mark(r.Status)+" "+preset.Display(r.Status))
	}
	for _, v := range []string{r.Priority, r.Class, r.Effort} {
		if v != "" {
			parts = append(parts, v)
		}
	}
	if len(r.Tags) > 0 {
		tags := make([]string, len(r.Tags))
		for i, t := range r.Tags {
			tags[i] = "#" + t
		}
		parts = append(parts, strings.Join(tags, " "))
	}
	return strings.Join(parts, " · ")
}
