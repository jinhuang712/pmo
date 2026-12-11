// Package preset is the one place that knows which kinds, statuses, priorities
// and link types exist, where a kind may sit, and which kind renders to which
// doc. The engine and the format know none of it.
package preset

import (
	"fmt"
	"slices"
	"strings"
)

// Role is what a kind does besides being an item.
type Role string

// The roles a kind may have.
const (
	// RoleModule is a unit of management: the items under it have their own docs, in the folder at its path.
	RoleModule Role = "module"
	// RoleDoc is a doc someone wrote: it is written to the file at its path.
	RoleDoc Role = "doc"
	// RoleSection is a heading in a doc.
	RoleSection Role = "section"
	// RolePage is a doc with no title heading: the file at its path.
	RolePage Role = "page"
	// RoleLead is the text before the title of a doc, with no heading.
	RoleLead Role = "lead"
)

// Kind is a kind of item and the rule for where it may sit.
type Kind struct {
	Name string
	Role Role
	// Under lists the kinds it may sit under.
	Under []string
	// AnyParent lets it sit under an item of any kind but those in Except.
	AnyParent bool
	Except    []string
	// NeedsParent forbids it at the root.
	NeedsParent bool
	// MaxDepth is the deepest level it may reach among its own kind: a kind that sits
	// under itself counts the chain, counting the first as 1. 0 means no limit.
	MaxDepth int
	// Status says that the kind has a status. A kind without one takes none.
	Status bool
	// Path says that the kind has a path and needs one.
	Path bool
	// Class says that items of the kind may have a class.
	Class bool
	// Classes are the classes that only items of this kind have, such as the types of an eval.
	Classes []string
	// Rule says that items of the kind are rules that all work must follow, so an agent reads them in full before it starts.
	Rule bool
	// Eval says that items of the kind are checks: each may have a target, the value that was measured last, and a result.
	Eval bool
	// Taskset says that items of the kind are reusable verification suites or model checklists.
	Taskset bool
	// OnePerParent allows at most one item of the kind under each parent.
	OnePerParent bool
	// Board puts the kind on the board when no kind is asked for.
	Board bool
	// Checkpoint says that the kind is a point on the road that other items are delivered by.
	Checkpoint bool
	// Gate says that the kind is a bar across the road: it is cleared once every checkpoint before it is reached and its own bar is met.
	Gate bool
	// Unnumbered says that items of the kind go by their title alone.
	Unnumbered bool
}

// Status is a stage of an item.
type Status struct {
	Name  string
	Mark  string
	Means string
	// Closed says that an item at this status is done with: nothing more is to be done about it.
	Closed bool
	// Side says that the status lies beside the main line. An item there keeps the stage it left.
	Side bool
}

// LinkType is a relation between two items.
type LinkType struct {
	Name    string
	Inverse string // how the relation reads from the target's side
	From    []string
	To      []string // empty means any kind
	ToNot   []string // kinds it may not end at
}

// Part is one kind of item that a doc shows. A doc with one part has no heading for it.
type Part struct {
	Kind string
	// With is a second kind that stands among the items of the first, in their order, such as the milestones between checkpoints.
	With  string
	Title string
	// ByTag says that the summary of the part stands by tag, since its items have no tree and no stage to find one by.
	ByTag bool
}

// Shows reports whether the part shows items of the kind.
func (p Part) Shows(kind string) bool { return kind != "" && (kind == p.Kind || kind == p.With) }

// Doc is a generated Markdown file that shows the trees of one or more kinds.
// Each module has one, in the folder at its path, and the items under no module have one next to the store.
type Doc struct {
	File  string
	Title string
	Parts []Part
	// Plan says that the doc is a doc of the plan. Its readers work on the project and read the plan on the dashboard
	// and with the pmo commands, so pmo makes the doc and writes no file. A doc for readers outside the work is written.
	Plan bool
}

// Preset is a set of kinds, statuses, priorities, link types and docs.
type Preset struct {
	Kinds      []Kind
	Statuses   []Status
	Priorities []string
	Classes    []string
	// DefaultClass is the class that an item with none counts as.
	DefaultClass string
	Efforts      []string
	// Results are what a check came to: the first is the one that passes.
	Results   []string
	LinkTypes []LinkType
	Docs      []Doc
	// DeliveryLink is the link type by which a checkpoint delivers an item, ShipLink the one by which a release ships one,
	// BlockLink the one by which an item stops another, DrawLink the one by which a screen draws a feature, and PassLink the one
	// by which a point on the road names an eval that must pass. WaitLink is the one by which a milestone or a release names
	// the points on the roads that it waits for, which may be of any module.
	DeliveryLink, ShipLink, BlockLink, DrawLink, PassLink, WaitLink string
	// DoneStatus is the status of an item that has been proven, and AskClass the class of one that needs a word from the owner.
	DoneStatus, AskClass string
}

