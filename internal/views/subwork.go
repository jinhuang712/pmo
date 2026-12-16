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
	if !r.ownable(id) {
		return "", nil
	}
	return r.placement(id)
}

// placement also finds links on a stop when locating the work below it.
func (r *road) placement(id string) (string, []string) {
	return index.Owner(id, func(id string) []string { return r.in[id] }, func(id string) string { return r.byID[id].EParent })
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

// standsUnder gives the checkpoints that an item stands under: those that own it, as the fact owner says, when it is
// schedulable. What is no work of its own, such as a group of features or a screen, stands only under the
// checkpoints that deliver it.
func (r *road) standsUnder(row index.Row, groups map[string]bool) []string {
	if !r.ownable(row.ID) {
		return nil
	}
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
	return !r.isStop(id)
}
