package views

import (
	"slices"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// The kind and the class that owe evidence, and the link by which an eval checks an item and the one by which an item only watches one.
const (
	kindFeature = "feature"
	classMust   = "must-have"
	linkChecks  = "checks"
	linkWatches = "watches"
)

// UncoveredSet finds the items that should carry evidence and carry none: the features of class must-have that are not put
// away, with no eval that checks them, no must-pass or watches link to an eval or a taskset, no standing
// taskset that applies to them, and no proof that names a test or a file that exists. Evidence is per item. dir is where the
// project lies, which is where the tests that a proof names are looked for.
func UncoveredSet(x *index.Index, p *preset.Preset, at Folder) (map[string]bool, error) {
	rows, err := x.List(index.Filter{})
	if err != nil {
		return nil, err
	}
	links, err := x.Links()
	if err != nil {
		return nil, err
	}
	return uncoveredSet(p, rows, links, newRoad(p, rows, links), newProofScanner(at.Dir, at.Held)), nil
}

func uncoveredSet(p *preset.Preset, rows []index.Row, links []index.LinkRow, r *road, ps *proofScanner) map[string]bool {
	ev := newEvidence(p, rows, links, r, ps)
	out := map[string]bool{}
	for _, row := range rows {
		if owesEvidence(p, row) && len(ev.of(row)) == 0 {
			out[row.ID] = true
		}
	}
	return out
}

// evidence reads the sources of evidence of the items: the links that bear on them, the gates that apply, and the
// proof scanner that says whether a proof covers.
type evidence struct {
	p *preset.Preset
	r *road
	// checkedBy are the evals that check an item, and watched the evals and tasksets an item watches.
	checkedBy, watched map[string][]string
	ps                 *proofScanner
}

func newEvidence(p *preset.Preset, rows []index.Row, links []index.LinkRow, r *road, ps *proofScanner) *evidence {
	e := &evidence{p: p, r: r, checkedBy: map[string][]string{}, watched: map[string][]string{}, ps: ps}
	for _, l := range links {
		switch l.Type {
		case linkChecks:
			e.checkedBy[l.Dst] = append(e.checkedBy[l.Dst], l.Src)
		case linkWatches:
			e.watched[l.Src] = append(e.watched[l.Src], l.Dst)
		}
	}
	ps.prefetch(rows)
	return e
}

// applies reports whether an item has evidence to speak of: an item of the board that is not put away.
func (e *evidence) applies(row index.Row) bool {
	return slices.Contains(e.p.BoardKinds(), row.Kind) && !e.p.IsAway(row.Status)
}

// of gives the sources of evidence of an item, each once: the evals that check it, the evals and tasksets it watches,
// those it must pass and the standing tasksets that apply to it, and the word proof when its proof covers it.
func (e *evidence) of(row index.Row) []string {
	out := slices.Concat(e.checkedBy[row.ID], e.watched[row.ID])
	for _, g := range e.r.gates(row.ID, AllGates) {
		out = append(out, g.ID)
	}
	if proofCovers(row.Proof, e.ps) {
		out = append(out, EvidenceProof)
	}
	return uniq(out)
}

// EvidenceProof is the source of evidence that a proof which covers its item gives.
const EvidenceProof = "proof"

// owesEvidence reports whether an item of this kind and class should carry evidence while it is not put away. Only a must-have
// feature does. A design rule binds every later change and is never proven once, so it never owes evidence: a count of rules
// without evidence would never move.
func owesEvidence(p *preset.Preset, row index.Row) bool {
	if p.IsAway(row.Status) {
		return false
	}
	return row.Kind == kindFeature && row.Class == classMust
}

// proofCovers reports whether a proof names a test symbol or a file and every one of them exists. A proof that names none covers nothing.
func proofCovers(proof string, ps *proofScanner) bool {
	symbols := hasAnyTestCandidate(codeFileRefRe.ReplaceAllString(proof, " "))
	if !symbols && len(proofFilePaths(proof)) == 0 {
		return false
	}
	if symbols && !ps.tests().any() {
		return false
	}
	return !proofMissingRef(proof, ps)
}

func (c proofCatalog) any() bool { return c.goT.has || c.pyT.has || c.rustT.has || c.jsT.has }

// UncoveredSummary counts the must-have features that carry no evidence.
type UncoveredSummary struct {
	Features int `json:"features"`
}

func (s *summarizer) uncoveredSummary(rows []index.Row) *UncoveredSummary {
	var u UncoveredSummary
	for _, r := range rows {
		if s.uncovered[r.ID] {
			u.Features++
		}
	}
	if u.Features == 0 {
		return nil
	}
	return &u
}
