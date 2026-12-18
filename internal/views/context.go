package views

import (
	"cmp"
	"slices"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
)

// ContextLimit is how many entries each part of a context holds unless the whole is asked for.
const ContextLimit = 5

// chainDepth is how far a chain of blocks links is followed from the item.
const chainDepth = 4

// Context is the first read of an item for a session that takes it up: where it stands on the road, the guidance that
// binds it, what it waits on and what it holds back, the checks it must pass, and the items its text names. The note
// of the item is its own, a local word and no rule; a decision is settled guidance, and a premise lives in the body of
// the decision that rests on it; a design rule binds work by its scope. Each part is bounded, and Omitted counts what
// a part left out. The text and the JSON say the same.
type Context struct {
	Work []ContextWork `json:"work"`
	// Unplanned says that the item is work of its own and no checkpoint delivers it or an item above it.
	Unplanned bool           `json:"unplanned,omitempty"`
	Decisions []ContextGuide `json:"decisions"`
	// Scopes are the scopes the rules were matched by: the item's, or those of the nearest item above it with any.
	Scopes []string       `json:"scopes,omitempty"`
	Rules  []ContextGuide `json:"rules"`
	// RulesForAll counts the design rules to follow that have no scope and no module, which bind all work.
	RulesForAll int `json:"rules_for_all"`
	// ScopedUnread counts the scoped design rules left out because neither the item nor any item above it names a scope.
	ScopedUnread int            `json:"scoped_unread,omitempty"`
	Waits        []ContextChain `json:"waits"`
	Holds        []ContextChain `json:"holds"`
	Checks       []ContextCheck `json:"checks"`
	Mentions     []ContextItem  `json:"mentions"`
	Omitted      []Omission     `json:"omitted,omitempty"`
}

// ContextItem names an item that a context reaches, with what a reader needs to judge it at a glance.
type ContextItem struct {
	ID       string          `json:"id"`
	Kind     string          `json:"kind"`
	Class    string          `json:"class,omitempty"`
	Status   string          `json:"status,omitempty"`
	Title    string          `json:"title"`
	Replaced *index.Replaced `json:"replaced,omitempty"`
}

// ContextWork is a checkpoint that owns the item, with its phase, and the item above it that the checkpoint delivers,
// when the checkpoint does not deliver the item itself.
type ContextWork struct {
	Checkpoint    ContextItem    `json:"checkpoint"`
	Phase         string         `json:"phase"`
	Via           string         `json:"via,omitempty"`
	PlacementNote *PlacementNote `json:"placement_note,omitempty"`
}

// ContextGuide is a decision or a design rule that binds the item, and how: the item it shapes, the item itself or
// one above it, for a decision; the scope or the module that covers the item, for a rule.
type ContextGuide struct {
	ContextItem
	Via string `json:"via"`
}

// ContextChain is a chain of blocks links from the item, the nearest first, of open items that hold back the next one.
// Loop says that the chain comes back to an item it passed, and Cut that it goes on past the depth that is read.
type ContextChain struct {
	Items []ContextItem `json:"items"`
	Loop  bool          `json:"loop,omitempty"`
	Cut   bool          `json:"cut,omitempty"`
}

// ContextCheck is an eval or a taskset with its source: a must-pass link of the item, a taskset that stands for its
// kind, an eval that checks it, one that it only watches, or the checkpoint that owns the item, by its ID, whose check
// it is and has not passed.
type ContextCheck struct {
	ContextItem
	Source string `json:"source"`
	Result string `json:"result,omitempty"`
	Passed bool   `json:"passed"`
}

// Omission counts what a part of a context left out.
type Omission struct {
	Part  string `json:"part"`
	Count int    `json:"count"`
}

// ContextOf reads the context of an item whole; Bound cuts it to the first read.
func ContextOf(x *index.Index, p *preset.Preset, id string) (Context, error) {
	r, rows, groups, err := readRoad(x, p)
	if err != nil {
		return Context{}, err
	}
	links, err := x.Links()
	if err != nil {
		return Context{}, err
	}
	body, err := x.Body(id)
	if err != nil {
		return Context{}, err
	}
	b := contextBuilder{r: r, rows: rows, links: links, id: id}
	c := Context{
		Work: b.work(), Decisions: b.decisions(b.shapedBy()), Waits: b.chains(direction{next: r.stop, up: true}), Holds: b.chains(direction{next: r.hold}),
		Checks: b.checks(), Mentions: b.mentions(x, body),
	}
	c.Rules, c.RulesForAll, c.ScopedUnread = b.rules()
	c.Scopes = b.scopes()
	c.Unplanned = len(c.Work) == 0 && r.schedulable(r.byID[id], groups)
	return c, nil
}

