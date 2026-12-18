package views

import (
	"fmt"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
)

// Subwork describes an open descendant. Its immediate parent can be several
// levels below the item that gives it a checkpoint.
type Subwork struct {
	ID              string         `json:"id"`
	Title           string         `json:"title"`
	Status          string         `json:"status"`
	Parent          string         `json:"parent"`
	ParentTitle     string         `json:"parent_title"`
	Checkpoint      string         `json:"checkpoint,omitempty"`
	CheckpointTitle string         `json:"checkpoint_title,omitempty"`
	PlacementNote   *PlacementNote `json:"placement_note,omitempty"`
}

// A direct placement starts a new subtree, even within the same checkpoint.
// The delivery walk and both shorter reads use the same boundaries.
type subworkIndex struct {
	road     *road
	groups   map[string]bool
	children map[string][]string
}

func (r *road) indexSubwork(rows []index.Row, groups map[string]bool) subworkIndex {
	children := make(map[string][]string)
	for _, row := range rows {
		if row.EParent != "" && len(r.deliverers(row)) == 0 {
			children[row.EParent] = append(children[row.EParent], row.ID)
		}
	}
	return subworkIndex{road: r, groups: groups, children: children}
}

func (s subworkIndex) openBelow(id string) []string {
	queue := slices.Clone(s.children[id])
	if len(queue) == 0 {
		return nil
	}
	seen := map[string]bool{id: true}
	var open []string
	for i := 0; i < len(queue); i++ {
		dst := queue[i]
		if seen[dst] {
			continue
		}
		seen[dst] = true
		row := s.road.byID[dst]
		if s.road.schedulable(row, s.groups) && !s.road.p.IsClosed(row.Status) {
			open = append(open, dst)
		}
		queue = append(queue, s.children[dst]...)
	}
	return open
}

func (s subworkIndex) appendBelow(out []Subwork, id, checkpoint string) []Subwork {
	if len(s.children[id]) == 0 {
		return out
	}
	cp := s.road.byID[checkpoint]
	via, _ := s.road.placement(id)
	note := s.road.placementNote(via)
	for _, child := range s.openBelow(id) {
		row := s.road.byID[child]
		out = append(out, Subwork{ID: child, Title: row.Title, Status: row.Status, Parent: row.EParent,
			ParentTitle: s.road.byID[row.EParent].Title, Checkpoint: checkpoint, CheckpointTitle: cp.Title, PlacementNote: note})
	}
	return out
}

func (s subworkIndex) inCheckpoint(out []Subwork, checkpoint string) []Subwork {
	for _, id := range s.road.deliveryOrder(checkpoint) {
		out = s.appendBelow(out, id, checkpoint)
	}
	return out
}

func (s subworkIndex) forItem(id string) []Subwork {
	if s.road.byID[id].Kind == s.road.p.CheckpointKind() {
		return s.inCheckpoint(nil, id)
	}
	if len(s.children[id]) == 0 {
		return nil
	}
	_, owners := s.road.placement(id)
	if len(owners) == 0 {
		return s.appendBelow(nil, id, "")
	}
	var out []Subwork
	for _, cp := range owners {
		out = s.appendBelow(out, id, cp)
	}
	return out
}

// Text identifies both ends in a multi-item check, including when a
// checkpoint and an item it delivers are checked in the same request.
func (w Subwork) Text(refs *Refs) string {
	parent := w.ParentTitle + refs.Bracket(w.Parent)
	if n := w.PlacementNote; n != nil {
		if n.ID == w.Parent {
			parent = n.Label() + " " + parent
		} else {
			parent += " through " + n.Label() + " " + n.Title + refs.Bracket(n.ID)
		}
	}
	line := Cols(refs.ID(w.ID), w.Status, w.Title) + " under " + parent
	if w.Checkpoint != "" {
		line += " in " + w.CheckpointTitle + refs.Bracket(w.Checkpoint)
	}
	return line
}

func (sc Scope) writeSubwork(out *strings.Builder, r *Refs, f *Few) {
	for _, w := range sc.Subwork[:f.take(sc.groupName("open subtasks"), len(sc.Subwork))] {
		fmt.Fprintf(out, "  subwork: %s\n", w.Text(r))
	}
}
