// Package preset is the one place that knows which kinds, statuses, priorities
// and link types exist, where a kind may sit, and which kind renders to which
// doc. The engine and the format know none of it.
package preset

import (
	"fmt"
	"slices"
	"strings"
)

// Kind is a kind of item and the rule for where it may sit.
type Kind struct {
	Name string
	// Under lists the kinds it may sit under. Empty means the root only.
	Under []string
	// AnyParent lets it sit under an item of any kind.
	AnyParent bool
	// MaxDepth is the deepest level it may reach, counting the root as 1. 0 means no limit.
	MaxDepth int
}

// Status is a stage of an item.
type Status struct {
	Name  string
	Mark  string
	Means string
}

// LinkType is a relation between two items.
type LinkType struct {
	Name    string
	Inverse string // how the relation reads from the target's side
	From    []string
	To      []string // empty means any kind
}

// Doc is a generated Markdown file that shows the tree of one kind.
type Doc struct {
	File  string
	Title string
	Kind  string
}

// Preset is a set of kinds, statuses, priorities, link types and docs.
type Preset struct {
	Kinds      []Kind
	Statuses   []Status
	Priorities []string
	LinkTypes  []LinkType
	Docs       []Doc
}

// V1 is the preset of version 1.
var V1 = &Preset{
	Kinds: []Kind{
		{Name: "feature", Under: []string{"feature"}, MaxDepth: 3},
		{Name: "checkpoint", Under: []string{"checkpoint"}, MaxDepth: 2},
		{Name: "issue"},
		{Name: "bug"},
		{Name: "task", AnyParent: true},
	},
	Statuses: []Status{
		{"idea", "💭", "raised and not yet agreed"},
		{"agreed", "⬜", "we will do it"},
		{"specced", "📐", "how it works is written down"},
		{"building", "🟨", "work has started"},
		{"claimed", "❔", "said to be done and not yet proven"},
		{"verified", "✅", "proven"},
		{"not-planned", "🚫", "we will not do it"},
	},
	Priorities: []string{"P0", "P1", "P2", "P3"},
	LinkTypes: []LinkType{
		{Name: "delivers", Inverse: "delivered-by", From: []string{"checkpoint"}},
		{Name: "blocks", Inverse: "blocked-by"},
		{Name: "relates", Inverse: "relates"},
	},
	Docs: []Doc{
		{File: "FEATURES.md", Title: "Features", Kind: "feature"},
		{File: "ROADMAP.md", Title: "Roadmap", Kind: "checkpoint"},
	},
}

// Kind returns the kind of that name.
func (p *Preset) Kind(name string) (Kind, bool) {
	for _, k := range p.Kinds {
		if k.Name == name {
			return k, true
		}
	}
	return Kind{}, false
}

// KindNames lists the kinds in the order of the preset.
func (p *Preset) KindNames() []string {
	var out []string
	for _, k := range p.Kinds {
		out = append(out, k.Name)
	}
	return out
}

// Status returns the status of that name.
func (p *Preset) Status(name string) (Status, bool) {
	for _, s := range p.Statuses {
		if s.Name == name {
			return s, true
		}
	}
	return Status{}, false
}

// StatusNames lists the statuses in the order of the preset.
func (p *Preset) StatusNames() []string {
	var out []string
	for _, s := range p.Statuses {
		out = append(out, s.Name)
	}
	return out
}

// FirstStatus is the status of a new item.
func (p *Preset) FirstStatus() string { return p.Statuses[0].Name }

// Mark returns the mark of a status, or "?" for one the preset does not know.
func (p *Preset) Mark(status string) string {
	if s, ok := p.Status(status); ok {
		return s.Mark
	}
	return "?"
}

// ValidPriority reports whether the preset has the priority.
func (p *Preset) ValidPriority(v string) bool { return slices.Contains(p.Priorities, v) }

// LinkType returns the link type of that name.
func (p *Preset) LinkType(name string) (LinkType, bool) {
	for _, l := range p.LinkTypes {
		if l.Name == name {
			return l, true
		}
	}
	return LinkType{}, false
}

// LinkTypeNames lists the link types in the order of the preset.
func (p *Preset) LinkTypeNames() []string {
	var out []string
	for _, l := range p.LinkTypes {
		out = append(out, l.Name)
	}
	return out
}

// DocOf returns the doc that shows the kind, if there is one.
func (p *Preset) DocOf(kind string) (Doc, bool) {
	for _, d := range p.Docs {
		if d.Kind == kind {
			return d, true
		}
	}
	return Doc{}, false
}

// Display turns a name such as "not-planned" into words.
func Display(name string) string { return strings.ReplaceAll(name, "-", " ") }

// SitRule describes in words where a kind may sit.
func (k Kind) SitRule() string {
	where := "the root only"
	switch {
	case k.AnyParent:
		where = "the root or under any item"
	case len(k.Under) > 0:
		where = "the root or under " + strings.Join(k.Under, " or ")
	}
	rule := fmt.Sprintf("%s may sit at %s", k.Name, where)
	if k.MaxDepth > 0 {
		rule += fmt.Sprintf(", to %d levels", k.MaxDepth)
	}
	return rule
}

// CheckSit checks a kind against the kind of its parent ("" for the root) and its depth.
// It returns "" when the place is allowed, and otherwise the rule that rules it out.
func (p *Preset) CheckSit(kind, parentKind string, depth int) string {
	k, ok := p.Kind(kind)
	if !ok {
		return ""
	}
	if parentKind != "" && !k.AnyParent && !slices.Contains(k.Under, parentKind) {
		return k.SitRule()
	}
	if k.MaxDepth > 0 && depth > k.MaxDepth {
		return k.SitRule()
	}
	return ""
}

// CheckLink checks a link from an item of kind from to an item of kind to ("" when the target is missing).
// It returns "" when the link is allowed, and otherwise the rule that rules it out.
func (p *Preset) CheckLink(typ, from, to string) string {
	lt, ok := p.LinkType(typ)
	if !ok {
		return fmt.Sprintf("link type %q is not one of: %s", typ, strings.Join(p.LinkTypeNames(), ", "))
	}
	if len(lt.From) > 0 && !slices.Contains(lt.From, from) {
		return fmt.Sprintf("%s links may start only at: %s", typ, strings.Join(lt.From, ", "))
	}
	if to != "" && len(lt.To) > 0 && !slices.Contains(lt.To, to) {
		return fmt.Sprintf("%s links may end only at: %s", typ, strings.Join(lt.To, ", "))
	}
	return ""
}
