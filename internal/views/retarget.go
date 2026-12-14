package views

import (
	"path"
	"strings"

	"github.com/jinhuang712/pmo/internal/store"
)

// RetargetedBodies lists the items with a body that links to a heading of a doc which, after a write, belongs to
// another item than before, in the same file: the first of two "Added" headings moved to another doc leaves its anchor
// to the second, and a link to the first would reach the second with no word. Such a link is whole, so only a check of
// what it reaches finds it. Only the docs that items write are read: their anchors are known with their owners.
func RetargetedBodies(w Write) ([]string, error) {
	bf, err := filesOf(w.Before, w.Preset, w.Dir)
	if err != nil {
		return nil, err
	}
	af, err := filesOf(w.After, w.Preset, w.Dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, r := range af.rows {
		body := af.bodies[r.ID]
		if !strings.Contains(body, "#") {
			continue
		}
		for _, t := range store.FileLinkTargets(body) {
			if t.Fragment != "" && retargeted(bf, af, w, r.ID, t) {
				out = append(out, r.ID)
				break
			}
		}
	}
	return out, nil
}

// retargeted reports whether a link of the body of an item reaches the same file before and after a write, and its
// fragment names a heading there that is another one now: one of another item, which is still in the store, or
// another heading of the same item, as when equal headings in a body are numbered anew.
func retargeted(bf, af files, w Write, id string, t store.LinkTarget) bool {
	was, now := linkFile(bf, id, t), linkFile(af, id, t)
	if was == "" || was != now || bf.owners[bf.pathToDoc[was]] == nil {
		return false
	}
	before := bf.ownerOf(was, t.Fragment)
	if before == "" {
		return false
	}
	holders, err := w.After.Holders(before)
	if err != nil || len(holders) == 0 {
		return false
	}
	after := af.ownerOf(now, t.Fragment)
	return after != holders[0].Row.ID || headingIndex(bf.headings[before], t.Fragment) != headingIndex(af.headings[after], t.Fragment)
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
