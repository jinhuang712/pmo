package views

import (
	"slices"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// owner finds the item that places an item on the road: the nearest one, the item itself first, that a checkpoint
// delivers, with the checkpoints that deliver it. A direct placement so takes precedence over one of an item above
// it, and an item that two checkpoints deliver has two owners, both kept. It gives "" for an item that no checkpoint
// delivers, directly or through an item above it.
func (r *road) owner(id string) (string, []string) {
	for seen := map[string]bool{}; id != "" && !seen[id]; id = r.byID[id].EParent {
		seen[id] = true
		if cps := r.in[id]; len(cps) > 0 {
			return id, cps
		}
	}
	return "", nil
}

// delivered reports whether a checkpoint delivers the item, directly or through an item above it.
func (r *road) delivered(row index.Row) bool {
	via, _ := r.owner(row.ID)
	return via != ""
}

// schedulable reports whether an item is work that a checkpoint can deliver on its own: an item of a work kind that
// is not a group of features. The same answer decides what is unplanned and what is subwork.
func (r *road) schedulable(row index.Row, groups map[string]bool) bool {
	return slices.Contains(r.p.WorkKinds(), row.Kind) && !groups[row.ID]
}

// standsUnder gives the checkpoints that an item stands under: those that own it by the rule of SubworkOf and of the
// unplanned. What is no work of its own, such as a group of features or a screen, list --unplanned and --subwork
// leave out, so it stands only under the checkpoints that deliver it.
func (r *road) standsUnder(row index.Row, groups map[string]bool) []string {
	if !r.schedulable(row, groups) {
		return r.in[row.ID]
	}
	_, cps := r.owner(row.ID)
	return cps
}

// readRoad reads the items and the links of the store into a road, with the items and the groups of features.
func readRoad(x *index.Index, p *preset.Preset) (*road, []index.Row, map[string]bool, error) {
	rows, err := x.List(index.Filter{})
	if err != nil {
		return nil, nil, nil, err
	}
	links, err := x.Links()
	if err != nil {
		return nil, nil, nil, err
	}
	return newRoad(p, rows, links), rows, featureGroups(p, rows), nil
}

// NoWorkOf finds the open items of the board that a list of road work leaves out, since they are no work of their own,
// each marked true when it is a group of features, whose parts are the work, and false when it is of a kind that a
// checkpoint plans only by delivering it, such as a screen. With a checkpoint, it finds what stands under the work
// that the checkpoint delivers, which its subwork leaves out; without one, what no checkpoint delivers, which the
// unplanned leave out. An item that a checkpoint delivers itself is that checkpoint's work, and is never left out.
func NoWorkOf(x *index.Index, p *preset.Preset, checkpoint string) (map[string]bool, error) {
	r, rows, groups, err := readRoad(x, p)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, row := range rows {
		if slices.Contains(p.BoardKinds(), row.Kind) && !r.schedulable(row, groups) && !p.IsClosed(row.Status) && r.leftOutOf(row.ID, checkpoint) {
			out[row.ID] = groups[row.ID]
		}
	}
	return out, nil
}

// leftOutOf reports whether an item that is no work of its own falls in the list of the checkpoint: under its work,
// or, with no checkpoint, in the unplanned.
func (r *road) leftOutOf(id, checkpoint string) bool {
	via, cps := r.owner(id)
	if checkpoint == "" {
		return via == ""
	}
	return via != "" && via != id && slices.Contains(cps, checkpoint)
}

// SubworkOf gives the subwork of a checkpoint: each schedulable item, not put away, that the checkpoint covers through
// an item above it that it delivers, and that no checkpoint delivers itself. It is keyed by the delivered item the
// subwork comes through, in tree order under each.
func SubworkOf(x *index.Index, p *preset.Preset, checkpoint string) (map[string][]string, error) {
	r, rows, groups, err := readRoad(x, p)
	if err != nil {
		return nil, err
	}
	out := map[string][]string{}
	for via, ids := range r.ownedThrough(rows) {
		if !slices.Contains(r.in[via], checkpoint) {
			continue
		}
		for _, id := range ids {
			if row := r.byID[id]; r.schedulable(row, groups) && !p.IsAway(row.Status) {
				out[via] = append(out[via], id)
			}
		}
	}
	return out, nil
}

// ownedThrough gives, by each item that a checkpoint delivers, the items under it that its checkpoints own through
// it: each item whose nearest delivered item above it is that one, and that no checkpoint delivers itself, in tree
// order. A stop of the road is left out, since no checkpoint owns one.
func (r *road) ownedThrough(rows []index.Row) map[string][]string {
	out := map[string][]string{}
	for _, row := range rows {
		if !r.ownable(row.ID) {
			continue
		}
		if via, _ := r.owner(row.ID); via != "" && via != row.ID {
			out[via] = append(out[via], row.ID)
		}
	}
	return out
}

// ownable reports whether a checkpoint can own an item: any item but a stop of the road, which the fact owner gives
// no owner.
func (r *road) ownable(id string) bool {
	return !slices.Contains(r.stopKinds(), r.byID[id].Kind)
}
