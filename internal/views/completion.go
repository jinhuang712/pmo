package views

import (
	"slices"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// remindReference is the reminder of a link that asks for an item to be done that is never done.
const remindReference = "a delivers, ships or blocks link names an item that is never done, such as a decision or a design rule: pmo reads the link as a reference and holds nothing back on it"

// completes reports whether pmo knows when an item is done, which a link must know to ask for it: an item of a kind
// with a status is done at the done status, and an eval when its result passes. An item of any other kind, such as a
// decision or a design rule, is never done, so a link that asks for it to be done is a reference and holds nothing
// back. An item of a kind that the preset does not know is taken to complete, as before.
func (r *road) completes(row index.Row) bool {
	return kindCompletes(r.p, row.Kind)
}

func kindCompletes(p *preset.Preset, kind string) bool {
	k, ok := p.Kind(kind)
	return !ok || k.Status || k.Eval
}

// isDone reports whether an item that completes is done: an eval when its result passes, any other at the done status.
func (r *road) isDone(row index.Row) bool {
	if k, ok := r.p.Kind(row.Kind); ok && k.Eval {
		return r.evalSatisfied(row)
	}
	return row.Status == r.p.DoneStatus
}

// holds reports whether a blocker still holds back what it blocks: it completes, and is neither closed nor done.
func (r *road) holds(src string) bool {
	b := r.byID[src]
	return r.completes(b) && !r.p.IsClosed(b.Status) && !r.isDone(b)
}

// actionable reports whether someone can take an item up as work: it has a stage, and is neither closed nor beside
// the main line. A decision, a design rule or an eval is never the next piece of work.
func (r *road) actionable(row index.Row) bool {
	k, ok := r.p.Kind(row.Kind)
	return ok && k.Status && !r.p.IsClosed(row.Status) && !r.p.IsSide(row.Status)
}

// references names the items that the links of an item ask to be done while they are never done: what it delivers
// or ships that never is, and, when the item itself is never done, what it blocks.
func (r *road) references(row index.Row) []string {
	never := func(id string) bool { it, ok := r.byID[id]; return ok && !r.completes(it) }
	out := slices.DeleteFunc(append(slices.Clone(r.out[row.ID]), r.shippedFrom(row.ID)...), func(id string) bool { return !never(id) })
	if never(row.ID) {
		out = append(out, r.hold[row.ID]...)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// shippedFrom lists what a release ships.
func (r *road) shippedFrom(id string) []string {
	var out []string
	for dst, srcs := range r.ship {
		if slices.Contains(srcs, id) {
			out = append(out, dst)
		}
	}
	return out
}

// Reference is a link that asks for an item to be done that is never done, which Never names: the target of a
// delivers or a ships link, or the source of a blocks link.
type Reference struct{ From, Type, To, Never string }

// References keeps, of the given links, those that are references, each with the item that is never done.
func References(x *index.Index, p *preset.Preset, links []Reference) ([]Reference, error) {
	rows, err := x.List(index.Filter{})
	if err != nil {
		return nil, err
	}
	all, err := x.Links()
	if err != nil {
		return nil, err
	}
	r := newRoad(p, rows, all)
	var out []Reference
	for _, l := range links {
		switch l.Type {
		case p.DeliveryLink, p.ShipLink:
			l.Never = l.To
		case p.BlockLink:
			l.Never = l.From
		default:
			continue
		}
		if it, ok := r.byID[l.Never]; ok && !r.completes(it) && !slices.Contains(out, l) {
			out = append(out, l)
		}
	}
	return out, nil
}
