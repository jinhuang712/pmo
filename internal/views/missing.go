package views

import (
	"slices"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// MissingSummary counts open leaf work items lacking optional planning metadata.
type MissingSummary struct {
	Effort   int `json:"effort,omitempty"`
	Priority int `json:"priority,omitempty"`
	Class    int `json:"class,omitempty"`
	Tags     int `json:"tags,omitempty"`
}

func missingSummary(p *preset.Preset, rows []index.Row, groups map[string]bool) *MissingSummary {
	work := p.WorkKinds()
	classes := p.ClassKinds()
	var m MissingSummary
	for _, r := range rows {
		if r.Status != "" && !p.IsClosed(r.Status) && !groups[r.ID] {
			countRowMissing(&m, r, work, classes)
		}
	}
	if m == (MissingSummary{}) {
		return nil
	}
	return &m
}

// MissingFields are the fields that a list asks after with --missing.
var MissingFields = []string{"priority", "class", "effort", "tags", "proof"}

// MissingSet keeps the items that lack one of the fields: priority, class, effort or tags as the missing line of a
// summary counts them, on an open item that is no feature group, and proof on a verified item of the board, as check
// says it.
func MissingSet(x *index.Index, p *preset.Preset, fields []string) (map[string]bool, error) {
	rows, err := x.List(index.Filter{})
	if err != nil {
		return nil, err
	}
	groups := featureGroups(p, rows)
	work, classes := p.WorkKinds(), p.ClassKinds()
	out := map[string]bool{}
	for _, r := range rows {
		var m MissingSummary
		if r.Status != "" && !p.IsClosed(r.Status) && !groups[r.ID] {
			countRowMissing(&m, r, work, classes)
		}
		lacks := map[string]bool{
			"priority": m.Priority > 0, "class": m.Class > 0, "effort": m.Effort > 0, "tags": m.Tags > 0,
			"proof": r.Status == p.DoneStatus && r.Proof == "" && slices.Contains(p.BoardKinds(), r.Kind),
		}
		if slices.ContainsFunc(fields, func(f string) bool { return lacks[f] }) {
			out[r.ID] = true
		}
	}
	return out, nil
}

func countRowMissing(m *MissingSummary, r index.Row, work, classes []string) {
	if slices.Contains(classes, r.Kind) && r.Effort == "" {
		m.Effort++
	}
	if slices.Contains(work, r.Kind) {
		if r.Priority == "" {
			m.Priority++
		}
		if len(r.Tags) == 0 {
			m.Tags++
		}
	}
	if r.Kind == "issue" && r.Class == "" {
		m.Class++
	}
}