// Bound cuts each part to ContextLimit, and counts what it left out.
func (c *Context) Bound() {
	cut := func(part string, n int) int {
		if n <= ContextLimit {
			return n
		}
		c.Omitted = append(c.Omitted, Omission{Part: part, Count: n - ContextLimit})
		return ContextLimit
	}
	c.Work = c.Work[:cut("work", len(c.Work))]
	c.Decisions = c.Decisions[:cut("decisions", len(c.Decisions))]
	c.Rules = c.Rules[:cut("rules", len(c.Rules))]
	c.Waits = c.Waits[:cut("waits", len(c.Waits))]
	c.Holds = c.Holds[:cut("holds", len(c.Holds))]
	c.Checks = c.Checks[:cut("checks", len(c.Checks))]
	c.Mentions = c.Mentions[:cut("mentions", len(c.Mentions))]
}

// contextBuilder reads the parts of the context of one item.
type contextBuilder struct {
	r     *road
	rows  []index.Row
	links []index.LinkRow
	id    string
}

func (b contextBuilder) item(id string) ContextItem {
	row := b.r.byID[id]
	it := ContextItem{ID: id, Kind: row.Kind, Class: row.Class, Status: row.Status, Title: row.Title}
	if rp, ok := b.r.replaced[id]; ok {
		it.Replaced = &rp
	}
	return it
}

// work names the checkpoints that own the item, by the rule of the subwork.
func (b contextBuilder) work() []ContextWork {
	via, cps := b.r.owner(b.id)
	out := []ContextWork{}
	for _, cp := range cps {
		w := ContextWork{Checkpoint: b.item(cp), Phase: b.r.phase(b.r.byID[cp])}
		if via != b.id {
			w.Via = via
			w.PlacementNote = b.r.placementNote(via)
		}
		out = append(out, w)
	}
	return out
}

// above lists the item and the items above it, the item first.
func (b contextBuilder) above() []string {
	var out []string
	for id, seen := b.id, map[string]bool{}; id != "" && !seen[id]; id = b.r.byID[id].EParent {
		seen[id] = true
		out = append(out, id)
	}
	return out
}

func (b contextBuilder) shapedBy() map[string][]string {
	shapedBy := map[string][]string{}
	for _, l := range b.links {
		if l.Type == "shapes" && b.r.byID[l.Src].Kind == "decision" {
			shapedBy[l.Dst] = append(shapedBy[l.Dst], l.Src)
		}
	}
	return shapedBy
}

// decisions names the decisions that shape the item or an item above it, the nearest first.
func (b contextBuilder) decisions(shapedBy map[string][]string) []ContextGuide {
	out := []ContextGuide{}
	for _, at := range b.above() {
		for _, d := range shapedBy[at] {
			out = append(out, ContextGuide{ContextItem: b.item(d), Via: at})
		}
	}
	return currentFirst(out)
}

// replacedRank orders a guide that another replaces after one that no other does.
func replacedRank(g ContextGuide) int {
	if g.Replaced != nil {
		return 1
	}
	return 0
}

// currentFirst puts the guides that no other replaces before those that another does, each in its order.
func currentFirst(gs []ContextGuide) []ContextGuide {
	slices.SortStableFunc(gs, func(a, b ContextGuide) int {
		return cmp.Compare(replacedRank(a), replacedRank(b))
	})
	return gs
}

// scopes gives the scopes of the item, or of the nearest item above it that names any.
func (b contextBuilder) scopes() []string {
	for _, at := range b.above() {
		if s := b.r.byID[at].Scopes; len(s) > 0 {
			return s
		}
	}
	return nil
}

// rules names the design rules whose scope covers the scopes of the item, or that hold for its module, the current
// ones first; it counts the rules for all work, and the scoped ones it could not match for want of a scope.
func (b contextBuilder) rules() ([]ContextGuide, int, int) {
	scopes, module := b.scopes(), b.r.byID[b.id].Module
	out := []ContextGuide{}
	forAll, unread := 0, 0
	for _, row := range b.rows {
		if k, ok := b.r.p.Kind(row.Kind); !ok || !k.Rule {
			continue
		}
		_, gone := b.r.replaced[row.ID]
		kind, via := ruleMatch(row, scopes, module)
		switch {
		case via == "" && len(row.Scopes) > 0 && len(scopes) == 0 && !gone:
			unread++
		case via == "" && len(row.Scopes) == 0 && row.Module == "" && !gone:
			forAll++
		case via != "":
			out = append(out, ContextGuide{ContextItem: b.item(row.ID), Via: kind + " " + via})
		}
	}
	return currentFirst(out), forAll, unread
}

