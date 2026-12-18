// Package index answers the read commands about a model: it lays the items out, gathers the links, the former IDs
// and the references, and finds the problems of the store, all in Go.
package index

import (
	"cmp"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
)

// Index is a model loaded into memory. It is read-only after Build, and not safe for use by more than one
// goroutine at a time.
type Index struct {
	p            *preset.Preset
	m            *store.Model   // the model, with every pointer at a current ID
	rows         []Row          // every item, laid out, in tree order
	at           map[string]int // the place of each item in rows
	links        []LinkRow      // every link, by source, type and target
	linksOut     map[string][]int
	linksIn      map[string][]int
	was          map[string][]string // the former IDs of each item
	heldBy       map[string][]string // the items that had each former ID
	tagCount     int
	version      int      // the version of the format of the store
	writes       []string // the docs of the plan that the project asked to have written, in order
	i18n         []string // the translation file setting for the dashboard, if configured
	docsDir      []string // optional subfolder for root generated preset docs
	designBases  []string
	prototypeDir []string
	leaves       []string // the patterns of the files that pmo leaves alone

	fetch      func() (map[string]string, error) // reads the bodies of the model
	rewrite    func(ptr string) string           // puts a current ID for a former one in a body, or nil
	bodiesOnce sync.Once
	raw        map[string]string // the body of each item that has one, by ID, as the model holds it
	bodiesErr  error
	allOnce    sync.Once
	bodies     map[string]string // the bodies with every reference at a current ID, once Bodies is called
	refsOnce   sync.Once
	refsTo     map[string][]string // the items whose body refers to each ID
	refsErr    error
}

// Row is an item as the read commands show it.
type Row struct {
	ID      string `json:"id"`
	Number  string `json:"number"`
	Kind    string `json:"kind"`
	Title   string `json:"title"`
	Summary string `json:"summary,omitempty"`
	Status  string `json:"status,omitempty"`
	// From is the stage the item left, while its status lies beside the main line.
	From string `json:"from,omitempty"`
	// Proof says what proved the item.
	Proof string `json:"proof,omitempty"`
	// Note holds an attention or handoff note attached to the item.
	Note     string `json:"note,omitempty"`
	Priority string `json:"priority,omitempty"`
	Class    string `json:"class,omitempty"`
	Effort   string `json:"effort,omitempty"`
	// Target is what a check must come to, Value what it last came to, and Result whether that passes.
	Target string `json:"target,omitempty"`
	Value  string `json:"value,omitempty"`
	Result string `json:"result,omitempty"`
	// Tags are the labels of the item, in order. List fills them.
	Tags []string `json:"tags,omitempty"`
	// Scopes are path prefixes this item applies to, in order.
	Scopes []string `json:"scopes,omitempty"`
	// On lists kinds this item stands for by default, in order.
	On []string `json:"on,omitempty"`
	// Body is filled only by queries that explicitly ask for full item bodies.
	Body string `json:"body,omitempty"`
	// Files are the paths of the files that hang on the item, in order.
	Files     []string          `json:"files,omitempty"`
	FileRoles map[string]string `json:"file_roles,omitempty"`
	Parent    string            `json:"parent,omitempty"`
	Rank      string            `json:"rank"`
	// Step is the item's direct delivery position, empty when absent or when its deliveries disagree.
	Step string `json:"step,omitempty"`
	// Path is where the item is written as a doc, for a kind that has a path.
	Path string `json:"path,omitempty"`
	// Module is the module the item belongs to, and empty for an item under none.
	Module string `json:"module,omitempty"`
	// Replaced says, of a decision or a design rule that another replaces, what replaced it, as Replaced gives it. A
	// read fills it, and it is empty for any other item.
	Replaced *Replaced `json:"replaced,omitempty"`
	// Facts are the facts that pmo derives for the item and that a read was asked for, under their own names.
	*Facts
	// EParent is the parent as laid out: empty for the root and for a parent that names no item.
	EParent string `json:"-"`
	Depth   int    `json:"-"`
	// KDepth counts the chain of the item's own kind that ends at it, counting the first as 1.
	KDepth int `json:"-"`
	// Order sorts items in tree order. It is empty for an item on a parent loop.
	Order string `json:"-"`
}

// Placed reports whether the item is reached from the root.
func (r Row) Placed() bool { return r.Order != "" }

// NoNumber stands for the number of an item whose kind has none.
const NoNumber = "-"

