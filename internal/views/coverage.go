package views

import (
	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// The kind and the class that owe evidence, and the link by which an eval checks an item and the one by which an item only watches one.
const (
	kindFeature = "feature"
	classMust   = "must-have"
	linkChecks  = "checks"
	linkWatches = "watches"
	kindDesign  = "design"
)

// UncoveredSet finds the items that should carry evidence and carry none: the features of class must-have and the design rules
// that are not put away, with no eval that checks them, no must-pass or watches link to an eval or a taskset, no standing
// taskset that applies to them, and no proof that names a test or a file that exists. Evidence is per item. dir is where the
// project lies, which is where the tests that a proof names are looked for.
func UncoveredSet(x *index.Index, p *preset.Preset, dir string) (map[string]bool, error) {
	rows, err := x.List(index.Filter{})
	if err != nil {
		return nil, err
	}
	links, err := x.Links()
	if err != nil {
		return nil, err
	}
	return uncoveredSet(p, rows, links, newRoad(p, rows, links), dir), nil
}

func uncoveredSet(p *preset.Preset, rows []index.Row, links []index.LinkRow, r *road, dir string) map[string]bool {
	linked := map[string]bool{}
	for _, l := range links {
		switch l.Type {
		case linkChecks:
			linked[l.Dst] = true
		case linkWatches, p.PassLink:
			linked[l.Src] = true
		}
	}
	ps := &proofScanner{dir: dir}
	out := map[string]bool{}
	for _, row := range rows {
		if !owesEvidence(p, row) || linked[row.ID] {
			continue
		}
		if len(r.gates(row.ID, AllGates)) > 0 || proofCovers(row.Proof, dir, ps) {
			continue
		}
		out[row.ID] = true
	}
	return out
}

// owesEvidence reports whether an item of this kind and class should carry evidence while it is not put away.
func owesEvidence(p *preset.Preset, row index.Row) bool {
	if p.IsAway(row.Status) {
		return false
	}
	return row.Kind == kindDesign || (row.Kind == kindFeature && row.Class == classMust)
}

// proofCovers reports whether a proof names a test symbol or a file and every one of them exists. A proof that names none covers nothing.
func proofCovers(proof, dir string, ps *proofScanner) bool {
	symbols := hasAnyTestCandidate(codeFileRefRe.ReplaceAllString(proof, " "))
	if !symbols && len(proofFilePaths(proof)) == 0 {
		return false
	}
	if symbols && !ps.tests().any() {
		return false
	}
	return !proofMissingRef(proof, dir, ps)
}

func (c proofCatalog) any() bool { return c.goT.has || c.pyT.has || c.rustT.has || c.jsT.has }

// UncoveredSummary counts the must-have features and the design rules that carry no evidence.
type UncoveredSummary struct {
	Features int `json:"features"`
	Rules    int `json:"rules"`
}

func (s *summarizer) uncoveredSummary(rows []index.Row) *UncoveredSummary {
	var u UncoveredSummary
	for _, r := range rows {
		switch {
		case !s.uncovered[r.ID]:
		case r.Kind == kindDesign:
			u.Rules++
		default:
			u.Features++
		}
	}
	if u == (UncoveredSummary{}) {
		return nil
	}
	return &u
}
