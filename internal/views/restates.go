package views

import (
	"slices"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/store"
)

// restatesWork reports whether the body of an open checkpoint names, as [[id]], an item that the checkpoint delivers. What a
// checkpoint delivers lives in its links, which every view reads; a list of it in the text is the same fact in a second
// place, and it drifts as soon as the plan moves. A closed checkpoint is left out: its text tells what was, and
// its plan moves no more. The test is plainly true or false: a reference either names an item
// of the work or it does not, and no wording of the text is guessed at.
func (r *road) restatesWork(row index.Row, f files) bool {
	if row.Kind != r.p.CheckpointKind() || r.p.IsClosed(row.Status) || len(r.out[row.ID]) == 0 {
		return false
	}
	work := r.out[row.ID]
	return slices.ContainsFunc(store.Refs(f.bodies[row.ID]), func(id string) bool { return slices.Contains(work, id) })
}
