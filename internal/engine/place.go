package engine

import (
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/rank"
	"github.com/jinhuang712/pmo/internal/store"
)

// placement says where among its siblings an item goes.
type placement struct {
	mode    string // "first", "last", "before" or "after"
	sibling string // for "before" and "after", the ID of the sibling
}

// effectiveParent is the parent as the trees show it: a parent that names no item is the root.
func effectiveParent(m *store.Model, it *store.Item) string {
	if m.Exists(it.Parent) {
		return it.Parent
	}
	return ""
}

// siblingsOf lists the children of parent ("" for the root) in order, leaving out one item.
func siblingsOf(m *store.Model, parent, leaveOut string) []*store.Item {
	var out []*store.Item
	for _, id := range m.IDs() {
		it := m.Items[id]
		if id != leaveOut && effectiveParent(m, it) == parent {
			out = append(out, it)
		}
	}
	slices.SortFunc(out, func(a, b *store.Item) int {
		if c := strings.Compare(a.Rank, b.Rank); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
	return out
}

// rankFor chooses the rank of an item placed under parent. It changes no other
// item, except when two neighbours hold equal ranks (two branches gave them the
// same one) or the ranks leave no room: then it re-ranks as few of them as it must.
func rankFor(m *store.Model, parent, leaveOut string, at placement) (string, error) {
	sibs := siblingsOf(m, parent, leaveOut)
	idx := len(sibs)
	switch at.mode {
	case "first":
		idx = 0
	case "before", "after":
		idx = slices.IndexFunc(sibs, func(s *store.Item) bool { return s.ID == at.sibling })
		if idx < 0 {
			return "", fail("%s is not under the parent the item is going to", at.sibling)
		}
		if at.mode == "after" {
			idx++
		}
	}
	if r, ok := between(sibs, idx); ok {
		return r, nil
	}
	for i, r := range rank.Spread(len(sibs)) { // no room: spread the siblings out evenly
		sibs[i].Rank = r
	}
	if r, ok := between(sibs, idx); ok {
		return r, nil
	}
	return "", fail("cannot find a rank for that place")
}

// between finds a rank for position idx among sibs, which are in order.
func between(sibs []*store.Item, idx int) (string, bool) {
	fixTies(sibs, idx)
	lo, hi := "", ""
	if idx > 0 {
		lo = sibs[idx-1].Rank
	}
	if idx < len(sibs) {
		hi = sibs[idx].Rank
	}
	r, err := rank.Between(lo, hi)
	return r, err == nil
}

// fixTies gives the siblings from idx on a rank above the one before them, when they have an equal or lower one.
func fixTies(sibs []*store.Item, idx int) {
	if idx == 0 {
		return
	}
	for k := idx; k < len(sibs) && sibs[k].Rank <= sibs[k-1].Rank; k++ {
		floor := sibs[k-1].Rank
		ceiling := ""
		for _, later := range sibs[k+1:] {
			if later.Rank > floor {
				ceiling = later.Rank
				break
			}
		}
		if r, err := rank.Between(floor, ceiling); err == nil {
			sibs[k].Rank = r
		}
	}
}

// isUnder reports whether id is the item or one of its descendants of anc.
func isUnder(m *store.Model, id, anc string) bool {
	seen := map[string]bool{}
	for id != "" && !seen[id] {
		if id == anc {
			return true
		}
		seen[id] = true
		it, ok := m.Items[id]
		if !ok {
			return false
		}
		id = it.Parent
	}
	return false
}
