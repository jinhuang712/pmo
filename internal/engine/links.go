package engine

import (
	"slices"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
	"github.com/jinhuang712/pmo/internal/views"
)

// keepLinks writes again the links in bodies that the change broke and that still have somewhere to go, and the links
// of bodies it moved to another folder that reach something else now, and notes those it kept and those it broke. It
// does its work only when the change broke a link or moved a body, and gives the state after it.
func (s *session) keepLinks(m *store.Model, w views.Write) (*index.Index, error) {
	broken, err := brokenBy(w)
	s.applied.BrokenLinks = broken
	if err != nil {
		return w.After, err
	}
	moved, err := views.MovedBodies(w)
	if err != nil {
		return w.After, err
	}
	retargeted, lost, err := views.RetargetedBodies(w)
	if err != nil {
		return w.After, err
	}
	s.applied.LostLinks = lost
	moved = append(moved, retargeted...)
	if len(broken)+len(moved) == 0 {
		return w.After, nil
	}
	bodies, kept, err := views.KeepLinks(w, broken, moved)
	if err != nil || len(kept) == 0 {
		return w.After, err
	}
	for id, body := range bodies {
		m.Items[id].Body = body
	}
	next, err := index.Build(m, s.e.p)
	if err != nil {
		return w.After, err
	}
	w.After.Close()
	w.After = next
	s.applied.KeptLinks = kept
	s.applied.BrokenLinks, err = brokenBy(w, kept...)
	return next, err
}

// tellLinks tells the caller who asked for it what the write did to the links of the bodies.
func (e *Engine) tellLinks(a Applied) {
	if e.links != nil {
		*e.links = Links{Kept: a.KeptLinks, Broken: a.BrokenLinks, Lost: a.LostLinks}
	}
}

// brokenBy gives the links in bodies that are broken after a change and were not before. Most stores have none
// broken, so the state before is read only when the state after has some.
func brokenBy(w views.Write, kept ...views.KeptLink) ([]BrokenLink, error) {
	now, err := views.BrokenLinksIn(w.After, w.Preset, w.Dir, w.Wrote)
	if err != nil || len(now) == 0 {
		return nil, err
	}
	was, err := views.BrokenLinksIn(w.Before, w.Preset, w.Dir, nil)
	if err != nil {
		return nil, err
	}
	return views.NewlyBroken(was, now, kept...), nil
}

// stillBroken keeps the links that the docs just written did not mend: a body may link to a doc that the change made.
func stillBroken(after *index.Index, p *preset.Preset, dir string, broken []BrokenLink, wrote []string) []BrokenLink {
	if len(broken) == 0 {
		return nil
	}
	now, err := views.BrokenLinksIn(after, p, dir, wrote)
	if err != nil {
		return broken
	}
	return slices.DeleteFunc(broken, func(b BrokenLink) bool {
		return !slices.ContainsFunc(now, func(n BrokenLink) bool { return n.ID == b.ID && n.Link == b.Link })
	})
}
