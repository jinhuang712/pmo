package engine

import (
	"slices"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/rank"
	"github.com/jinhuang712/pmo/internal/store"
)

// Plan puts items in the work of one checkpoint, at a place in its order, and takes them out of the work of the
// other checkpoints of the same module. In names the checkpoint; without it, the checkpoint is the one that
// delivers the item to stand next to, or with First the one that delivers the first item. Its result is a Planned.
type Plan struct {
	Refs          []string
	In            string
	Before, After string
	First         bool
}

// Planned is the checkpoint and the items that were put in its work.
type Planned struct {
	Checkpoint string
	Rows       []Row
}

func (wp Plan) guarded() bool { return true }

// ordered reports whether a place in the order was asked for.
func (wp Plan) ordered() bool { return wp.First || wp.Before != "" || wp.After != "" }

func (wp Plan) apply(s *session, m *store.Model, x *index.Index) (outcome, error) {
	ids, err := resolveAll(x, wp.Refs)
	if err != nil {
		return nil, err
	}
	checkpoint, err := s.e.putWork(m, x, ids, wp)
	if err != nil {
		return nil, err
	}
	return func(after *index.Index) (any, error) { return showWork(after, checkpoint, ids) }, nil
}

func resolveAll(x *index.Index, refs []string) ([]string, error) {
	var ids []string
	for _, ref := range refs {
		id, err := x.Resolve(ref)
		if err != nil {
			return nil, fail("%v", err)
		}
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// showWork reads the items that were planned.
func showWork(x *index.Index, checkpoint string, ids []string) (Planned, error) {
	rows := make([]index.Row, 0, len(ids))
	for _, id := range ids {
		r, err := rowOf(x, id)
		if err != nil {
			return Planned{}, err
		}
		rows = append(rows, r)
	}
	return Planned{Checkpoint: checkpoint, Rows: rows}, nil
}

// putWork makes the change and returns the ID of the checkpoint.
func (e *Engine) putWork(m *store.Model, x *index.Index, ids []string, wp Plan) (string, error) {
	beside := ""
	if ref := wp.Before + wp.After; ref != "" {
		var err error
		if beside, err = x.Resolve(ref); err != nil {
			return "", fail("%v", err)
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

// takeOver makes a checkpoint deliver an item in place of the others on its road. Each module has a road of its
// own, so a checkpoint of another module keeps the item. One that is new here has no place in the order yet.
func (e *Engine) takeOver(m *store.Model, x *index.Index, cp index.Row, id string) error {
	in, err := e.deliverers(x, id)
	if err != nil {
		return err
	}
	for _, other := range in {
		if other.ID != cp.ID && other.Module == cp.Module {
			e.dropWork(m, x, other.ID, id)
		}
	}
	if !slices.ContainsFunc(in, func(r index.Row) bool { return r.ID == cp.ID }) {
		m.Items[cp.ID].AddLink(store.Link{Type: e.p.DeliveryLink, Target: id})
		m.Items[id].Step = ""
	}
	return nil
}

// dropWork takes an item out of the work of a checkpoint, also where the link still uses a former ID.
func (e *Engine) dropWork(m *store.Model, x *index.Index, checkpoint, id string) {
	it := m.Items[checkpoint]
	it.Links = slices.DeleteFunc(slices.Clone(it.Links), func(l store.Link) bool {
		target, err := x.Resolve(l.Target)
		return l.Type == e.p.DeliveryLink && err == nil && target == id
	})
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
	placed := make([]*store.Item, 0, len(w.ids))
	for _, id := range w.ids {
		m.Items[id].Step = ""
		placed = append(placed, m.Items[id])
	}
	work, end := slices.Concat(rest[:at], placed, rest[at:]), at+len(placed)
	for end < len(work) && work[end].Step != "" {
		end++
	}
	giveSteps(work[:end])
	return nil
}

// otherWork lists what the checkpoint delivers besides the items to place, in order.
func (e *Engine) otherWork(m *store.Model, x *index.Index, w workOrder) ([]*store.Item, error) {
	edges, err := x.LinksOut(w.checkpoint)
	if err != nil {
		return nil, err
	}
	var rest []*store.Item
	for _, ed := range edges {
		if ed.Type == e.p.DeliveryLink && !ed.Missing() && !slices.Contains(w.ids, ed.OtherID) {
			rest = append(rest, m.Items[ed.OtherID])
		}
	}
	return rest, nil
}

// indexIn finds where in the other work the items go.
func (w workOrder) indexIn(rest []*store.Item) (int, error) {
	if w.beside == "" {
		return 0, nil
	}
	at := slices.IndexFunc(rest, func(it *store.Item) bool { return it.ID == w.beside })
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
func giveSteps(work []*store.Item) {
	low := ""
	for i, it := range work {
		if it.Step > low {
			low = it.Step
			continue
		}
		step, err := rank.Between(low, stepAbove(low, work[i+1:]))
		if err != nil {
			spreadSteps(work)
			return
		}
		it.Step, low = step, step
	}
}

// stepAbove finds the first step in the work that is above low, or "" when there is none.
func stepAbove(low string, work []*store.Item) string {
	for _, it := range work {
		if it.Step > low {
			return it.Step
		}
	}
	return ""
}

func spreadSteps(work []*store.Item) {
	for i, r := range rank.Spread(len(work)) {
		work[i].Step = r
	}
}
