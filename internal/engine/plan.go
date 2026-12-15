package engine

import (
	"cmp"
	"slices"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/rank"
	"github.com/jinhuang712/pmo/internal/store"
)

// Plan puts items in the work of one checkpoint, at a place in its order, and takes them out of the work of every
// other checkpoint, in any module. In names the checkpoint; without it, the checkpoint is the one that
// delivers the item to stand next to, or with First the one that delivers the first item. Its result is a Planned.
type Plan struct {
	Refs          []string
	In            string
	Before, After string
	First         bool
}

// Planned is the checkpoint and the items that were put in its work, with what the plan changed of each.
type Planned struct {
	Checkpoint string
	Rows       []Row
	Moves      []PlanMove
}

// PlanMove says, of an item that a plan put in a checkpoint, where it was and whether the plan changed its place.
type PlanMove struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// Was holds the checkpoints that delivered the item before, and Checkpoint the one that delivers it now.
	Was        []string `json:"was"`
	Checkpoint string   `json:"checkpoint"`
	// Changed says whether its checkpoints or its place in the order changed.
	Changed bool `json:"changed"`
}

// placing is where an item stands on the road: the checkpoints that deliver it, and its place in the work of each.
type placing struct {
	checkpoints []string
	places      string
}

// placingOf reads where an item stands on the road.
func (e *Engine) placingOf(x *index.Index, id string) (placing, error) {
	in, err := x.LinksIn(id)
	if err != nil {
		return placing{}, err
	}
	own, _, err := x.Get(id) // a store of version 1 keeps the place on the item, one of version 2 on the link
	if err != nil {
		return placing{}, err
	}
	var pl placing
	for _, ed := range in {
		if ed.Type != e.p.DeliveryLink {
			continue
		}
		pl.checkpoints = append(pl.checkpoints, ed.OtherID)
		pl.places += ed.OtherID + "=" + cmp.Or(ed.Step, own.Step) + " "
	}
	return pl, nil
}

func (wp Plan) guarded() bool { return true }

// ordered reports whether a place in the order was asked for.
func (wp Plan) ordered() bool { return wp.First || wp.Before != "" || wp.After != "" }

func (wp Plan) apply(s *session, m *store.Model, x *index.Index) (outcome, error) {
	ids, err := resolveAll(x, wp.Refs)
	if err != nil {
		return nil, err
	}
	before := make([]placing, len(ids))
	for i, id := range ids {
		if before[i], err = s.e.placingOf(x, id); err != nil {
			return nil, err
		}
	}
	checkpoint, err := s.e.putWork(m, x, ids, wp)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		s.linked = append(s.linked, Reference{From: checkpoint, Type: s.e.p.DeliveryLink, To: id})
	}
	return func(after *index.Index) (any, error) { return s.e.showWork(after, checkpoint, ids, before) }, nil
}

