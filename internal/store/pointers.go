package store

import (
	"maps"
	"slices"
)

// Pointers: a parent, a link target and a reference in a body name an item by
// its ID, or by a former ID of it. A former ID counts only when no item has it
// as its ID, and only when one item holds it.

// Resolver maps what a pointer says to the current ID of the item.
type Resolver struct {
	items  map[string]*Item
	former map[string][]string // former ID -> IDs of the items that hold it
}

// Resolver builds the resolver of the model.
func (m *Model) Resolver() *Resolver {
	r := &Resolver{items: m.Items, former: map[string][]string{}}
	for id, it := range m.Items { // the order does not matter: a former ID that two items hold resolves to none
		for _, w := range it.Was {
			if !slices.Contains(r.former[w], id) {
				r.former[w] = append(r.former[w], id)
			}
		}
	}
	return r
}

// Resolve gives the current ID a pointer means, and false when it means no item
// or, as a former ID, more than one.
func (r *Resolver) Resolve(ptr string) (string, bool) {
	if _, ok := r.items[ptr]; ok {
		return ptr, true
	}
	if ids := r.former[ptr]; len(ids) == 1 {
		return ids[0], true
	}
	return ptr, false
}

// Current is Resolve for a caller that keeps a pointer it cannot resolve as it is.
func (r *Resolver) Current(ptr string) string {
	id, _ := r.Resolve(ptr)
	return id
}

// Rewrite changes every pointer in the model with fn, which is given the pointer
// and returns the one to store. It changes the items in place.
func (m *Model) Rewrite(fn func(ptr string) string) {
	m.rewriteHeads(fn)
	for _, it := range m.Items {
		it.Body = MapRefs(it.Body, func(id string) string { return "[[" + fn(id) + "]]" })
	}
}

// rewriteHeads is Rewrite for the pointers outside the bodies: the parents and the links.
func (m *Model) rewriteHeads(fn func(ptr string) string) {
	for _, it := range m.Items {
		if it.Parent != "" {
			it.Parent = fn(it.Parent)
		}
		for i, l := range it.Links {
			it.Links[i].Target = fn(l.Target)
		}
		it.LinkValues = rekeyed(it.LinkValues, fn)
	}
}

// Copy returns a deep copy.
func (m *Model) Copy() *Model {
	c := m.Empty()
	for id, it := range m.Items {
		c.Items[id] = it.Clone()
	}
	return c
}

// Clone returns an independent copy of the item and its fields.
func (it *Item) Clone() *Item {
	n := *it
	n.Was = slices.Clone(it.Was)
	n.Tags = slices.Clone(it.Tags)
	n.Scopes = slices.Clone(it.Scopes)
	n.On = slices.Clone(it.On)
	n.Files = slices.Clone(it.Files)
	n.Extra = slices.Clone(it.Extra)
	n.Links = slices.Clone(it.Links)
	n.LinkValues = rekeyed(it.LinkValues, func(ptr string) string { return ptr })
	n.FileRoles = maps.Clone(it.FileRoles)
	return &n
}

func (m *Model) hasFormerIDs() bool {
	for _, it := range m.Items {
		if len(it.Was) > 0 {
			return true
		}
	}
	return false
}

// Normalized returns a copy in which every pointer that uses a former ID uses
// the current ID instead. The model itself is not changed. When no item has a former ID, it is the model itself.
func (m *Model) Normalized() *Model {
	if !m.hasFormerIDs() {
		return m // no pointer can use a former ID, so there is nothing to change
	}
	c := m.Copy()
	c.Rewrite(m.Resolver().Current)
	return c
}

// NormalizedHeads gives a read-only view with current IDs in its parent and link pointers.
// Unchanged items are shared with m. The returned function rewrites body references when read;
// it is nil when there are no former IDs.
func (m *Model) NormalizedHeads() (*Model, func(ptr string) string) {
	if !m.hasFormerIDs() {
		return m, nil
	}
	c := *m
	c.Items = make(map[string]*Item, len(m.Items))
	current := m.Resolver().Current
	for id, it := range m.Items {
		c.Items[id] = it.normalizedHead(current)
	}
	return &c, current
}

func (it *Item) normalizedHead(current func(string) string) *Item {
	parent := it.Parent
	if parent != "" {
		parent = current(parent)
	}
	changed := func(l Link) bool { return current(l.Target) != l.Target }
	linksChanged := slices.ContainsFunc(it.Links, changed)
	valuesChanged := false
	for l := range it.LinkValues {
		if changed(l) {
			valuesChanged = true
			break
		}
	}
	if parent == it.Parent && !linksChanged && !valuesChanged {
		return it
	}
	out := *it
	out.Parent = parent
	if linksChanged {
		out.Links = slices.Clone(it.Links)
		for i, l := range out.Links {
			out.Links[i].Target = current(l.Target)
		}
	}
	if valuesChanged {
		out.LinkValues = rekeyed(it.LinkValues, current)
	}
	return &out
}

// rekeyed copies the values of the links, with each target changed by fn.
func rekeyed(vals map[Link][]KV, fn func(ptr string) string) map[Link][]KV {
	if len(vals) == 0 {
		return nil
	}
	out := make(map[Link][]KV, len(vals))
	for l, kvs := range vals {
		out[Link{l.Type, fn(l.Target)}] = append([]KV(nil), kvs...)
	}
	return out
}
