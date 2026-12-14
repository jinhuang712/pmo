package views

import (
	"path"
	"strings"

	"github.com/jinhuang712/pmo/internal/store"
)

// RetargetedBodies lists the items with a body that links to a heading of a doc which, after a write, is another
// heading than before, in the same file: the first of two "Added" headings moved to another doc leaves its anchor to
// the second, and a link to the first would reach the second with no word. Such a link is whole, so only a check of
// what it reaches finds it. lost are the links whose heading the write removed while another heading took its anchor:
// none can follow it, and each is said. Only the docs that items write are read: their anchors are known with their
// owners.
func RetargetedBodies(w Write) (bodies []string, lost []BrokenLink, err error) {
	bf, err := filesOf(w.Before, w.Preset, w.Dir)
	if err != nil {
		return nil, nil, err
	}
	af, err := filesOf(w.After, w.Preset, w.Dir)
	if err != nil {
		return nil, nil, err
	}
	for _, r := range af.rows {
		moved, gone := headingsOf(bf, af, w, r.ID)
		if moved {
			bodies = append(bodies, r.ID)
		}
		lost = append(lost, gone...)
	}
	return bodies, lost, nil
}

// headingsOf reads the links to headings of the body of an item: whether one reaches another heading now, and those
// whose heading is gone while another took its anchor.
func headingsOf(bf, af files, w Write, id string) (moved bool, lost []BrokenLink) {
	body := af.bodies[id]
	if !strings.Contains(body, "#") {
		return false, nil
	}
	for _, t := range store.FileLinkTargets(body) {
		if t.Fragment == "" {
			continue
		}
		switch retargeted(bf, af, w, id, t) {
		case headingMoved:
			moved = true
		case headingGone:
			lost = append(lost, BrokenLink{ID: id, Link: linkText(t)})
		}
	}
	return moved, lost
}

// What a write did to the heading a link reaches.
const (
	headingKept = iota
	headingMoved
	headingGone
)

// retargeted says what a write did to the heading that a link of the body of an item reaches in the same file before
// and after it: whether it is another one now, of another item, which is still in the store, or another heading of
// the same item, as when an equal heading is put before it; or whether it is gone while its anchor names another.
func retargeted(bf, af files, w Write, id string, t store.LinkTarget) int {
	was, now := linkFile(bf, id, t), linkFile(af, id, t)
	if was == "" || was != now || bf.owners[bf.pathToDoc[was]] == nil {
		return headingKept
	}
	before := bf.ownerOf(was, t.Fragment)
	if before == "" {
		return headingKept
	}
	holders, err := w.After.Holders(before)
	if err != nil || len(holders) == 0 {
		return headingKept
	}
	current, after := holders[0].Row.ID, af.ownerOf(now, t.Fragment)
	i := headingIndex(bf.headings[before], t.Fragment)
	switch {
	case i < 0 && after != current:
		return headingMoved
	case i < 0:
		return headingKept
	}
	j := alignHeadings(bf.headings[before], af.headings[current])[i]
	switch {
	case j < 0 && after != "":
		return headingGone
	case j < 0, after == current && strings.EqualFold(af.headings[current][j].Anchor, t.Fragment):
		return headingKept
	}
	return headingMoved
}

// linkText writes a link target back as a body writes it, for the line that says it.
func linkText(t store.LinkTarget) string {
	if t.Fragment == "" {
		return t.Path
	}
	return t.Path + "#" + t.Fragment
}

// linkFile is the file a link of the body of an item reaches: its own doc for a fragment alone.
func linkFile(f files, id string, t store.LinkTarget) string {
	if t.Path == "" {
		return f.places[id]
	}
	folder, ok := f.folders[id]
	if !ok {
		return ""
	}
	return path.Join(folder, t.Path)
}