// Label names the item for a reader: its number and its title, or the title alone for a kind with no numbers.
func (r Row) Label() string {
	if r.Number == NoNumber {
		return r.Title
	}
	return r.NumberOrMark() + " " + r.Title
}

// Mark is what stands before the item in a line: the mark of its stage, or of its result for a check, and "" for an item that has neither.
func (r Row) Mark(p *preset.Preset) string {
	if k, ok := p.Kind(r.Kind); ok && k.Eval {
		return p.EvalState(r.Value, r.Result).Mark
	}
	if r.Status == "" {
		return ""
	}
	return p.Mark(r.Status)
}

// unnumber takes the number off an item whose kind has none.
func (x *Index) unnumber(r *Row) {
	if k, ok := x.p.Kind(r.Kind); ok && k.Unnumbered {
		r.Number = NoNumber
	}
}

// NumberOrMark is the number of the item, or "?" when it is on a parent loop.
func (r Row) NumberOrMark() string {
	if r.Number == "" {
		return "?"
	}
	return r.Number
}

// out is a row as a question gives it: a copy, with the number taken off for a kind that has none.
func (x *Index) out(r Row) Row {
	x.unnumber(&r)
	r.FileRoles = maps.Clone(r.FileRoles)
	return r
}

// rowsOf gives the rows of the IDs, in tree order.
func (x *Index) rowsOf(ids []string) []Row {
	places := make([]int, 0, len(ids))
	for _, id := range ids {
		if k, ok := x.at[id]; ok {
			places = append(places, k)
		}
	}
	slices.Sort(places)
	places = slices.Compact(places)
	out := make([]Row, len(places))
	for i, k := range places {
		out[i] = x.out(x.rows[k])
	}
	return out
}

// TagCount is how many items have a tag.
type TagCount struct {
	Tag   string
	Items int
}

// Tags lists the tags of the project with how many items have each, by tag.
func (x *Index) Tags() ([]TagCount, error) {
	count := map[string]int{}
	for _, r := range x.rows {
		for _, t := range r.Tags {
			count[t]++
		}
	}
	out := make([]TagCount, 0, len(count))
	for _, t := range slices.Sorted(maps.Keys(count)) {
		out = append(out, TagCount{Tag: t, Items: count[t]})
	}
	return out, nil
}

// Filter narrows List. An empty field keeps everything.
type Filter struct {
	Kinds      []string
	Statuses   []string
	Priorities []string
	// Classes keeps the items that count as any of these classes: their own, or else the default of their kind.
	Classes []string
	Efforts []string
	// Tags keeps the items that have any of these tags.
	Tags []string
	// In keeps the descendants of this item (a full ID).
	In string
}

// keeps reports whether a row passes the filter. under is the Order of the item of In, and class the class that the
// row counts as, which is the default of its kind when it has none.
func (f Filter) keeps(r Row, under, class string) bool {
	in := func(vals []string, v string) bool { return len(vals) == 0 || slices.Contains(vals, v) }
	switch {
	case !in(f.Kinds, r.Kind), !in(f.Statuses, r.Status), !in(f.Priorities, r.Priority), !in(f.Classes, class), !in(f.Efforts, r.Effort):
		return false
	case len(f.Tags) > 0 && !slices.ContainsFunc(r.Tags, func(t string) bool { return slices.Contains(f.Tags, t) }):
		return false
	case f.In != "":
		return under != "" && len(r.Order) > len(under) && strings.HasPrefix(r.Order, under)
	}
	return true
}

// Keeps reports whether a row passes the filter by its own fields, whatever it is under.
func (x *Index) Keeps(f Filter, r Row) bool {
	f.In = ""
	return f.keeps(r, "", x.p.ClassOf(r.Kind, r.Class))
}

// List returns the items that pass the filter, in tree order.
func (x *Index) List(f Filter) ([]Row, error) {
	under := ""
	if k, ok := x.at[f.In]; ok && f.In != "" {
		under = x.rows[k].Order
	}
	var out []Row
	if f.In == "" && len(f.Kinds)+len(f.Statuses)+len(f.Priorities)+len(f.Classes)+len(f.Efforts)+len(f.Tags) == 0 {
		out = make([]Row, 0, len(x.rows))
	}
	for _, r := range x.rows {
		if f.keeps(r, under, x.p.ClassOf(r.Kind, r.Class)) {
			out = append(out, x.out(r))
		}
	}
	return out, nil
}