func resolveAll(x *index.Index, refs []string) ([]string, error) {
	var ids []string
	for _, ref := range refs {
		id, err := x.Resolve(ref)
		if err != nil {
			return nil, fail("%w", err)
		}
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// showWork reads the items that were planned, and what the plan changed of the place of each.
func (e *Engine) showWork(x *index.Index, checkpoint string, ids []string, before []placing) (Planned, error) {
	out := Planned{Checkpoint: checkpoint, Rows: make([]index.Row, 0, len(ids)), Moves: make([]PlanMove, 0, len(ids))}
	for i, id := range ids {
		r, err := rowOf(x, id)
		if err != nil {
			return Planned{}, err
		}
		now, err := e.placingOf(x, id)
		if err != nil {
			return Planned{}, err
		}
		out.Rows = append(out.Rows, r)
		out.Moves = append(out.Moves, PlanMove{
			ID: id, Title: r.Title, Was: nonNil(before[i].checkpoints), Checkpoint: checkpoint,
			Changed: now.places != before[i].places,
		})
	}
	return out, nil
}

// putWork makes the change and returns the ID of the checkpoint.
func (e *Engine) putWork(m *store.Model, x *index.Index, ids []string, wp Plan) (string, error) {
	beside := ""
	if ref := wp.Before + wp.After; ref != "" {
		var err error
		if beside, err = x.Resolve(ref); err != nil {
			return "", fail("%w", err)
		}
		if slices.Contains(ids, beside) {
			return "", fail("%s cannot stand next to itself", beside)
		}
	}
	cp, err := e.workCheckpoint(x, wp, beside, ids[0])
	if err != nil {
		return "", err
	}
	for _, id := range ids {
		if err := e.takeOver(m, x, cp, id); err != nil {
			return "", err
		}
	}
	if !wp.ordered() {
		return cp.ID, nil
	}
	return cp.ID, e.orderWork(m, x, workOrder{checkpoint: cp.ID, ids: ids, beside: beside, after: wp.After != ""})
}

// workCheckpoint finds the checkpoint: the one that --in names, or else the one that delivers the item to stand
// next to, or with --first the one that delivers the first item.
func (e *Engine) workCheckpoint(x *index.Index, wp Plan, beside, first string) (index.Row, error) {
	if wp.In != "" {
		return e.namedCheckpoint(x, "--in", wp.In)
	}
	from := beside
	if from == "" {
		from = first
	}
	in, err := e.deliverers(x, from)
	if err != nil {
		return index.Row{}, err
	}
	switch len(in) {
	case 1:
		return in[0], nil
	case 0:
		return index.Row{}, fail("no checkpoint delivers %s; name one with --in", from)
	}
	return index.Row{}, fail("more than one checkpoint delivers %s; name one with --in", from)
}

// takeOver makes a checkpoint deliver an item in place of every other one, in any module, since the checkpoints of
// all modules are one road and an item has one place on it. One that is new here has no place in the order yet.
func (e *Engine) takeOver(m *store.Model, x *index.Index, cp index.Row, id string) error {
	in, err := e.deliverers(x, id)
	if err != nil {
		return err
	}
	for _, other := range in {
		if other.ID != cp.ID {
			e.dropWork(m, x, other.ID, id)
		}
	}
	if !slices.ContainsFunc(in, func(r index.Row) bool { return r.ID == cp.ID }) {
		l := store.Link{Type: e.p.DeliveryLink, Target: id}
		m.Items[cp.ID].AddLink(l)
		m.SetStep(m.Items[cp.ID], l, m.Items[id], "")
	}
	return nil
}

// dropWork takes an item out of the work of a checkpoint, also where the link still uses a former ID.
func (e *Engine) dropWork(m *store.Model, x *index.Index, checkpoint, id string) {
	it := m.Items[checkpoint]
	for _, l := range slices.Clone(it.Links) {
		if target, err := x.Resolve(l.Target); l.Type == e.p.DeliveryLink && err == nil && target == id {
			it.RemoveLink(l)
		}
	}
}

// workPlace is an item in the work of a checkpoint, with the link that delivers it. Its step is read and set
// through the store, which keeps it on the item in version 1 and on the link in version 2.
type workPlace struct {
	m    *store.Model
	cp   *store.Item
	link store.Link
	it   *store.Item
}

func (w workPlace) step() string        { return w.m.Step(w.cp, w.link, w.it) }
func (w workPlace) setStep(step string) { w.m.SetStep(w.cp, w.link, w.it, step) }

// placeOf finds the link by which a checkpoint delivers an item, also where it still uses a former ID.
func (e *Engine) placeOf(m *store.Model, x *index.Index, checkpoint, id string) workPlace {
	cp := m.Items[checkpoint]
	w := workPlace{m: m, cp: cp, link: store.Link{Type: e.p.DeliveryLink, Target: id}, it: m.Items[id]}
	for _, l := range cp.Links {
		if target, err := x.Resolve(l.Target); l.Type == e.p.DeliveryLink && err == nil && target == id {
			w.link = l
		}
	}
	return w
}

// workOrder is a place in the work of a checkpoint: next to an item, or first when there is none.
type workOrder struct {
	checkpoint string
	ids        []string
	beside     string
	after      bool
}

// orderWork puts the items at their place. The work before them gets a place too when it has none.
func (e *Engine) orderWork(m *store.Model, x *index.Index, w workOrder) error {
	rest, err := e.otherWork(m, x, w)
	if err != nil {
		return err
	}
	at, err := w.indexIn(rest)
	if err != nil {
		return err
	}
	placed := make([]workPlace, 0, len(w.ids))
	for _, id := range w.ids {
		placed = append(placed, e.placeOf(m, x, w.checkpoint, id))
	}
	work, end := slices.Concat(rest[:at], placed, rest[at:]), at+len(placed)
	for end < len(work) && work[end].step() != "" {
		end++
	}
	if inOrder(work[:end]) {
		return nil // the items stand there already, so no step changes
	}
	for _, p := range placed {
		p.setStep("")
	}
	giveSteps(work[:end])
	return nil
}

// inOrder reports whether every item of the work has a step, each above the one before it.
func inOrder(work []workPlace) bool {
	low := ""
	for _, p := range work {
		s := p.step()
		if s == "" || s <= low {
			return false
		}
		low = s
	}
	return true
}

// otherWork lists what the checkpoint delivers besides the items to place, in order.
func (e *Engine) otherWork(m *store.Model, x *index.Index, w workOrder) ([]workPlace, error) {
	edges, err := x.LinksOut(w.checkpoint)
	if err != nil {
		return nil, err
	}
	var rest []workPlace
	for _, ed := range edges {
		if ed.Type == e.p.DeliveryLink && !ed.Missing() && !slices.Contains(w.ids, ed.OtherID) {
			rest = append(rest, e.placeOf(m, x, w.checkpoint, ed.OtherID))
		}
	}
	return rest, nil
}

// indexIn finds where in the other work the items go.
func (w workOrder) indexIn(rest []workPlace) (int, error) {
	if w.beside == "" {
		return 0, nil
	}
	at := slices.IndexFunc(rest, func(p workPlace) bool { return p.it.ID == w.beside })
	switch {
	case at < 0:
		return 0, fail("%s does not deliver %s", w.checkpoint, w.beside)
	case w.after:
		return at + 1, nil
	}
	return at, nil
}

// giveSteps gives each item a step above the one before it. An item that has one keeps it, so placing one item
// changes no other, unless two branches gave two items the same step or there is no room between two.
func giveSteps(work []workPlace) {
	low := ""
	for i, p := range work {
		if s := p.step(); s > low {
			low = s
			continue
		}
		step, err := rank.Between(low, stepAbove(low, work[i+1:]))
		if err != nil {
			spreadSteps(work)
			return
		}
		p.setStep(step)
		low = step
	}
}

// stepAbove finds the first step in the work that is above low, or "" when there is none.
func stepAbove(low string, work []workPlace) string {
	for _, p := range work {
		if s := p.step(); s > low {
			return s
		}
	}
	return ""
}

func spreadSteps(work []workPlace) {
	for i, r := range rank.Spread(len(work)) {
		work[i].setStep(r)
	}
}
