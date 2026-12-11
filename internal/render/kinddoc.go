package render

import (
	"cmp"
	"fmt"
	"path"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// kindDoc writes a doc that shows the trees of kinds, such as DESIGNS.md or UIUX.md.
func (g *gen) kindDoc(d preset.Doc, scope string, parts []part) (string, error) {
	blocks := append([]string{Banner, "# " + d.Title}, g.legends(d.Parts[0])...)
	if body := g.docLeadBody(scope, d.File); body != "" {
		blocks = append(blocks, body)
	}
	if len(d.Parts) == 1 {
		blocks = append(blocks, "## Summary")
	}
	for _, pt := range parts {
		more, err := g.kindPart(d, pt)
		if err != nil {
			return "", err
		}
		blocks = append(blocks, more...)
	}
	return strings.Join(blocks, "\n\n") + "\n", nil
}

func (g *gen) docLeadBody(scope, file string) string {
	lead, ok := g.docLeads[[2]string{scope, file}]
	if !ok || g.bodies[lead.ID] == "" {
		return ""
	}
	return g.expandRefs(g.bodies[lead.ID])
}

func (g *gen) kindPart(d preset.Doc, pt part) ([]string, error) {
	var blocks []string
	roots := forest(pt.rows)
	label := d.Title
	if len(d.Parts) > 1 {
		label = pt.Title
		blocks = append(blocks, "## "+pt.Title)
	}
	outline := roots
	if pt.ByTag {
		outline = byTag(roots)
	}
	blocks = append(blocks, g.summary(label, outline))
	for _, n := range roots {
		blocks = append(blocks, "---")
		sec, err := g.section(n, 1, headingOffset(d))
		if err != nil {
			return nil, err
		}
		blocks = append(blocks, sec...)
	}
	return blocks, nil
}

// headingOffset is how many levels deeper the items of a doc with several parts are headed.
func headingOffset(d preset.Doc) int {
	if len(d.Parts) > 1 {
		return 1
	}
	return 0
}

// legends says what the marks in a doc mean, by what its first part shows.
func (g *gen) legends(first preset.Part) []string {
	var out []string
	if k, ok := g.p.Kind(first.With); ok && k.Eval {
		out = append(out, evalLegend())
	}
	if g.p.HasStatus(first.Kind) {
		out = append(out, g.legend())
	}
	return out
}

func evalLegend() string {
	parts := make([]string, len(preset.EvalStates))
	for i, s := range preset.EvalStates {
		parts[i] = s.Mark + " " + s.Name
	}
	return "Result: " + strings.Join(parts, " · ") + "."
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
			line := n.name
			if line == "" {
				line = g.treeLine(n.row)
			}
			lines = append(lines, prefix+branch+line)
			walk(n.children, prefix+next)
		}
	}
	walk(roots, "")
	return "```\n" + strings.Join(lines, "\n") + "\n```"
}

// byTag puts the items under their first tag, in the order in which the tags come up, and those with no tag last.
// The items keep their numbers. Items with no tag at all stay as they are.
func byTag(roots []*node) []*node {
	var tags []*node
	groups, bare := map[string]*node{}, &node{name: "no tag"}
	for _, n := range roots {
		group := bare
		if len(n.row.Tags) > 0 {
			tag := n.row.Tags[0]
			if groups[tag] == nil {
				groups[tag] = &node{name: "#" + tag}
				tags = append(tags, groups[tag])
			}
			group = groups[tag]
		}
		group.children = append(group.children, n)
	}
	if len(tags) == 0 {
		return roots
	}
	if len(bare.children) > 0 {
		tags = append(tags, bare)
	}
	return tags
}

// treeLine is the line of an item in the summary tree.
func (g *gen) treeLine(r index.Row) string {
	s := r.Label()
	if mark := r.Mark(g.p); mark != "" {
		s = mark + " " + s
	}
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
		heading(level, asText(r.Label()), r.ID),
		g.facts(r),
	}
	if r.Summary != "" {
		blocks = append(blocks, asText(r.Summary))
	}
	if body := g.bodies[r.ID]; body != "" {
		blocks = append(blocks, g.expandRefs(body))
	}
	blocks = append(blocks, g.measured(r)...)
	blocks = append(blocks, g.proofAndFiles(r)...)
	blocks = append(blocks, g.linkBlocks(r.ID)...)
	for _, c := range n.children {
		sub, err := g.section(c, depth+1, extra)
		if err != nil {
			return nil, err
		}
		blocks = append(blocks, sub...)
	}
	return blocks, nil
}

// leftStage says which stage an item left, when its status lies beside the main line.
func leftStage(r index.Row) string {
	if r.From == "" {
		return ""
	}
	return ", after " + preset.Display(r.From)
}

// measured writes what a check must come to, what it last came to and whether that passes.
func (g *gen) measured(r index.Row) []string {
	if k, ok := g.p.Kind(r.Kind); !ok || !k.Eval {
		return nil
	}
	lines := []string{"| Target | Last value | Result |", "|---|---|---|"}
	cell := func(s string) string { return strings.ReplaceAll(cmp.Or(s, "none"), "|", `\|`) }
	lines = append(lines, fmt.Sprintf("| %s | %s | %s %s |", cell(r.Target), cell(r.Value), r.Mark(g.p), cell(r.Result)))
	return []string{strings.Join(lines, "\n")}
}

// proofAndFiles writes what proved an item and the files that hang on it. A picture is shown.
func (g *gen) proofAndFiles(r index.Row) []string {
	var blocks []string
	if r.Proof != "" {
		blocks = append(blocks, "**Proof**: "+asText(r.Proof))
	}
	if len(r.Files) == 0 {
		return blocks
	}
	lines := []string{fmt.Sprintf("**Files** (%d):", len(r.Files)), ""}
	for _, f := range r.Files {
		link := "[" + escapeLabel(path.Base(f)) + "](<" + g.relative(f) + ">)"
		if IsPicture(f) {
			link = "!" + link
		}
		if role := r.FileRoles[f]; role != "" {
			link += " (" + role + ")"
		}
		lines = append(lines, "- "+link)
	}
	return append(blocks, strings.Join(lines, "\n"))
}

// IsPicture reports whether a browser shows the file as a picture, by its name.
func IsPicture(file string) bool {
	switch strings.ToLower(path.Ext(file)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp":
		return true
	}
	return false
}

func (g *gen) facts(r index.Row) string {
	parts := []string{"`" + r.ID + "`"}
	if r.Status != "" {
		parts = append(parts, g.p.Mark(r.Status)+" "+preset.Display(r.Status)+leftStage(r))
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
