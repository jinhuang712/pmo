package merge

import (
	"maps"
	"slices"

	"github.com/jinhuang712/pmo/internal/store"
)

// renamesOf finds the items a side renamed: an item whose former IDs hold an ID
// that is an item of the base and is no item of the side. It maps the ID in the
// base to the ID on the side.
func renamesOf(base, side *store.Model) map[string]string {
	out := map[string]string{}
	for _, id := range side.IDs() {
		for _, w := range side.Items[id].Was {
			_, inBase := base.Items[w]
			if _, taken := out[w]; inBase && !side.Exists(w) && w != id && !taken {
				out[w] = id
			}
		}
	}
	return out
}

// alignRenames gives an item that was renamed the same ID in all three versions,
// so that the item-by-item merge sees one item. Where the two sides chose
// different names, ours wins and the choice is reported.
func alignRenames(base, ours, theirs *store.Model) (b, o, t *store.Model, conflicts []Conflict) {
	ro, rt := renamesOf(base, ours), renamesOf(base, theirs)
	if len(ro) == 0 && len(rt) == 0 {
		return base, ours, theirs, nil
	}
	baseMap, oursMap, theirsMap := map[string]string{}, map[string]string{}, map[string]string{}
	for _, w := range slices.Sorted(maps.Keys(union(ro, rt))) {
		name := ro[w]
		if name == "" {
			name = rt[w]
		}
		if ro[w] != "" && rt[w] != "" && ro[w] != rt[w] {
			conflicts = append(conflicts, Conflict{ID: name, Field: "id", Base: w, Ours: ro[w], Theirs: rt[w]})
		}
		baseMap[w] = name
		oursMap[current(ro, w)] = name
		theirsMap[current(rt, w)] = name
	}
	return renamed(base, baseMap), renamed(ours, oursMap), renamed(theirs, theirsMap), conflicts
}

func union(a, b map[string]string) map[string]bool {
	out := map[string]bool{}
	for k := range a {
		out[k] = true
	}
	for k := range b {
		out[k] = true
	}
	return out
}

// current is the ID an item has on a side that made the renames.
func current(renames map[string]string, id string) string {
	if n, ok := renames[id]; ok {
		return n
	}
	return id
}

// renamed returns a copy in which the IDs in the map are replaced, in the items
// and in every parent, link and reference.
func renamed(m *store.Model, ren map[string]string) *store.Model {
	c := m.Copy()
	c.Rewrite(func(ptr string) string { return current(ren, ptr) })
	out := store.New()
	for id, it := range c.Items {
		it.ID = current(ren, id)
		out.Items[it.ID] = it
	}
	return out
}
