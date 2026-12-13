package views

import (
	"slices"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// BrokenLink is a link in the body of an item to a file, a heading or an anchor that is not there, as the body
// writes it.
type BrokenLink struct {
	ID   string `json:"id"`
	Link string `json:"link"`
	// Was holds the former IDs of the item, so that a link that was broken before a rename or a merge is not new.
	Was []string `json:"-"`
}

// BrokenLinks lists every link in a body that check reminds of as broken, in tree order. dir is the folder of the
// store. It reads the files on disk as they are, so a write asks it before and after, and tells what it broke.
func BrokenLinks(x *index.Index, p *preset.Preset, dir string) ([]BrokenLink, error) {
	rows, err := x.List(index.Filter{})
	if err != nil {
		return nil, err
	}
	bodies, err := x.Bodies()
	if err != nil {
		return nil, err
	}
	f := newFiles(p, x, rows, dir, bodies)
	var out []BrokenLink
	for _, r := range rows {
		if bodies[r.ID] == "" {
			continue
		}
		was, err := x.Was(r.ID)
		if err != nil {
			return nil, err
		}
		for _, l := range append(f.goneLinks(r.ID), f.goneAnchors(r.ID)...) {
			out = append(out, BrokenLink{ID: r.ID, Link: l, Was: was})
		}
	}
	return out, nil
}

// NewlyBroken gives the links of after that were not broken in before, in the item or in one it was before.
func NewlyBroken(before, after []BrokenLink) []BrokenLink {
	var out []BrokenLink
	for _, b := range after {
		held := func(o BrokenLink) bool { return o.Link == b.Link && (o.ID == b.ID || slices.Contains(b.Was, o.ID)) }
		if !slices.ContainsFunc(before, held) {
			out = append(out, b)
		}
	}
	return out
}