// Get returns one item.
func (x *Index) Get(id string) (Row, bool, error) {
	k, ok := x.at[id]
	if !ok {
		return Row{}, false, nil
	}
	return x.out(x.rows[k]), true, nil
}

// Body returns the body of an item.
func (x *Index) Body(id string) (string, error) {
	if err := x.ensureBodies(); err != nil {
		return "", err
	}
	return x.current(x.raw[id]), nil
}

// Children returns the items whose parent is id, in order.
func (x *Index) Children(id string) ([]Row, error) {
	var out []Row
	for _, r := range x.rows {
		if r.Parent == id {
			out = append(out, x.out(r))
		}
	}
	slices.SortFunc(out, func(a, b Row) int { return cmp.Or(strings.Compare(a.Rank, b.Rank), strings.Compare(a.ID, b.ID)) })
	return out, nil
}

// Edge is a link as seen from one end.
type Edge struct {
	Type string
	// Other is the item at the other end; its ID is empty when the link names no item.
	Other   Row
	OtherID string
	// Step is the value step that the link holds: the place of its target in the work of its source. It is the
	// same from both ends, and empty in a store of version 1, where the item holds its place.
	Step string
	// Result is the value result that a must-pass link holds in a store of version 2.
	Result string
	// Trigger is the action that leads from one screen to another.
	Trigger string
}

// Missing reports whether the other end names no item.
func (e Edge) Missing() bool { return e.Other.ID == "" }

// edge is a link seen from one end: the row of the item at the other end, without its tags and files, with the
// step that is given, or no row when the other end names no item.
func (x *Index) edge(typ, other, step string) Edge {
	e := Edge{Type: typ, OtherID: other}
	if k, ok := x.at[other]; ok {
		row := x.rows[k]
		row.Tags, row.Files, row.FileRoles, row.Step = nil, nil, nil, step
		e.Other = x.out(row)
	}
	return e
}

// onLink gives an edge the values of its link, which only a store of version 2 holds.
func (x *Index) onLink(e Edge, l LinkRow) Edge {
	if x.version >= 2 {
		e.Step = l.Step
		if !l.Unconfirmed {
			e.Result = l.Result
		}
		e.Trigger = l.Trigger
	}
	return e
}

