package engine

import (
	"path/filepath"
	"slices"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/views"
)

// The lists of the road: the work of a checkpoint with its subwork, and the work that no checkpoint delivers.

// NoWork is an item that a list of road work leaves out as no work of its own: an open item that a checkpoint plans
// only by delivering it, such as a screen, or an open group of features, whose parts are the work.
type NoWork struct {
	ID, Kind string
	Group    bool
}

// NoWork finds what the list of q leaves out as no work of its own, among the items that the other filters of q
// keep: under the work of the checkpoint of q, or, with none, what no checkpoint delivers.
func (e *Engine) NoWork(q ListRequest) ([]NoWork, error) {
	var out []NoWork
	err := e.read(func(path string, x *index.Index) error {
		id, err := e.checkpointID(x, q.Checkpoint)
		if err != nil {
			return err
		}
		left, err := views.NoWorkOf(x, e.p, id)
		if err != nil {
			return err
		}
		scope := q
		scope.Checkpoint, scope.Subwork, scope.Unplanned = "", false, false
		rows, err := e.list(x, scope, filepath.Dir(path))
		for _, r := range rows {
			if group, ok := left[r.ID]; ok {
				out = append(out, NoWork{ID: r.ID, Kind: r.Kind, Group: group})
			}
		}
		return err
	})
	return out, err
}

// checkpointID resolves the checkpoint that --checkpoint names, or gives "" when it names none.
func (e *Engine) checkpointID(x *index.Index, ref string) (string, error) {
	if ref == "" {
		return "", nil
	}
	cp, err := e.namedCheckpoint(x, "--checkpoint", ref)
	return cp.ID, err
}

func (e *Engine) listUnplanned(x *index.Index, rows []index.Row) ([]index.Row, error) {
	unplanned, err := views.UnplannedSet(x, e.p)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(rows, func(r index.Row) bool { return !unplanned[r.ID] }), nil
}

// workAmong keeps the rows that the checkpoint of q delivers, in the order of its work. With Subwork, the subwork of
// each delivered item follows it, in tree order, with the item it comes through, whether or not that item is kept.
func (e *Engine) workAmong(x *index.Index, rows []index.Row, q ListRequest) ([]index.Row, error) {
	cp, err := e.namedCheckpoint(x, "--checkpoint", q.Checkpoint)
	if err != nil {
		return nil, err
	}
	edges, err := x.LinksOut(cp.ID)
	if err != nil {
		return nil, err
	}
	under := map[string][]string{}
	if q.Subwork {
		if under, err = views.SubworkOf(x, e.p, cp.ID); err != nil {
			return nil, err
		}
	}
	kept := make(map[string]index.Row, len(rows))
	for _, r := range rows {
		kept[r.ID] = r
	}
	var out []index.Row
	for _, ed := range edges {
		if ed.Type == e.p.DeliveryLink {
			out = append(out, workOf(kept, ed.OtherID, under[ed.OtherID])...)
		}
	}
	return out, nil
}

// workOf gives a delivered item when it is kept, then each item of its subwork that is kept, marked with the item it
// comes through.
func workOf(kept map[string]index.Row, id string, subwork []string) []index.Row {
	var out []index.Row
	if row, ok := kept[id]; ok {
		out = append(out, row)
	}
	for _, sub := range subwork {
		if row, ok := kept[sub]; ok {
			row.SubworkOf = id
			out = append(out, row)
		}
	}
	return out
}
