package store

import (
	"slices"
	"strings"
)

// Body reads one body as stored, unpacking only the pieces it needs.
func (m *Model) Body(id string) (string, error) {
	it := m.Items[id]
	if it == nil {
		return "", nil
	}
	if !m.lazy {
		return it.Body, nil
	}
	m.packed.mu.Lock()
	defer m.packed.mu.Unlock()
	body, err := m.packed.p.Body(id)
	return string(body), err
}

// PrepareBodySearch unpacks the segments that reverse-reference searches scan.
func (m *Model) PrepareBodySearch() error {
	if !m.lazy {
		return nil
	}
	m.packed.mu.Lock()
	defer m.packed.mu.Unlock()
	return m.packed.p.PrepareBodySearch()
}

// ReferredBy returns the IDs of items whose bodies refer to any of the given names.
// Callers can include the former IDs that still resolve to the item they are looking up.
func (m *Model) ReferredBy(names ...string) ([]string, error) {
	markers := make([]string, len(names))
	for i, name := range names {
		markers[i] = "[[" + name + "]]"
	}
	var ids []string
	add := func(id, body string) {
		if slices.ContainsFunc(Refs(body), func(ref string) bool { return slices.Contains(names, ref) }) {
			ids = append(ids, id)
		}
	}
	if m.lazy {
		err := m.scanPackedBodies(markers, add)
		return ids, err
	}
	for id, it := range m.Items {
		if slices.ContainsFunc(markers, func(marker string) bool { return strings.Contains(it.Body, marker) }) {
			add(id, it.Body)
		}
	}
	return ids, nil
}

func (m *Model) scanPackedBodies(markers []string, add func(id, body string)) error {
	needles := make([][]byte, len(markers))
	for i, marker := range markers {
		needles[i] = []byte(marker)
	}
	m.packed.mu.Lock()
	defer m.packed.mu.Unlock()
	return m.packed.p.VisitBodiesContaining(needles, func(id string, body []byte) {
		if m.Items[id] != nil {
			add(id, string(body))
		}
	})
}

// Hydrate fills the item bodies from the snapshot that supplied their heads.
// Like other mutations, it requires exclusive access to the model.
func (m *Model) Hydrate() error {
	if !m.lazy {
		return nil
	}
	bodies, err := m.packedBodies()
	if err != nil {
		return err
	}
	for id, it := range m.Items {
		it.Body = bodies[id]
	}
	m.lazy = false
	return nil
}
