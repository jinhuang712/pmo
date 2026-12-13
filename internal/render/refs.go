package render

import (
	"path"
	"path/filepath"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
)

// expandRefs turns every [[id]] in a body into the title and link of the item.
func (g *gen) expandRefs(body string) string {
	return store.MapRefs(body, func(id string) string {
		r, ok := g.byID[id]
		if !ok {
			return "`" + id + "` (missing)"
		}
		return inlineRef(g.itemRef(r))
	})
}

// inlineRef sets a reference apart from the sentence that holds it. A body lists items as "[[a]], [[b]] and [[c]]",
// and a title that holds a comma or an "and" of its own would run into the next one. A link is set apart by its
// brackets, and a title with no link is set in italics, the same for every title, so that a reader learns one mark.
func inlineRef(ref string) string {
	if strings.HasPrefix(ref, "[") && strings.HasSuffix(ref, ")") {
		return ref
	}
	return "*" + ref + "*"
}

// itemRef writes a reference to an item as a link from the file being written to the file that holds
// the item: a module as plain text, and an item whose kind has no doc, such as a task, as its title alone. A doc is for people,
// who never see an ID, so no ID is shown for it.
// It has no number: a number moves when an item is added before it, and every doc that refers to it would change.
func (g *gen) itemRef(r index.Row) string {
	k, _ := g.p.Kind(r.Kind)
	if k.Role == preset.RoleModule {
		return asText(r.Title)
	}
	file := g.fileOf(r)
	label := asLabel(r.Title)
	switch {
	case k.Role == preset.RoleSection || k.IsDocFile() || k.Role == preset.RoleLead:
		// a title in a doc is Markdown already
		label = escapeLabel(r.Title)
	case file == "":
		return label
	}
	if file == "" {
		return label
	}
	target := g.relative(file)
	if (k.IsDocFile() || k.Role == preset.RoleLead) && target == "" {
		target = path.Base(file)
	}
	if k.Role == preset.RoleSection || (!k.IsDocFile() && k.Role != preset.RoleLead) {
		target += "#" + r.ID
	}
	return "[" + label + "](" + target + ")"
}

// fileOf is the file that holds an item, or "" when none does: a task has no doc, and the doc of the plan is not written.
func (g *gen) fileOf(r index.Row) string {
	k, ok := g.p.Kind(r.Kind)
	switch {
	case !ok:
		return ""
	case k.IsDocFile():
		return r.Path
	case k.Role == preset.RoleSection || (k.Role == preset.RoleLead && r.Path == ""):
		return g.docOfSection(r)
	case k.Role == preset.RoleLead && r.Path != "":
		if d, ok := g.p.DocByFile(r.Path); ok {
			return g.presetDocFile(r, d)
		}
		return ""
	}
	if d, _, ok := g.p.DocOf(r.Kind); ok {
		return g.presetDocFile(r, d)
	}
	return ""
}

func (g *gen) presetDocFile(r index.Row, d preset.Doc) string {
	if !Written(g.x, d) {
		// a doc of the plan that is not written has no file to link to
		return ""
	}
	if r.Module == "" {
		return g.x.DocPath(d.File, "")
	}
	if mp := g.modulePath[r.Module]; mp != "" {
		return g.x.DocPath(d.File, mp)
	}
	return ""
}

// docOfSection finds the file of the doc a section is in.
func (g *gen) docOfSection(r index.Row) string {
	seen := map[string]bool{}
	for cur := r; !seen[cur.ID]; {
		seen[cur.ID] = true
		if k, ok := g.p.Kind(cur.Kind); ok && k.IsDocFile() {
			return cur.Path
		}
		parent, ok := g.byID[cur.EParent]
		if !ok {
			return ""
		}
		cur = parent
	}
	return ""
}

// relative writes the path of a file as seen from the file being written. The same file is "".
func (g *gen) relative(file string) string {
	if file == g.current {
		return ""
	}
	rel, err := filepath.Rel(path.Dir(g.current), file)
	if err != nil {
		return file
	}
	return filepath.ToSlash(rel)
}

func escapeLabel(s string) string {
	s = strings.ReplaceAll(s, `[`, `\[`)
	return strings.ReplaceAll(s, `]`, `\]`)
}

// Places gives the file that each item is written in, by its ID, as the docs link to it. An item that no written doc
// holds, such as a task or an item of a doc of the plan that is not written, has none.
func Places(x *index.Index, p *preset.Preset, all []index.Row) map[string]string {
	g := &gen{x: x, p: p, byID: map[string]index.Row{}, modulePath: map[string]string{}}
	for _, r := range all {
		g.byID[r.ID] = r
		if k, _ := p.Kind(r.Kind); k.Role == preset.RoleModule {
			g.modulePath[r.ID] = r.Path
		}
	}
	out := map[string]string{}
	for _, r := range all {
		if f := g.fileOf(r); f != "" {
			out[r.ID] = f
		}
	}
	return out
}
