package views

import (
	"slices"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

const (
	linkChecks  = "checks"
	linkWatches = "watches"
)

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
	if ps != nil {
		ps.prefetch(rows)
	}
	return e
}

// of gives the sources of evidence of an item, each once: the evals that check it, the evals and tasksets it watches,
// those it must pass and the standing tasksets that apply to it, and the word proof when its proof covers it.
func (e *evidence) of(row index.Row) []string {
	out := slices.Concat(e.checkedBy[row.ID], e.watched[row.ID])
	for _, g := range e.r.gates(row.ID, AllGates) {
		out = append(out, g.ID)
	}
	if e.ps != nil && proofCovers(row.Proof, e.ps) {
		out = append(out, EvidenceProof)
	}
	return uniq(out)
}

// EvidenceProof is the source of evidence that a proof which covers its item gives.
const EvidenceProof = "proof"

// proofCovers reports whether a proof names a test symbol or a file and every one of them exists. A proof that names none covers nothing.
func proofCovers(proof string, ps *proofScanner) bool {
	symbols := hasAnyTestCandidate(codeFileRefRe.ReplaceAllString(proof, " "))
	sf := proofFiles(proof, ps.dir)
	if !symbols && !sf.evidence {
		return false
	}
	if symbols && !ps.tests().any() {
		return false
	}
	gone, unsure := ps.missingFiles(sf)
	return len(gone)+len(unsure) == 0 && len(missingTestSymbols(proof, ps)) == 0
}

func (c proofCatalog) any() bool { return c.goT.has || c.pyT.has || c.rustT.has || c.jsT.has }

// UncoveredSummary counts the must-have features that carry no evidence.
type UncoveredSummary struct {
	Features int `json:"features"`
}
