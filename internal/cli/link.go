package cli

import (
	"fmt"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/store"
)

// linkOp is what to do with a relation.
type linkOp int

const (
	opLink linkOp = iota
	opUnlink
)

func planLink(c *call) (*step, error)   { return c.planLinkOrUnlink(opLink) }
func planUnlink(c *call) (*step, error) { return c.planLinkOrUnlink(opUnlink) }

// planLinkOrUnlink adds or removes a relation. Doing what is already done changes nothing and is no failure.
func (c *call) planLinkOrUnlink(op linkOp) (*step, error) {
	c.flags()
	pos, err := c.parse()
	if err != nil {
		return nil, err
	}
	if err := c.need(pos, 3, 3, "<id> <type> <id>"); err != nil {
		return nil, err
	}
	var from, to string
	typ := pos[1]
	return &step{
		apply: func(m *store.Model, x *index.Index) error {
			var err error
			if from, err = x.Resolve(pos[0]); err != nil {
				return fail("%v", err)
			}
			if to, err = c.resolveEnd(x, m.Items[from], typ, pos[2], op); err != nil {
				return err
			}
			l := store.Link{Type: typ, Target: to}
			if op == opLink {
				m.Items[from].AddLink(l)
			} else {
				c.unlink(m, from, l)
			}
			return nil
		},
		show: func(*index.Index) (string, any, error) {
			return from + " " + typ + " " + to + "\n", map[string]string{"from": from, "type": typ, "to": to}, nil
		},
	}, nil
}

// unlink removes a relation. Work that leaves a checkpoint leaves its place in the order there behind.
func (c *call) unlink(m *store.Model, from string, l store.Link) {
	m.Items[from].RemoveLink(l)
	if it, ok := m.Items[l.Target]; ok && l.Type == c.p.DeliveryLink {
		it.Step = ""
	}
}

// resolveEnd finds the item a link points at. When removing, a target that names no item is
// still removed if the link is there, so that a dangling link can be cleaned up.
func (c *call) resolveEnd(x *index.Index, src *store.Item, typ, ref string, op linkOp) (string, error) {
	id, err := x.Resolve(ref)
	if err == nil {
		return id, nil
	}
	if op == opUnlink && src.HasLink(store.Link{Type: typ, Target: ref}) {
		return ref, nil
	}
	return "", fail("%v", err)
}

func planRm(c *call) (*step, error) {
	var force bool
	c.flags()
	c.fs.BoolVar(&force, "force", false, "remove it even while it is referenced")
	pos, err := c.parse()
	if err != nil {
		return nil, err
	}
	if err := c.need(pos, 1, 1, "<id>"); err != nil {
		return nil, err
	}
	var id, title string
	g := guarded
	if force {
		g = unguarded
	}
	return &step{
		guard: g,
		apply: func(m *store.Model, x *index.Index) error {
			var err error
			id, title, err = c.removeItem(m, x, pos[0], g)
			return err
		},
		show: func(*index.Index) (string, any, error) {
			return "removed " + id + "  " + title + "\n", map[string]string{"removed": id, "title": title}, nil
		},
	}, nil
}

// removeItem deletes an item. Unless the change is unguarded, it must not hold anything in place.
func (c *call) removeItem(m *store.Model, x *index.Index, ref string, g guard) (id, title string, err error) {
	if id, err = x.Resolve(ref); err != nil {
		return "", "", fail("%v", err)
	}
	if g == guarded {
		if err := c.checkRemovable(x, id); err != nil {
			return "", "", err
		}
	}
	title = m.Items[id].Title
	delete(m.Items, id)
	return id, title, nil
}

// checkRemovable lists what holds an item in place and refuses when there is something.
func (c *call) checkRemovable(x *index.Index, id string) error {
	b, err := x.RemovalBlockers(id)
	if err != nil {
		return err
	}
	if !b.Any() {
		return nil
	}
	var msg strings.Builder
	fmt.Fprintf(&msg, "%s is still in use; remove or change these first, or use --force:", id)
	for _, g := range []struct {
		what string
		rows []index.Row
	}{{"child", b.Children}, {"linked from", b.LinkedBy}, {"referred to by", b.ReferBy}} {
		for _, r := range g.rows {
			fmt.Fprintf(&msg, "\n  %s  %s  %s  %s", g.what, r.ID, r.NumberOrMark(), r.Title)
		}
	}
	return fail("%s", msg.String())
}
