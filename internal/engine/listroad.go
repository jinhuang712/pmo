package engine

import (
	"slices"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/views"
)

// The lists of the road: the work of a checkpoint with its subwork, and the work that no checkpoint delivers.

// NoWork counts the open screens and groups of features that a list of road work leaves out, as no work of their
// own: under the work of the checkpoint, or, with none, that no checkpoint delivers.
func (e *Engine) NoWork(checkpoint string) (views.NoWork, error) {
	var out views.NoWork
	err := e.read(func(_ string, x *index.Index) error {
		id := ""
		if checkpoint != "" {
			cp, err := e.namedCheckpoint(x, "--checkpoint", checkpoint)
			if err != nil {
				return err
			}
			id = cp.ID
		}
		var err error
		out, err = views.NoWorkOf(x, e.p, id)
		return err
	})
	return out, err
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