// ruleMatch gives the first overlapping path, or the module for a rule without paths.
func ruleMatch(rule index.Row, scopes []string, module string) (kind, via string) {
	for _, s := range rule.Scopes {
		if scopesOverlap([]string{s}, scopes) {
			return "scope", s
		}
	}
	if len(rule.Scopes) == 0 && rule.Module != "" && rule.Module == module {
		return "module", module
	}
	return "", ""
}

// direction is the way a chain of blocks links goes from the item: up to what blocks an item, or down to what an
// item holds back.
type direction struct {
	next map[string][]string
	up   bool
}

// counts reports whether the step from at to n belongs in a chain: the item that blocks holds the other back, and
// the item held back is open.
func (d direction) counts(r *road, at, n string) bool {
	blocker, held := n, at
	if !d.up {
		blocker, held = at, n
	}
	return r.holds(blocker) && !r.p.IsClosed(r.byID[held].Status)
}

// chains follows, from the item, the open items that hold back the next one by blocks links, in a direction.
func (b contextBuilder) chains(d direction) []ContextChain {
	w := blockWalk{b: b, d: d, out: []ContextChain{}}
	w.walk(nil, b.id)
	return w.out
}

// blockWalk is one walk of the chains of blocks links from an item.
type blockWalk struct {
	b   contextBuilder
	d   direction
	out []ContextChain
}

// next lists the steps from at that belong in a chain.
func (w *blockWalk) next(at string) []string {
	return slices.DeleteFunc(slices.Clone(w.d.next[at]), func(n string) bool { return !w.d.counts(w.b.r, at, n) })
}

func (w *blockWalk) walk(path []string, at string) {
	steps := w.next(at)
	if len(steps) == 0 && len(path) > 0 {
		w.out = append(w.out, w.b.chainOf(path, false, false))
	}
	for _, n := range steps {
		grown := append(slices.Clone(path), n)
		switch {
		case n == w.b.id || slices.Contains(path, n):
			w.out = append(w.out, w.b.chainOf(grown, true, false))
		case len(grown) >= chainDepth && len(w.next(n)) > 0:
			w.out = append(w.out, w.b.chainOf(grown, false, true))
		default:
			w.walk(grown, n)
		}
	}
}

func (b contextBuilder) chainOf(path []string, loop, cut bool) ContextChain {
	c := ContextChain{Loop: loop, Cut: cut}
	for _, id := range path {
		c.Items = append(c.Items, b.item(id))
	}
	return c
}

// checks names what the item must pass, by its own must-pass links and the tasksets that stand for its kind, and what
// each checkpoint that owns it must pass and has not.
func (b contextBuilder) checks() []ContextCheck {
	out := []ContextCheck{}
	add := func(g GateCheck, source string) {
		out = append(out, ContextCheck{ContextItem: b.item(g.ID), Source: source, Result: g.Result, Passed: g.Passed})
	}
	for _, g := range b.r.gates(b.id, AllGates) {
		add(g, map[bool]string{true: "standing", false: "must-pass"}[g.Standing])
	}
	for _, e := range b.evidenceLinks() {
		add(b.evidence(e[0]), e[1])
	}
	_, cps := b.r.owner(b.id)
	for _, cp := range cps {
		for _, g := range b.r.gates(cp, AllGates) {
			if !g.Passed {
				add(g, cp)
			}
		}
	}
	return out
}

// evidenceLinks lists, by ID and source, the evals that check the item and those it watches.
func (b contextBuilder) evidenceLinks() [][2]string {
	var out [][2]string
	for _, l := range b.links {
		switch {
		case l.Type == linkChecks && l.Dst == b.id:
			out = append(out, [2]string{l.Src, "checks it"})
		case l.Type == linkWatches && l.Src == b.id:
			out = append(out, [2]string{l.Dst, "watched"})
		}
	}
	return out
}

// evidence is an eval or a taskset that measures the item or that it watches, which gates nothing: passed by its own
// result.
func (b contextBuilder) evidence(id string) GateCheck {
	row := b.r.byID[id]
	return GateCheck{ID: id, Kind: row.Kind, Title: row.Title, Result: row.Result, Passed: b.r.isDone(row)}
}

// mentions names the items that the body of the item refers to, once each, in the order of the text.
func (b contextBuilder) mentions(x *index.Index, body string) []ContextItem {
	out := []ContextItem{}
	seen := map[string]bool{}
	for _, ref := range store.Refs(body) {
		id, err := x.Resolve(ref)
		if err != nil || seen[id] || id == b.id {
			continue
		}
		seen[id] = true
		out = append(out, b.item(id))
	}
	return out
}