// V1 is the preset of version 1.
var V1 = &Preset{
	Kinds: []Kind{
		{Name: "module", Role: RoleModule, Path: true},
		{Name: "doc", Role: RoleDoc, Under: []string{"module"}, Path: true},
		{Name: "page", Role: RolePage, Under: []string{"module"}, Path: true},
		{Name: "lead", Role: RoleLead, Under: []string{"doc", "module"}, NeedsParent: false, OnePerParent: true},
		{Name: "section", Role: RoleSection, Under: []string{"doc", "page", "section"}, NeedsParent: true, MaxDepth: 5},
		{Name: "objective", Under: []string{"module"}, Unnumbered: true},
		{Name: "eval", Under: []string{"objective", "module"}, Unnumbered: true, Eval: true,
			Classes: []string{"verdict", "benchmark", "comparison", "threshold", "constraint", "measure"}},
		{Name: "taskset", Under: []string{"module"}, Unnumbered: true, Taskset: true},
		{Name: "feature", Under: []string{"feature", "module"}, MaxDepth: 3, Status: true, Class: true, Board: true},
		{Name: "checkpoint", Under: []string{"module"}, Status: true, Checkpoint: true},
		{Name: "milestone", Under: []string{"module"}, Status: true, Gate: true, Unnumbered: true},
		{Name: "release", Under: []string{"module"}, Status: true, Unnumbered: true},
		{Name: "issue", Under: []string{"module"}, Status: true, Board: true, Classes: []string{"discussion", "todo"}},
		{Name: "bug", Under: []string{"module"}, Status: true, Board: true},
		{Name: "task", AnyParent: true, Except: []string{"module", "doc", "section"}, Status: true, Board: true},
		{Name: "decision", Under: []string{"module"}},
		{Name: "design", Under: []string{"module"}, Rule: true},
		{Name: "screen", Under: []string{"module"}, Status: true, Board: true},
	},
	Statuses: []Status{
		{Name: "idea", Mark: "💭", Means: "raised and not yet agreed"},
		{Name: "agreed", Mark: "⬜", Means: "we will do it"},
		{Name: "specced", Mark: "📐", Means: "how it works is written down"},
		{Name: "building", Mark: "🟨", Means: "work has started"},
		{Name: "claimed", Mark: "❔", Means: "said to be done and not yet proven"},
		{Name: "on-hold", Mark: "⏸️", Means: "we chose to wait", Side: true},
		{Name: "halted", Mark: "🟥", Means: "something stopped it, and it cannot go on until that is solved", Side: true},
		{Name: "verified", Mark: "✅", Means: "proven", Closed: true},
		{Name: "not-planned", Mark: "🚫", Means: "we will not do it", Closed: true, Side: true},
		{Name: "archived", Mark: "📦", Means: "done with, and out of the daily views", Closed: true, Side: true},
	},
	Priorities:   []string{"P0", "P1", "P2", "P3"},
	Classes:      []string{"magical", "must-have", "good-to-have", "normal"},
	DefaultClass: "normal",
	Efforts:      []string{"S", "M", "L", "XL"},
	Results:      []string{"met", "missed"},
	LinkTypes: []LinkType{
		{Name: "delivers", Inverse: "delivered-by", From: []string{"checkpoint"}, ToNot: []string{"module", "doc", "section"}},
		{Name: "ships", Inverse: "shipped-by", From: []string{"release"}, ToNot: []string{"module", "doc", "section"}},
		{Name: "blocks", Inverse: "blocked-by"},
		{Name: "shapes", Inverse: "shaped-by", From: []string{"decision"}},
		{Name: "replaces", Inverse: "replaced-by", From: []string{"decision", "design"}, To: []string{"decision", "design"}},
		{Name: "draws", Inverse: "drawn-by", From: []string{"screen"}, To: []string{"feature"}},
		{Name: "must-pass", Inverse: "must-pass-for", From: []string{"feature", "issue", "bug", "task", "screen", "checkpoint", "milestone", "release"}, To: []string{"eval", "taskset"}},
		{Name: "watches", Inverse: "watched-by", From: []string{"feature", "issue", "bug", "task", "screen", "checkpoint", "milestone", "release"}, To: []string{"eval", "taskset"}},
		{Name: "waits-for", Inverse: "awaited-by", From: []string{"milestone", "release"}, To: []string{"checkpoint", "milestone", "release"}},
		{Name: "checks", Inverse: "checked-by", From: []string{"eval"}},
		{Name: "serves", Inverse: "runs-on", From: []string{"taskset"}, To: []string{"eval"}},
		{Name: "relates", Inverse: "relates"},
	},
	DeliveryLink: "delivers",
	ShipLink:     "ships",
	BlockLink:    "blocks",
	DrawLink:     "draws",
	PassLink:     "must-pass",
	WaitLink:     "waits-for",
	DoneStatus:   "verified",
	AskClass:     "discussion",
	Docs: []Doc{
		{File: "GOALS.md", Title: "Goals", Parts: []Part{{Kind: "objective", With: "eval", Title: "Objectives"}, {Kind: "taskset", Title: "Task sets"}}, Plan: true},
		{File: "FEATURES.md", Title: "Features", Parts: []Part{{Kind: "feature"}}, Plan: true},
		{File: "ROADMAP.md", Title: "Roadmap", Parts: []Part{{Kind: "checkpoint", With: "milestone"}}, Plan: true},
		{File: "RELEASES.md", Title: "Releases", Parts: []Part{{Kind: "release"}}, Plan: true},
		{File: "ISSUES.md", Title: "Issues", Parts: []Part{{Kind: "issue", Title: "Issues"}, {Kind: "bug", Title: "Bugs"}}, Plan: true},
		{File: "DECISIONS.md", Title: "Decisions", Parts: []Part{{Kind: "decision", ByTag: true}}, Plan: true},
		{File: "DESIGNS.md", Title: "Designs", Parts: []Part{{Kind: "design", ByTag: true}}},
		{File: "UIUX.md", Title: "UI and UX", Parts: []Part{{Kind: "screen"}}},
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

// IsClosed reports whether the status is one that an item is done with. A status the preset does not know is open.
func (p *Preset) IsClosed(status string) bool {
	s, ok := p.Status(status)
	return ok && s.Closed
}

// SideNames lists the statuses beside the main line.
func (p *Preset) SideNames() []string {
	var out []string
	for _, s := range p.Statuses {
		if s.Side {
			out = append(out, s.Name)
		}
	}
	return out
}

// IsSide reports whether the status lies beside the main line.
func (p *Preset) IsSide(status string) bool {
	s, ok := p.Status(status)
	return ok && s.Side
}

// BoardKinds lists the kinds that the board shows when no kind is asked for.
func (p *Preset) BoardKinds() []string {
	var out []string
	for _, k := range p.Kinds {
		if k.Board {
			out = append(out, k.Name)
		}
	}
	return out
}

// WorkKinds lists the schedulable work kinds on the board (board kinds other than UI screens).
func (p *Preset) WorkKinds() []string {
	var exclude []string
	if lt, ok := p.LinkType(p.DrawLink); ok {
		exclude = lt.From
	}
	var out []string
	for _, k := range p.Kinds {
		if k.Board && !slices.Contains(exclude, k.Name) {
			out = append(out, k.Name)
		}
	}
	return out
}

// kindWith is the first kind that passes the test, or "" when none does.
func (p *Preset) kindWith(test func(Kind) bool) string {
	if i := slices.IndexFunc(p.Kinds, test); i >= 0 {
		return p.Kinds[i].Name
	}
	return ""
}

// CheckpointKind is the kind that delivers other items, or "" when none does.
func (p *Preset) CheckpointKind() string {
	return p.kindWith(func(k Kind) bool { return k.Checkpoint })
}

// GateKind is the kind that is a bar across the road, or "" when none is.
func (p *Preset) GateKind() string { return p.kindWith(func(k Kind) bool { return k.Gate }) }

// TasksetKind is the kind that holds reusable verification suites or model checklists, or "" when none does.
func (p *Preset) TasksetKind() string { return p.kindWith(func(k Kind) bool { return k.Taskset }) }

// ValidResult reports whether the preset has the check result.
func (p *Preset) ValidResult(v string) bool { return slices.Contains(p.Results, v) }

// EvalSatisfied reports whether an eval with the given class, value, result, and proof passes.
func (p *Preset) EvalSatisfied(class, value, result, proof string) bool {
	return p.Passes(result) || (class == "measure" && result == "" && value != "" && proof != "")
}

// IsAway reports whether the status puts an item away: it is done with and beside the main line, so it is no longer owed.
func (p *Preset) IsAway(status string) bool { return p.IsClosed(status) && p.IsSide(status) }

// StageIndex is how far along the main line a status is, or -1 for one beside it.
func (p *Preset) StageIndex(status string) int {
	n := 0
	for _, s := range p.Statuses {
		switch {
		case s.Side:
			continue
		case s.Name == status:
			return n
		}
		n++
	}
	return -1
}

// ClassKinds lists the kinds whose items may have a class that says what they are worth.
func (p *Preset) ClassKinds() []string {
	var out []string
	for _, k := range p.Kinds {
		if k.Class {
			out = append(out, k.Name)
		}
	}
	return out
}

// Mark returns the mark of a status, or "?" for one the preset does not know.
func (p *Preset) Mark(status string) string {
	if s, ok := p.Status(status); ok {
		return s.Mark
	}
	return "?"
}

// ClassesOf lists the classes that items of the kind may have.
func (p *Preset) ClassesOf(k Kind) []string {
	if k.Class {
		return p.Classes
	}
	return k.Classes
}

// AllClasses lists every class of the preset: those that say what an item is worth, and those of one kind only.
func (p *Preset) AllClasses() []string {
	out := slices.Clone(p.Classes)
	for _, k := range p.Kinds {
		out = append(out, k.Classes...)
	}
	return out
}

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
