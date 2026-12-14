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
// unplanned. A group of features is no work on its own, and list --unplanned and --subwork leave it out, so it stands
// only under the checkpoints that deliver it.
func (r *road) standsUnder(row index.Row, groups map[string]bool) []string {
	if groups[row.ID] {
		return r.in[row.ID]
	}
	_, cps := r.owner(row.ID)
	return cps
}

// NoWork counts the open items of the board that a list of road work leaves out, since they are no work of their
// own: screens, which a checkpoint plans only by delivering them, and groups of features, whose parts are the work.
type NoWork struct{ Screens, Groups int }

// NoWorkOf counts what a list of road work leaves out. With a checkpoint, it counts what stands under the work that
// the checkpoint delivers, which its subwork leaves out; without one, what no checkpoint delivers, which the
// unplanned leave out. An item that a checkpoint delivers itself is that checkpoint's work, and is never left out.
func NoWorkOf(x *index.Index, p *preset.Preset, checkpoint string) (NoWork, error) {
	rows, err := x.List(index.Filter{})
	if err != nil {
		return NoWork{}, err
	}
	links, err := x.Links()
	if err != nil {
		return NoWork{}, err
	}
	r := newRoad(p, rows, links)
	groups := featureGroups(p, rows)
	var out NoWork
	for _, row := range rows {
		if !slices.Contains(p.BoardKinds(), row.Kind) || r.schedulable(row, groups) || p.IsClosed(row.Status) || !r.leftOutOf(row.ID, checkpoint) {
			continue
		}
		if groups[row.ID] {
			out.Groups++
		} else {
			out.Screens++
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
	rows, err := x.List(index.Filter{})
	if err != nil {
		return nil, err
	}
	links, err := x.Links()
	if err != nil {
		return nil, err
	}
	r := newRoad(p, rows, links)
	groups := featureGroups(p, rows)
	out := map[string][]string{}
	for _, row := range rows {
		if !r.schedulable(row, groups) || p.IsAway(row.Status) {
			continue
		}
		if via, cps := r.owner(row.ID); via != "" && via != row.ID && slices.Contains(cps, checkpoint) {
			out[via] = append(out[via], row.ID)
		}
	}
	return out, nil
}
