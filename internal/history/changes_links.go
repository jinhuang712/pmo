package history

import (
	"maps"
	"slices"

	"github.com/jinhuang712/pmo/internal/store"
)

// linkChanges keeps the existence of a link separate from its recorded result.
// A change of the shared check itself never changes a result on this item.
func (p *Pair) linkChanges(a, b *store.Item) []Change {
	before := p.links(a, p.renamed)
	after := p.links(b, nil)
	was, now := slices.Collect(maps.Keys(before)), slices.Collect(maps.Keys(after))
	out := setChanges(b.ID, FieldLink, was, now)
	for _, name := range sorted(append(was, now...)) {
		if before[name] != after[name] {
			out = append(out, Change{ID: b.ID, Field: FieldLinkResult, Link: name, From: before[name], To: after[name]})
		}
	}
	return out
}

// links maps each link to its result, using the later names on both sides.
// When two checks merge, the link to the surviving check takes precedence.
func (p *Pair) links(it *store.Item, renamed map[string]string) map[string]string {
	out := make(map[string]string, len(it.Links))
	for _, l := range it.Links {
		if l.Type == p.delivery {
			continue
		}
		target := l.Target
		if id, ok := renamed[target]; ok {
			target = id
			if it.HasLink(store.Link{Type: l.Type, Target: target}) {
				continue
			}
		}
		out[l.Type+" "+target] = it.LinkValue(l, store.ResultKey)
	}
	return out
}
