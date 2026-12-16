package preset

import (
	"fmt"
	"slices"
	"strings"
)

// Passes reports whether a result is the one that passes.
func (p *Preset) Passes(result string) bool { return len(p.Results) > 0 && result == p.Results[0] }

// EvalState is what is known of a check.
type EvalState struct{ Name, Mark string }

// EvalStates are the states of a check, from what passes to what nobody has measured.
var EvalStates = []EvalState{{"met", "✅"}, {"missed", "❌"}, {"recorded", "📊"}, {"not measured", "⬜"}}

// EvalState reads the state of a check from its last value and its result. A value with no result is recorded, and nothing judges it.
func (p *Preset) EvalState(value, result string) EvalState {
	switch {
	case p.Passes(result):
		return EvalStates[0]
	case result != "":
		return EvalStates[1]
	case value != "":
		return EvalStates[2]
	}
	return EvalStates[3]
}

// ValidEffort reports whether the preset has the effort.
func (p *Preset) ValidEffort(v string) bool { return slices.Contains(p.Efforts, v) }

// IsDocFile reports whether items of the kind are written as the file at their path: a doc or a page.
func (k Kind) IsDocFile() bool { return k.Role == RoleDoc || k.Role == RolePage }

// IsDocNode reports whether the kind is a generated document or part of one (doc, page, section or lead).
func (k Kind) IsDocNode() bool { return k.IsDocFile() || k.Role == RoleSection || k.Role == RoleLead }

// IsTracked reports whether changes to items of this kind represent tracked work, delivery or quality progress.
func (k Kind) IsTracked() bool { return k.Status || k.Eval }

// RoadStopKinds lists the kinds that wait on other stops on the roadmap.
func (p *Preset) RoadStopKinds() []string {
	link, _ := p.LinkType(p.WaitLink)
	return link.From
}

// DeliveryWork controls scheduling advice. A delivery may also name a
// reference or a road stop without making either a piece of work.
func (p *Preset) DeliveryWork(kind string) bool {
	k, ok := p.Kind(kind)
	return ok && k.IsTracked() && !slices.Contains(p.RoadStopKinds(), kind) &&
		p.CheckLink(p.DeliveryLink, p.CheckpointKind(), kind) == ""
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

// DocOf returns the doc that shows the kind, and the part of the doc that is the kind.
func (p *Preset) DocOf(kind string) (Doc, Part, bool) {
	for _, d := range p.Docs {
		for _, part := range d.Parts {
			if part.Shows(kind) {
				return d, part, true
			}
		}
	}
	return Doc{}, Part{}, false
}

// DocByFile returns the doc of the preset with the given file name.
func (p *Preset) DocByFile(file string) (Doc, bool) {
	for _, d := range p.Docs {
		if d.File == file {
			return d, true
		}
	}
	return Doc{}, false
}

// DocFiles lists the file names of the docs of the preset in order.
func (p *Preset) DocFiles() []string {
	out := make([]string, len(p.Docs))
	for i, d := range p.Docs {
		out[i] = d.File
	}
	return out
}

// KindOfRole returns the kind that has the role, or "" when none has.
func (p *Preset) KindOfRole(r Role) string {
	return p.kindWith(func(k Kind) bool { return k.Role == r })
}

// HasStatus reports whether items of the kind have a status. An unknown kind is taken to have one.
func (p *Preset) HasStatus(kind string) bool {
	k, ok := p.Kind(kind)
	return !ok || k.Status
}

// Display turns a name such as "not-planned" into words.
func Display(name string) string { return strings.ReplaceAll(name, "-", " ") }

// SitRule describes in words where a kind may sit.
func (k Kind) SitRule() string {
	where := "the root"
	switch {
	case k.AnyParent && len(k.Except) > 0:
		where = "the root or under any item but " + strings.Join(k.Except, ", ")
	case k.AnyParent:
		where = "the root or under any item"
	case len(k.Under) > 0 && k.NeedsParent:
		where = "under " + strings.Join(k.Under, " or ")
	case len(k.Under) > 0:
		where = "the root or under " + strings.Join(k.Under, " or ")
	}
	rule := fmt.Sprintf("%s may sit at %s", k.Name, where)
	if k.MaxDepth > 0 {
		rule += fmt.Sprintf(", to %d levels", k.MaxDepth)
	}
	return rule
}

// Rule describes in words which kinds a link of the type joins, how it reads from its target, and the values it carries.
func (l LinkType) Rule() string {
	kinds := func(names []string) string {
		if len(names) == 0 {
			return "any kind"
		}
		return strings.Join(names, ", ")
	}
	to := kinds(l.To)
	if len(l.ToNot) > 0 {
		to += " but " + strings.Join(l.ToNot, ", ")
	}
	rule := fmt.Sprintf("%s: from %s to %s, read back as %s", l.Name, kinds(l.From), to, l.Inverse)
	if len(l.Values) > 0 {
		rule += ", with " + strings.Join(l.Values, ", ")
	}
	return rule
}

// CheckSit checks a kind against the kind of its parent ("" for the root) and its depth among its own kind.
// It returns "" when the place is allowed, and otherwise the rule that rules it out.
func (p *Preset) CheckSit(kind, parentKind string, depth int) string {
	k, ok := p.Kind(kind)
	if !ok {
		return ""
	}
	switch {
	case parentKind == "" && k.NeedsParent:
		return k.SitRule()
	case parentKind != "" && !k.mayHaveParent(parentKind):
		return k.SitRule()
	case k.MaxDepth > 0 && depth > k.MaxDepth:
		return k.SitRule()
	}
	return ""
}

func (k Kind) mayHaveParent(parentKind string) bool {
	if k.AnyParent {
		return !slices.Contains(k.Except, parentKind)
	}
	return slices.Contains(k.Under, parentKind)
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
	if slices.Contains(lt.ToNot, to) {
		return fmt.Sprintf("%s links may not end at: %s", typ, strings.Join(lt.ToNot, ", "))
	}
	return ""
}
