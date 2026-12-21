package engine

import (
	"slices"

	"github.com/jinhuang712/pmo/internal/index"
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

// PlanMove gives the previous and new place of named work or work that also changed.
type PlanMove struct {
	ID              string   `json:"id"`
	Title           string   `json:"title"`
	Was             []string `json:"was"`
	WasVia          string   `json:"was_via,omitempty"`
	Checkpoint      string   `json:"checkpoint"`
	Changed         bool     `json:"changed"`
	AlsoChanged     bool     `json:"also_changed,omitempty"`
	StepCheckpoints []string `json:"step_checkpoints,omitempty"`
}

// placing holds the owning checkpoints and either their direct steps or the ancestor that they deliver.
type placing struct {
	checkpoints []string
	places      string
	via         string
}

func (e *Engine) placingOf(x *index.Index, id string) (placing, error) {
	var pl placing
	var err error
	via, checkpoints := index.Owner(id, func(at string) []string {
		var in []index.Edge
		in, err = x.LinksIn(at)
		var cps []string
		for _, ed := range in {
			if ed.Type == e.p.DeliveryLink {
				cps = append(cps, ed.OtherID)
			}
		}
		return cps
	}, func(at string) string {
		if err != nil {
			return ""
		}
		var row index.Row
		row, _, err = x.Get(at)
		return row.EParent
	})
	pl.checkpoints = checkpoints
	if via == id {
		for _, cp := range checkpoints {
			pl.places += cp + "=" + x.DeliveryStep(id, cp) + " "
		}
	} else {
		pl.via = via
		slices.Sort(pl.checkpoints)
	}
	return pl, err
}

func (wp Plan) guarded() bool { return true }

// ordered reports whether a place in the order was asked for.
func (wp Plan) ordered() bool { return wp.First || wp.Before != "" || wp.After != "" }

func (wp Plan) apply(s *session, m *store.Model, x *index.Index) (outcome, error) {
	ids, err := resolveAll(x, wp.Refs)
	if err != nil {
		return nil, err
	}
	checkpoint, extra, err := s.e.putWork(m, x, ids, wp)
	if err != nil {
		return nil, err
	}
	s.checkOwnership = true
	affected := slices.Concat(ids, extra)
	before := make([]placing, len(affected))
	for i, id := range affected {
		if before[i], err = s.e.placingOf(x, id); err != nil {
			return nil, err
		}
	}
	for _, id := range ids {
		s.linked = append(s.linked, Reference{From: checkpoint, Type: s.e.p.DeliveryLink, To: id})
	}
	return func(after *index.Index) (any, error) {
		return s.e.showWork(after, workMoves{checkpoint: checkpoint, ids: affected, before: before, named: len(ids)})
	}, nil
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

type workMoves struct {
	checkpoint string
	ids        []string
	before     []placing
	named      int
}

// showWork reads the named items and their moves, followed by any additional moves.
func (e *Engine) showWork(x *index.Index, moves workMoves) (Planned, error) {
	out := Planned{Checkpoint: moves.checkpoint, Rows: make([]Row, 0, moves.named), Moves: make([]PlanMove, 0, len(moves.ids))}
	for i, id := range moves.ids {
		r, err := rowOf(x, id)
		if err != nil {
			return Planned{}, err
		}
		now, err := e.placingOf(x, id)
		if err != nil {
			return Planned{}, err
		}
		if i < moves.named {
			out.Rows = append(out.Rows, r)
		}
		before := moves.before[i]
		move := before.change(r, now, out.Checkpoint)
		move.AlsoChanged = i >= moves.named
		if move.AlsoChanged {
			move.StepCheckpoints = now.stepCheckpoints(out.Checkpoint, x.Version())
		}
		out.Moves = append(out.Moves, move)
	}
	return out, nil
}

func (pl placing) change(r Row, now placing, checkpoint string) PlanMove {
	return PlanMove{
		ID: r.ID, Title: r.Title, Was: nonNil(pl.checkpoints), WasVia: pl.via, Checkpoint: checkpoint,
		Changed: now.places != pl.places || now.via != pl.via,
	}
}

func (pl placing) stepCheckpoints(checkpoint string, version int) []string {
	if version < 2 {
		return pl.checkpoints // Version 1 keeps one step for all direct deliveries.
	}
	return []string{checkpoint}
}

// putWork makes the change and gives the checkpoint and any unnamed work whose step changed.
func (e *Engine) putWork(m *store.Model, x *index.Index, ids []string, wp Plan) (string, []string, error) {
	beside, err := resolveBeside(x, wp, ids)
	if err != nil {
		return "", nil, err
	}
	cp, err := e.workCheckpoint(x, wp, beside, ids[0])
	if err != nil {
		return "", nil, err
	}
	autoFirst := len(ids) == 1 && !e.hasDeliveries(m.Items[cp.ID])
	for _, id := range ids {
		if err := e.takeOver(m, x, cp, id); err != nil {
			return "", nil, err
		}
	}
	if !wp.ordered() && !autoFirst {
		return cp.ID, nil, nil
	}
	extra, err := e.orderWork(m, x, workOrder{checkpoint: cp.ID, ids: ids, beside: beside, after: wp.After != ""})
	return cp.ID, extra, err
}

func resolveBeside(x *index.Index, wp Plan, ids []string) (string, error) {
	ref := wp.Before + wp.After
	if ref == "" {
		return "", nil
	}
	beside, err := x.Resolve(ref)
	if err != nil {
		return "", fail("%w", err)
	}
	if slices.Contains(ids, beside) {
		return "", fail("%s cannot stand next to itself", beside)
	}
	return beside, nil
}

func (e *Engine) hasDeliveries(cp *store.Item) bool {
	return slices.ContainsFunc(cp.Links, func(l store.Link) bool {
		return l.Type == e.p.DeliveryLink
	})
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

// orderWork puts the items in the requested place and returns the unnamed items whose steps changed.
func (e *Engine) orderWork(m *store.Model, x *index.Index, w workOrder) ([]string, error) {
	rest, err := e.otherWork(m, x, w)
	if err != nil {
		return nil, err
	}
	at, err := w.indexIn(rest)
	if err != nil {
		return nil, err
	}
	placed := make([]workPlace, 0, len(w.ids))
	for _, id := range w.ids {
		placed = append(placed, e.placeOf(m, x, w.checkpoint, id))
	}
	work := slices.Concat(rest[:at], placed, rest[at:])
	start, end := at, at+len(placed)
	// Ordered work always comes first. Only the unordered prefix before the inserted work needs steps.
	for start > 0 && work[start-1].step() == "" {
		start--
	}
	return placeSteps(work, start, end, w.ids), nil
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
