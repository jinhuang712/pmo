package views

import (
	"slices"

	"github.com/jinhuang712/pmo/internal/index"
)

// rules counts the rules, by kind.
func (s *summarizer) rules(rows []index.Row) []RuleCount {
	var out []RuleCount
	for _, k := range s.p.Kinds {
		if !k.Rule {
			continue
		}
		if rc := s.ruleStats(k.Name, rows); rc.Count > 0 || rc.Replaced > 0 {
			out = append(out, rc)
		}
	}
	return out
}

func (s *summarizer) ruleStats(kind string, rows []index.Row) RuleCount {
	rc := RuleCount{Kind: kind}
	for _, r := range rows {
		if r.Kind != kind {
			continue
		}
		if _, ok := s.road.replaced[r.ID]; ok {
			rc.Replaced++
			continue
		}
		rc.Count++
		if len(r.Scopes) > 0 || r.Module != "" {
			rc.Scoped++
		}
		rc.Tags = append(rc.Tags, r.Tags...)
	}
	slices.Sort(rc.Tags)
	rc.Tags = slices.Compact(rc.Tags)
	return rc
}
