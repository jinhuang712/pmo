package views

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// Reminder is something that is worth a look and breaks no rule, with the items it is about.
type Reminder struct {
	Text string   `json:"text"`
	IDs  []string `json:"ids"`
}

// remindedIDs is how many items a reminder names. The rest are counted, since naming hundreds helps nobody.
const remindedIDs = 10

func (r Reminder) String() string {
	if len(r.IDs) == 0 {
		return r.Text
	}
	ids, more := r.IDs, ""
	if len(ids) > remindedIDs {
		more = fmt.Sprintf(" and %d more", len(ids)-remindedIDs)
		ids = ids[:remindedIDs]
	}
	return fmt.Sprintf("%s (%d): %s%s", r.Text, len(r.IDs), strings.Join(ids, ", "), more)
}

// Reminders lists what is worth a look. dir is the folder of the store, where the files of the items are.
func Reminders(x *index.Index, p *preset.Preset, dir string, read Past) ([]Reminder, error) {
	rows, err := x.List(index.Filter{})
	if err != nil {
		return nil, err
	}
	links, err := x.Links()
	if err != nil {
		return nil, err
	}
	r := newRoad(p, rows, links)
	var out []Reminder
	for _, rule := range r.rules(rows, dir, newPast(read)) {
		var ids []string
		for _, row := range rows {
			if rule.test(row) {
				ids = append(ids, row.ID)
			}
		}
		if len(ids) > 0 {
			out = append(out, Reminder{Text: rule.text, IDs: ids})
		}
	}
	return out, nil
}

// rule is a reminder in words, and the test that an item it is about passes.
type rule struct {
	text string
	test func(index.Row) bool
}

func (r *road) rules(rows []index.Row, dir string, was past) []rule {
	return []rule{
		{"verified with no proof", func(row index.Row) bool { return r.unproven(row) && !was.cameIn(row.ID, r.p.DoneStatus) }},
		{"a checkpoint is verified and something it delivers is not", func(row index.Row) bool { return r.early(row, was) }},
		{"verified while an eval that must pass has not", func(row index.Row) bool { return row.Status == r.p.DoneStatus && r.unmet(row.ID) }},
		{"an eval has a result and no proof", func(row index.Row) bool { return row.Result != "" && row.Proof == "" }},
		{"a feature is agreed and no checkpoint delivers it", r.offRoad(rows)},
		{"a feature is being built and its screen has no picked option", r.unpicked},
		{"a file that hangs on the item is missing", func(row index.Row) bool { return fileGone(dir, row.Files) }},
	}
}

// unproven reports whether an item of the board is verified and does not say what proved it.
func (r *road) unproven(row index.Row) bool {
	return row.Status == r.p.DoneStatus && row.Proof == "" && slices.Contains(r.p.BoardKinds(), row.Kind)
}

// early reports whether a checkpoint was called verified before its work was. What it delivered may be open again by
// now, since a feature goes back to building when more is planned under it, and that takes nothing from the checkpoint.
func (r *road) early(row index.Row, was past) bool {
	done, owed := r.p.DoneStatus, r.owed(row.ID)
	if row.Kind != r.p.CheckpointKind() || row.Status != done || r.proven(owed) == len(owed) || was.cameIn(row.ID, done) {
		return false
	}
	at := was.since(row.ID, done)
	return slices.ContainsFunc(owed, func(o index.Row) bool { return o.Status != done && !was.had(o.ID, done, at) })
}

// offRoad finds the open features that were agreed on and that no checkpoint delivers, on their own or through the
// item they sit under. A feature with features under it is a group, and its parts are looked at one by one.
// A project with no checkpoint has no road to be off.
func (r *road) offRoad(rows []index.Row) func(index.Row) bool {
	hasRoad := slices.ContainsFunc(rows, func(row index.Row) bool { return row.Kind == r.p.CheckpointKind() })
	group := map[string]bool{}
	for _, row := range rows {
		if slices.Contains(r.p.ClassKinds(), row.Kind) {
			group[row.EParent] = true
		}
	}
	return func(row index.Row) bool {
		return hasRoad && !group[row.ID] && r.openFeature(row) && r.reached(row, stageAgreed) && !r.delivered(row)
	}
}

// openFeature reports whether the item is a feature that is being worked towards.
func (r *road) openFeature(row index.Row) bool {
	return slices.Contains(r.p.ClassKinds(), row.Kind) && !r.p.IsClosed(row.Status) && !r.p.IsSide(row.Status)
}

func (r *road) delivered(row index.Row) bool {
	for seen := map[string]bool{}; !seen[row.ID]; row = r.byID[row.EParent] {
		if len(r.in[row.ID]) > 0 {
			return true
		}
		seen[row.ID] = true
	}
	return false
}

// unpicked reports whether a feature is being built while a screen that draws it has no picked option.
func (r *road) unpicked(row index.Row) bool {
	undecided := func(id string) bool {
		screen := r.byID[id]
		return !r.p.IsAway(screen.Status) && !r.reached(screen, stagePicked)
	}
	return r.openFeature(row) && r.reached(row, stageStarted) && slices.ContainsFunc(r.drew[row.ID], undecided)
}

func fileGone(dir string, files []string) bool {
	return slices.ContainsFunc(files, func(f string) bool {
		_, err := os.Stat(filepath.Join(dir, filepath.FromSlash(f)))
		return err != nil
	})
}