// sortEdges puts edges in the order of their type, and then of the item at the other end in tree order, those that
// name no item last.
func sortEdges(edges []Edge) {
	placed := func(e Edge) int {
		if e.Other.Placed() {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(edges, func(a, b Edge) int {
		return cmp.Or(strings.Compare(a.Type, b.Type), cmp.Compare(placed(a), placed(b)),
			strings.Compare(a.Other.Order, b.Other.Order), strings.Compare(a.OtherID, b.OtherID))
	})
}

// LinksOut returns the links that start at id, in tree order of their targets. What a checkpoint delivers comes in
// the order of its work. The step of the item at the other end is its place in the work of id, which the link holds.
func (x *Index) LinksOut(id string) ([]Edge, error) {
	var out []Edge
	for _, i := range x.linksOut[id] {
		l := x.links[i]
		out = append(out, x.onLink(x.edge(l.Type, l.Dst, l.Step), l))
	}
	sortEdges(out)
	x.sortWork(out)
	return out, nil
}

// LinksIn returns the links that end at id, in tree order of their sources.
func (x *Index) LinksIn(id string) ([]Edge, error) {
	var out []Edge
	for _, i := range x.linksIn[id] {
		l := x.links[i]
		if src, ok := x.at[l.Src]; ok {
			out = append(out, x.onLink(x.edge(l.Type, l.Src, x.rows[src].Step), l))
		}
	}
	sortEdges(out)
	return out, nil
}

// ReferredBy returns the items whose body refers to id. It reads the references of the bodies that hold the
// reference as text, and not of every body.
func (x *Index) ReferredBy(id string) ([]Row, error) {
	if err := x.ensureBodies(); err != nil {
		return nil, err
	}
	names := []string{"[[" + id + "]]"}
	for _, w := range x.was[id] {
		if x.rewrite != nil && x.rewrite(w) == id {
			names = append(names, "[["+w+"]]")
		}
	}
	var srcs []string
	for src, body := range x.raw {
		if slices.ContainsFunc(names, func(n string) bool { return strings.Contains(body, n) }) && x.refersTo(body, id) {
			srcs = append(srcs, src)
		}
	}
	return x.rowsOf(srcs), nil
}

// refersTo says whether a body refers to id, also by a former ID of it.
func (x *Index) refersTo(body, id string) bool {
	for _, dst := range store.Refs(body) {
		if dst == id || x.rewrite != nil && x.rewrite(dst) == id {
			return true
		}
	}
	return false
}

// Blockers lists what stops an item from being removed: its children, the other
// items that link to it, and the other items that refer to it in a body.
type Blockers struct {
	Children []Row
	LinkedBy []Row
	ReferBy  []Row
}

// Any reports whether there is anything.
func (b Blockers) Any() bool { return len(b.Children)+len(b.LinkedBy)+len(b.ReferBy) > 0 }

// RemovalBlockers finds what stops the removal of id.
func (x *Index) RemovalBlockers(id string) (Blockers, error) {
	var b Blockers
	if err := x.ensureRefs(); err != nil {
		return b, err
	}
	var err error
	if b.Children, err = x.Children(id); err != nil {
		return b, err
	}
	var linkers []string
	for _, i := range x.linksIn[id] {
		linkers = append(linkers, x.links[i].Src)
	}
	others := func(ids []string) []string {
		return slices.DeleteFunc(slices.Clone(ids), func(s string) bool { return s == id })
	}
	b.LinkedBy, b.ReferBy = x.rowsOf(others(linkers)), x.rowsOf(others(x.refsTo[id]))
	return b, nil
}

// Replaced says, of a decision or a design rule that another replaces, what replaced it and which guidance is current
// now: the items at the ends of the chains of replaces links that start from it. A loop leaves no current guidance on
// its way, and two items at the ends leave two, which a reader must settle. It is derived from the links.
type Replaced struct {
	// By are the items that name it in a replaces link.
	By []string `json:"by"`
	// Current are the items at the ends of its chains, which nothing replaces.
	Current []string `json:"current"`
	// Loop says that a chain comes back to an item it passed.
	Loop bool `json:"loop,omitempty"`
}

// Facts are the facts that pmo derives for an item, each set only when a read asks for it and it applies to the
// item. A count that applies is set even when it is 0.
type Facts struct {
	// OpenWaits counts the open items that an open checkpoint, milestone or release waits for: through waits-for, and
	// on through an open milestone or release, which counts too, to the checkpoints it waits for.
	OpenWaits *int `json:"open_waits,omitempty"`
	// RoadDepth is the layer of an open checkpoint, milestone or release among the open ones: 1 when it waits for
	// none of them, else one more than the deepest it waits for. It is unset in and behind a cycle of waits.
	RoadDepth *int `json:"road_depth,omitempty"`
	// WaitCycle says that an open checkpoint, milestone or release waits for itself through open ones.
	WaitCycle *bool `json:"wait_cycle,omitempty"`
	// OpenBlockers counts the items that block an open item and hold it back now.
	OpenBlockers *int `json:"open_blockers,omitempty"`
	// Owner are the checkpoints that own an item by the rule of the subwork: those that deliver it, or deliver the
	// nearest item above it that one delivers.
	Owner *[]string `json:"owner,omitempty"`
	// Phase is the phase of a checkpoint, read from its work.
	Phase string `json:"phase,omitempty"`
	// Schedulable says that an item is work a checkpoint plans: of a work kind, and no group of features.
	Schedulable *bool `json:"schedulable,omitempty"`
	// Evidence are the sources of evidence of an item: the evals that check it, the evals and tasksets it watches or
	// must pass, the standing tasksets that apply to it, and the word proof when its proof covers it.
	Evidence *[]string `json:"evidence,omitempty"`
	// Away says that the status of an item is one that the preset puts away.
	Away *bool `json:"away,omitempty"`
	// Changed is when the item last changed, in seconds since 1970, as git saw it, or now when the change is not
	// committed yet. It is unset with no history and for an item as the first commit of the store left it.
	Changed *int64 `json:"changed,omitempty"`
	// StageSince is when the item came to its status, as git saw it, or when it last changed when git saw no move.
	// It is unset with no history and for an item in its status since the first commit of the store.
	StageSince *int64 `json:"stage_since,omitempty"`
	// ChangedAtFirst and StageAtFirst say that Changed or StageSince is unset since the item is as the first commit
	// of the store left it, a time pmo cannot tell: since that commit. JSON leaves them out, as it leaves the time.
	ChangedAtFirst bool `json:"-"`
	StageAtFirst   bool `json:"-"`
	// OwnerVia is the item that a checkpoint delivers and that an owned item is owned through: empty when a
	// checkpoint delivers the item itself.
	OwnerVia *string `json:"owner_via,omitempty"`
}
