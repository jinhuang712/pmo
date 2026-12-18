package pack

import (
	"bytes"
	"slices"
)

// PrepareBodySearch unpacks the base segments a body search must scan.
func (p *Pack) PrepareBodySearch() error { return p.base.unpackAll() }

// VisitBodiesContaining visits active bodies containing any of the given byte sequences.
// Read has already verified the checksums. A match across the boundary between two bodies
// can admit a segment for scanning, but only matches within a body reach visit.
func (p *Pack) VisitBodiesContaining(needles [][]byte, visit func(id string, body []byte)) error {
	if err := p.PrepareBodySearch(); err != nil {
		return err
	}
	contains := func(data []byte) bool {
		return slices.ContainsFunc(needles, func(needle []byte) bool { return bytes.Contains(data, needle) })
	}
	bodies, err := p.matchingBodies(contains)
	if err != nil {
		return err
	}
	for i, body := range bodies {
		if body != nil {
			visit(p.view[i].id, body)
		}
	}
	return nil
}

// matchingBodies keeps matches in active item order while ranges decode independently.
func (p *Pack) matchingBodies(contains func([]byte) bool) ([][]byte, error) {
	matching := p.matchingSegments(contains)
	bodies := make([][]byte, len(p.view))
	err := parallel(len(p.view), itemsPerTask, func(lo, hi int) error {
		var batch decodeBatch
		defer batch.release()
		for i := lo; i < hi; i++ {
			e := p.view[i]
			if !p.mayMatch(e, matching) {
				continue
			}
			body, err := p.textWith(e, bodyHalf, &batch)
			if err != nil {
				return err
			}
			if contains(body) {
				bodies[i] = body
			}
		}
		return nil
	})
	return bodies, err
}

func (p *Pack) matchingSegments(contains func([]byte) bool) []bool {
	matching := make([]bool, len(p.base.segRaw))
	for i, raw := range p.base.segRaw {
		matching[i] = contains(raw)
	}
	return matching
}

func (p *Pack) mayMatch(e entry, segments []bool) bool {
	inBase := e.ch < 0 || p.changes[e.ch].body.mode == modeSame
	return !inBase || p.base.bodyLen[e.at] > 0 && segments[p.base.seg[e.at]]
}
