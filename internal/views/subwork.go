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

// PlacementNote identifies an unusual source of inherited work. The
// placement is still recorded even when its source no longer counts as work.
type PlacementNote struct {
	ContextItem
	Reason string `json:"reason"`
}

func (r *road) placementNote(via string) *PlacementNote {
	row, ok := r.byID[via]
	if !ok {
		return nil
	}
	var reason string
	switch {
	case r.p.IsAway(row.Status):
		reason = "away"
	case !r.completes(row):
		reason = "reference"
	case r.isStop(via):
		reason = "road-stop"
	default:
		return nil
	}
	return &PlacementNote{ID: via, Kind: row.Kind, Status: row.Status, Title: row.Title, Reason: reason}
}

// Label describes the source immediately before its name.
func (n PlacementNote) Label() string {
	switch n.Reason {
	case "reference":
		return n.Kind + " reference"
	case "road-stop":
		return n.Kind
	default:
		return n.Status + " " + n.Kind
	}
}

func (r *road) unusualPlacement(row index.Row) []string {
	via, owners := r.owner(row.ID)
	if via == row.ID || r.placementNote(via) == nil {
		return nil
	}
	return append([]string{via}, owners...)
}

// schedulable reports whether an item is work that a checkpoint can deliver on its own: an item of a work kind that
// is neither a group of features nor a question that stands with the work it holds up. The same answer decides what
// is unplanned and what is subwork.
func (r *road) schedulable(row index.Row, groups map[string]bool) bool {
	return slices.Contains(r.p.WorkKinds(), row.Kind) && !groups[row.ID] && !r.standsWithItsWork(row)
}

// standsWithItsWork reports whether an item is an open question that open work waits for and that no checkpoint
// delivers. Its place is where that work stands, which may be in several checkpoints, so it needs no plan of its own.
func (r *road) standsWithItsWork(row index.Row) bool {
	return row.Class == r.p.AskClass && !r.p.IsClosed(row.Status) && len(r.in[row.ID]) == 0 && len(r.heldUp(row.ID)) > 0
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
	q := NewQuery(x, p, FactSource{})
	err := q.prepare()
	return q.road, q.rows, q.groups, err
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
