package history

import (
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/store"
)

// origins are the distinct items that existed before. Older aliases that no
// longer existed then do not turn an ordinary rename into a merge.
func (p *Pair) origins(it *store.Item) []string {
	var ids []string
	if p.a.m.Exists(it.ID) {
		ids = append(ids, it.ID)
	}
	for _, w := range it.Was {
		if p.renamed[w] == it.ID {
			ids = append(ids, w)
		}
	}
	return ids
}

func (p *Pair) merge(ids []string, id string) Change {
	var before []string
	for _, old := range sorted(ids) {
		before = append(before, p.a.assignment(old))
	}
	return Change{ID: id, Field: FieldMerge, From: strings.Join(before, " and "), To: p.b.assignment(id)}
}

func (s *side) assignment(id string) string {
	via, cps := index.Owner(id, func(id string) []string { return s.delivered[id] }, func(id string) string {
		if it := s.m.Items[id]; it != nil {
			return it.Parent
		}
		return ""
	})
	plan := orDash(strings.Join(sorted(cps), ", "))
	if via != "" && via != id {
		plan += " via " + via
	}
	return id + " (" + plan + ")"
}
