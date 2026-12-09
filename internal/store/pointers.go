package store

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
	for _, id := range m.IDs() {
		for _, w := range m.Items[id].Was {
			r.former[w] = append(r.former[w], id)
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
		n := *it
		n.Was = append([]string(nil), it.Was...)
		n.Tags = append([]string(nil), it.Tags...)
		n.Files = append([]string(nil), it.Files...)
		n.Extra = append([]KV(nil), it.Extra...)
		n.Links = append([]Link(nil), it.Links...)
		n.LinkValues = rekeyed(it.LinkValues, func(ptr string) string { return ptr })
		c.Items[id] = &n
	}
	return c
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

// NormalizedHeads is Normalized for the pointers outside the bodies: the bodies of the copy are those of the model,
// and a reader that needs them with current IDs rewrites them itself.
func (m *Model) NormalizedHeads() *Model {
	if !m.hasFormerIDs() {
		return m
	}
	c := m.Copy()
	c.rewriteHeads(m.Resolver().Current)
	return c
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
