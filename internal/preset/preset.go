// Package preset is the one place that knows which kinds, statuses, priorities
// and link types exist, where a kind may sit, and which kind renders to which
// doc. The engine and the format know none of it.
package preset

import (
	"slices"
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
	// DefaultClass is the class of Classes that an item of the kind with none counts as, if any.
	DefaultClass string
	// Rule says that items of the kind are rules that all work must follow, so an agent reads them in full before it starts.
	Rule bool
	// Eval says that items of the kind are checks: each may have a target, the value that was measured last, and a result.
	Eval bool
	// Taskset says that items of the kind are reusable verification suites or model checklists.
	Taskset bool
	// OnePerParent allows at most one item of the kind under each parent.
	OnePerParent bool
	// Board says that items of the kind are work that moves along the stages, so a verified one owes its proof.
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
	// Values are the keys of the values that a link of this type may carry.
	Values []string
}

// The keys of the values that a link may carry.
const (
	ValueResult  = "result"
	ValueTrigger = "trigger"
	ValueStep    = "step"
)

// Takes reports whether a link of the type may carry the value.
func (l LinkType) Takes(key string) bool { return slices.Contains(l.Values, key) }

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
	// ReserveOnWrite leaves existing document paths available until the plan doc is requested.
	ReserveOnWrite bool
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
	FileRoles []string
	LinkTypes []LinkType
	Docs      []Doc
	// DeliveryLink is the link type by which a checkpoint delivers an item, ShipLink the one by which a release ships one,
	// BlockLink the one by which an item stops another, DrawLink the one by which a screen draws a feature, and PassLink the one
	// by which a point on the road names an eval that must pass. WaitLink is the one by which a checkpoint, milestone or
	// release names the points on the roads that it waits for, which may be of any module. ReplaceLink is the one by
	// which a decision or a design rule replaces an earlier one, which stays as a record and is no longer to follow.
	DeliveryLink, ShipLink, BlockLink, DrawLink, PassLink, WaitLink, ReplaceLink string
	// DoneStatus is the status of an item that has been proven, and AskClass the class of one that needs a word from the owner.
	DoneStatus, AskClass string
	// Terms are the words of the vocabulary that help explains.
	Terms []Term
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
		{
			Name: "eval", Under: []string{"objective", "module"}, Unnumbered: true, Eval: true,
			Classes: []string{"verdict", "benchmark", "comparison", "threshold", "constraint", "measure"},
		},
		{Name: "taskset", Under: []string{"module"}, Unnumbered: true, Taskset: true},
		{Name: "feature", Under: []string{"feature", "module"}, MaxDepth: 3, Status: true, Class: true, Board: true},
		{Name: "checkpoint", Under: []string{"module"}, Status: true, Checkpoint: true},
		{Name: "milestone", Under: []string{"module"}, Status: true, Gate: true, Unnumbered: true},
		{Name: "release", Under: []string{"module"}, Status: true, Unnumbered: true},
		{Name: "issue", Under: []string{"module"}, Status: true, Board: true, Classes: []string{"discussion", "todo"}, DefaultClass: "todo"},
		{Name: "bug", Under: []string{"module"}, Status: true, Board: true},
		{Name: "task", AnyParent: true, Except: []string{"module", "doc", "section"}, Status: true, Board: true},
		{Name: "decision", Under: []string{"module"}},
		{Name: "design", Under: []string{"module"}, Rule: true},
		{Name: "screen", Under: []string{"screen", "module"}, MaxDepth: 2, Status: true, Board: true, Classes: []string{"screen", "part", "menu", "state"}},
		{Name: "story", Under: []string{"module"}, Status: true, Board: true},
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
	FileRoles:    []string{"prototype", "built", "exploration"},
	LinkTypes: []LinkType{
		{Name: "delivers", Inverse: "delivered-by", From: []string{"checkpoint"}, ToNot: []string{"module", "doc", "section"}, Values: []string{ValueStep}},
		{Name: "ships", Inverse: "shipped-by", From: []string{"release"}, ToNot: []string{"module", "doc", "section"}},
		{Name: "blocks", Inverse: "blocked-by"},
		{Name: "shapes", Inverse: "shaped-by", From: []string{"decision"}},
		{Name: "replaces", Inverse: "replaced-by", From: []string{"decision", "design"}, To: []string{"decision", "design"}},
		{Name: "draws", Inverse: "drawn-by", From: []string{"screen"}, To: []string{"feature", "story"}},
		{Name: "must-pass", Inverse: "must-pass-for", From: []string{"feature", "issue", "bug", "task", "screen", "story", "checkpoint", "milestone", "release"}, To: []string{"eval", "taskset"}, Values: []string{ValueResult}},
		{Name: "watches", Inverse: "watched-by", From: []string{"feature", "issue", "bug", "task", "screen", "story", "checkpoint", "milestone", "release"}, To: []string{"eval", "taskset"}},
		{Name: "waits-for", Inverse: "awaited-by", From: []string{"checkpoint", "milestone", "release"}, To: []string{"checkpoint", "milestone", "release"}},
		{Name: "checks", Inverse: "checked-by", From: []string{"eval"}},
		{Name: "serves", Inverse: "runs-on", From: []string{"taskset"}, To: []string{"eval"}},
		{Name: "relates", Inverse: "relates"},
		{Name: "covers", Inverse: "covered-by", From: []string{"story"}, To: []string{"feature", "screen", "objective"}, Values: []string{ValueStep}},
		{Name: "leads-to", Inverse: "reached-from", From: []string{"screen"}, To: []string{"screen"}, Values: []string{ValueTrigger}},
		{Name: "used-in", Inverse: "uses", From: []string{"screen"}, To: []string{"screen"}},
	},
	DeliveryLink: "delivers",
	ShipLink:     "ships",
	BlockLink:    "blocks",
	DrawLink:     "draws",
	PassLink:     "must-pass",
	WaitLink:     "waits-for",
	ReplaceLink:  "replaces",
	DoneStatus:   "verified",
	AskClass:     "discussion",
	Terms:        termsV1,
	Docs: []Doc{
		{File: "GOALS.md", Title: "Goals", Parts: []Part{{Kind: "objective", With: "eval", Title: "Objectives"}, {Kind: "taskset", Title: "Tasksets"}}, Plan: true},
		{File: "FEATURES.md", Title: "Features", Parts: []Part{{Kind: "feature"}}, Plan: true},
		{File: "ROADMAP.md", Title: "Roadmap", Parts: []Part{{Kind: "checkpoint", With: "milestone"}}, Plan: true},
		{File: "RELEASES.md", Title: "Releases", Parts: []Part{{Kind: "release"}}, Plan: true},
		{File: "ISSUES.md", Title: "Issues", Parts: []Part{{Kind: "issue", Title: "Issues"}, {Kind: "bug", Title: "Bugs"}}, Plan: true},
		{File: "DECISIONS.md", Title: "Decisions", Parts: []Part{{Kind: "decision", ByTag: true}}, Plan: true},
		{File: "DESIGNS.md", Title: "Designs", Parts: []Part{{Kind: "design", ByTag: true}}},
		{File: "UIUX.md", Title: "UI and UX", Parts: []Part{{Kind: "screen"}}},
		{File: "STORIES.md", Title: "User stories", Parts: []Part{{Kind: "story"}}, Plan: true, ReserveOnWrite: true},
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

// BoardKinds lists the kinds of work that moves along the stages: the work kinds and the screens.
func (p *Preset) BoardKinds() []string {
	var out []string
	for _, k := range p.Kinds {
		if k.Board {
			out = append(out, k.Name)
		}
	}
	return out
}

// WorkKinds lists the schedulable work kinds: the kinds of BoardKinds other than the screens.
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

// ValidFileRole reports whether the preset has the attachment role.
func (p *Preset) ValidFileRole(v string) bool { return slices.Contains(p.FileRoles, v) }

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

// ClassKinds lists the kinds whose items take the shared classes, which say what a feature is worth to its users.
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

// ClassOf gives the class that an item counts as: its own, or else the default of its kind, or "" when its kind has none.
func (p *Preset) ClassOf(kind, class string) string {
	if class != "" {
		return class
	}
	k, ok := p.Kind(kind)
	switch {
	case !ok:
		return ""
	case k.Class:
		return p.DefaultClass
	}
	return k.DefaultClass
}

// AllClasses lists every class of the preset: the shared ones, which say what a feature is worth, and those of one kind only.
func (p *Preset) AllClasses() []string {
	out := slices.Clone(p.Classes)
	for _, k := range p.Kinds {
		out = append(out, k.Classes...)
	}
	return out
}
