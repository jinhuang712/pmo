package cli

import (
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/rank"
	"github.com/jinhuang712/pmo/internal/store"
)

// workPlace says where in the work of a checkpoint items go.
type workPlace struct {
	in, before, after string
	first             bool
}

// ordered reports whether a place in the order was asked for.
func (wp workPlace) ordered() bool { return wp.first || wp.before != "" || wp.after != "" }

func (wp workPlace) check() error {
	n := 0
	for _, set := range []bool{wp.before != "", wp.after != "", wp.first} {
		if set {
			n++
		}
	}
	switch {
	case n > 1:
		return usageErr("plan: give only one of --before, --after and --first")
	case n == 0 && wp.in == "":
		return usageErr("plan: say where to: --in, --before, --after or --first")
	}
	return nil
}

// planWork puts items in the work of one checkpoint, at a place in its order, and takes them out of the others.
func planWork(c *call) (*step, error) {
	var wp workPlace
	c.flags()
	c.fs.StringVar(&wp.in, "in", "", "the checkpoint that is to deliver the items")
	c.fs.StringVar(&wp.before, "before", "", "put them before this item in the work of its checkpoint")
	c.fs.StringVar(&wp.after, "after", "", "put them after this item in the work of its checkpoint")
	c.fs.BoolVar(&wp.first, "first", false, "put them first in the work of the checkpoint")
	pos, err := c.parse()
	if err != nil {
		return nil, err
	}
	if err := c.need(pos, 1, -1, "<id>..."); err != nil {
		return nil, err
	}
	if err := wp.check(); err != nil {
		return nil, err
	}
	var ids []string
	var checkpoint string
	return &step{
		apply: func(m *store.Model, x *index.Index) error {
			var err error
			if ids, err = resolveAll(x, pos); err != nil {
				return err
			}
			checkpoint, err = c.putWork(m, x, ids, wp)
			return err
		},
		show: func(x *index.Index) (string, any, error) { return showWork(x, checkpoint, ids) },
	}, nil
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

// showWork prints one line for each item that was planned.
func showWork(x *index.Index, checkpoint string, ids []string) (string, any, error) {
	var out strings.Builder
	rows := make([]index.Row, 0, len(ids))
	for _, id := range ids {
		r, ok, err := x.Get(id)
		if err != nil || !ok {
			return "", nil, fail("item %s vanished", id)
		}
		out.WriteString(r.ID + "  " + checkpoint + "  " + r.Title + "\n")
		rows = append(rows, r)
	}
	return out.String(), rows, nil
}

// putWork makes the change and returns the ID of the checkpoint.
func (c *call) putWork(m *store.Model, x *index.Index, ids []string, wp workPlace) (string, error) {
	beside := ""
	if ref := wp.before + wp.after; ref != "" {
		var err error
		if beside, err = x.Resolve(ref); err != nil {
			return "", fail("%v", err)
		}
		if slices.Contains(ids, beside) {
			return "", fail("%s cannot stand next to itself", beside)
		}
	}
	cp, err := c.workCheckpoint(x, wp, beside, ids[0])
	if err != nil {
		return "", err
	}
	for _, id := range ids {
		if err := c.takeOver(m, x, cp, id); err != nil {
			return "", err
		}
	}
	if !wp.ordered() {
		return cp.ID, nil
	}
	return cp.ID, c.orderWork(m, x, workOrder{checkpoint: cp.ID, ids: ids, beside: beside, after: wp.after != ""})
}

// workCheckpoint finds the checkpoint: the one that --in names, or else the one that delivers the item to stand
// next to, or with --first the one that delivers the first item.
func (c *call) workCheckpoint(x *index.Index, wp workPlace, beside, first string) (index.Row, error) {
	if wp.in != "" {
		return c.namedCheckpoint(x, "--in", wp.in)
	}
	from := beside
	if from == "" {
		from = first
	}
	in, err := c.deliverers(x, from)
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

// namedCheckpoint finds the checkpoint that a flag names.
func (c *call) namedCheckpoint(x *index.Index, flag, ref string) (index.Row, error) {
	id, err := x.Resolve(ref)
	if err != nil {
		return index.Row{}, fail("%s: %v", flag, err)
	}
	r, _, err := x.Get(id)
	if err == nil && r.Kind != c.p.CheckpointKind() {
		err = fail("%s: %s is a %s and not a %s", flag, id, r.Kind, c.p.CheckpointKind())
	}
	return r, err
}

// deliverers lists the checkpoints that deliver an item.
func (c *call) deliverers(x *index.Index, id string) ([]index.Row, error) {
	in, err := x.LinksIn(id)
	if err != nil {
		return nil, err
	}
	var out []index.Row
	for _, e := range in {
		if e.Type == c.p.DeliveryLink {
			out = append(out, e.Other)
		}
	}
	return out, nil
}

// takeOver makes a checkpoint deliver an item in place of the others on its road. Each module has a road of its
// own, so a checkpoint of another module keeps the item. One that is new here has no place in the order yet.
func (c *call) takeOver(m *store.Model, x *index.Index, cp index.Row, id string) error {
	in, err := c.deliverers(x, id)
	if err != nil {
		return err
	}
	for _, other := range in {
		if other.ID != cp.ID && other.Module == cp.Module {
			c.dropWork(m, x, other.ID, id)
		}
	}
	if !slices.ContainsFunc(in, func(r index.Row) bool { return r.ID == cp.ID }) {
		m.Items[cp.ID].AddLink(store.Link{Type: c.p.DeliveryLink, Target: id})
		m.Items[id].Step = ""
	}
	return nil
}

// dropWork takes an item out of the work of a checkpoint, also where the link still uses a former ID.
func (c *call) dropWork(m *store.Model, x *index.Index, checkpoint, id string) {
	it := m.Items[checkpoint]
	it.Links = slices.DeleteFunc(slices.Clone(it.Links), func(l store.Link) bool {
		target, err := x.Resolve(l.Target)
		return l.Type == c.p.DeliveryLink && err == nil && target == id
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
func (c *call) orderWork(m *store.Model, x *index.Index, w workOrder) error {
	rest, err := c.otherWork(m, x, w)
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
func (c *call) otherWork(m *store.Model, x *index.Index, w workOrder) ([]*store.Item, error) {
	edges, err := x.LinksOut(w.checkpoint)
	if err != nil {
		return nil, err
	}
	var rest []*store.Item
	for _, e := range edges {
		if e.Type == c.p.DeliveryLink && !e.Missing() && !slices.Contains(w.ids, e.OtherID) {
			rest = append(rest, m.Items[e.OtherID])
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
