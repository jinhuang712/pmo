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
// store. It reads the files on disk as they are.
func BrokenLinks(x *index.Index, p *preset.Preset, dir string) ([]BrokenLink, error) {
	f, err := filesOf(x, p, dir)
	if err != nil {
		return nil, err
	}
	return f.brokenLinks()
}

// BrokenLinksIn lists the links in bodies that are broken in a state of a write, which asks it before and after, and
// tells what it broke. wrote are the docs that pmo wrote before the write: one that it writes no longer is gone, though
// its file is still on disk, and a path that leaves the folder of the store leads to no file.
func BrokenLinksIn(x *index.Index, p *preset.Preset, dir string, wrote []string) ([]BrokenLink, error) {
	f, err := filesOf(x, p, dir)
	if err != nil {
		return nil, err
	}
	return f.forWrite(wrote).brokenLinks()
}

func (f files) brokenLinks() ([]BrokenLink, error) {
	var out []BrokenLink
	for _, r := range f.rows {
		if f.bodies[r.ID] == "" {
			continue
		}
		was, err := f.x.Was(r.ID)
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
