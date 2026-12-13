package merge

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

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
// different names, ours wins and the choice is reported. A rename onto an ID that
// another item holds in one of the versions is not followed, and is reported.
func alignRenames(base, ours, theirs *store.Model) (b, o, t *store.Model, conflicts []Conflict) {
	ro, rt := renamesOf(base, ours), renamesOf(base, theirs)
	if len(ro) == 0 && len(rt) == 0 {
		return base, ours, theirs, nil
	}
	names := map[string]string{}
	for w := range union(ro, rt) {
		names[w] = ro[w]
		if names[w] == "" {
			names[w] = rt[w]
		}
	}
	conflicts = dropTaken(names, ro, rt, [3]*store.Model{base, ours, theirs})
	for _, w := range slices.Sorted(maps.Keys(names)) {
		if ro[w] != "" && rt[w] != "" && ro[w] != rt[w] {
			conflicts = append(conflicts, Conflict{ID: names[w], Field: "id", Base: w, Ours: ro[w], Theirs: rt[w]})
		}
	}
	ren := sideMaps(names, ro, rt)
	return renamed(base, ren[0]), renamed(ours, ren[1]), renamed(theirs, ren[2]), conflicts
}

// sideMaps gives, for the base, ours and theirs, the map from the ID an item has there to the ID it is merged under.
func sideMaps(names, ro, rt map[string]string) [3]map[string]string {
	out := [3]map[string]string{{}, {}, {}}
	for w, name := range names {
		out[0][w] = name
		out[1][current(ro, w)] = name
		out[2][current(rt, w)] = name
	}
	return out
}

// dropTaken takes out of names every rename whose new ID would fall on another item in one of the versions:
// following it would put two items under one ID, and one of them would be lost without a word. Not followed, the
// two items meet under their own IDs, where the merge keeps or reports each. It gives a conflict for each rename it
// drops.
func dropTaken(names, ro, rt map[string]string, versions [3]*store.Model) []Conflict {
	var conflicts []Conflict
	for {
		taken := takenIDs(versions, sideMaps(names, ro, rt))
		if len(taken) == 0 {
			return conflicts
		}
		for _, w := range slices.Sorted(maps.Keys(names)) {
			if taken[names[w]] {
				conflicts = append(conflicts, takenConflict(w, ro[w], rt[w]))
				delete(names, w)
			}
		}
	}
}

// takenIDs gives the IDs that two items of one version would share once renamed.
func takenIDs(versions [3]*store.Model, ren [3]map[string]string) map[string]bool {
	taken := map[string]bool{}
	for i, m := range versions {
		holder := map[string]string{}
		for id := range m.Items {
			n := current(ren[i], id)
			if h, ok := holder[n]; ok && h != id {
				taken[n] = true
			}
			holder[n] = id
		}
	}
	return taken
}

// takenConflict reports a rename of the item w that is not followed; ours and theirs are its new IDs on each side,
// empty on a side that kept w.
func takenConflict(w, ours, theirs string) Conflict {
	c := Conflict{ID: cmp.Or(ours, theirs), Field: "id", Base: w, Ours: cmp.Or(ours, w), Theirs: cmp.Or(theirs, w)}
	var by []string
	if ours != "" {
		by = append(by, fmt.Sprintf("ours renames %s to %s", w, ours))
	}
	if theirs != "" {
		by = append(by, fmt.Sprintf("theirs renames %s to %s", w, theirs))
	}
	c.Note = strings.Join(by, " and ") + ", an ID that another item holds; the rename is not followed, and each item is merged under its own ID"
	return c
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
	out := c.Empty()
	for id, it := range c.Items {
		it.ID = current(ren, id)
		out.Items[it.ID] = it
	}
	return out
}
