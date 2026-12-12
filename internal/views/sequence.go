package views

import (
	"slices"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// Where a checkpoint stands on the one road of a project.
const (
	PlaceDone  = "done"  // closed: verified, or put away
	PlaceNow   = "now"   // building or claimed
	PlaceNext  = "next"  // the first open one in the order that is not now, on hold or halted
	PlaceLater = "later" // any other open one
)

// Stop is one checkpoint on the one road of a project.
type Stop struct {
	ID     string `json:"id"`
	Number string `json:"number"`
	Module string `json:"module,omitempty"`
	// ModuleTitle is the title of the module, for a text that shows no IDs.
	ModuleTitle string `json:"-"`
	Title       string `json:"title"`
	Summary     string `json:"summary,omitempty"`
	Status      string `json:"status"`
	// Work counts what it delivers, when it delivers anything.
	Work *Work `json:"work,omitempty"`
	// Step is the step of an open checkpoint: 1 when it waits for nothing open, and one more than the latest it waits for.
	// It is 0 for a closed one, and for one that waits for itself through a cycle.
	Step  int    `json:"step,omitempty"`
	Place string `json:"place"`
}

// Sequence lists every checkpoint that is not put away in one order: the open ones by step, then the ones whose waits
// form a cycle, then the closed ones. A checkpoint waits for what its waits-for links name, through milestones and
// releases, and for the open checkpoint before it on the road of its own module. Within a step, and among the closed,
// the order is the order of the tree.
// A checkpoint of the project itself, in a project with modules, has the name of the project for its module's title,
// since its number is one that the modules have too.
func Sequence(x *index.Index, p *preset.Preset, project string) ([]Stop, error) {
	rows, err := x.List(index.Filter{})
	if err != nil {
		return nil, err
	}
	links, err := x.Links()
	if err != nil {
		return nil, err
	}
	stops := newRoad(p, rows, links).sequence(rows)
	if slices.ContainsFunc(stops, func(s Stop) bool { return s.Module != "" }) {
		for i := range stops {
			if stops[i].Module == "" {
				stops[i].ModuleTitle = project
			}
		}
	}
	return stops, nil
}

// sequence orders the checkpoints of the rows, which are in the order of the tree.
func (r *road) sequence(rows []index.Row) []Stop {
	var open, done []index.Row
	for _, row := range rows {
		switch {
		case row.Kind != r.p.CheckpointKind() || r.p.IsAway(row.Status):
		case r.p.IsClosed(row.Status):
			done = append(done, row)
		default:
			open = append(open, row)
		}
	}
	steps := r.steps(open)
	ordered := slices.Clone(open)
	slices.SortStableFunc(ordered, func(a, b index.Row) int { return stepOrder(steps[a.ID]) - stepOrder(steps[b.ID]) })
	out := make([]Stop, 0, len(ordered)+len(done))
	next := false
	for _, row := range ordered {
		s := r.roadStop(row, steps[row.ID], PlaceLater)
		if s.Place = r.openPlace(row); s.Place == PlaceLater && !next && r.ready(row) {
			s.Place, next = PlaceNext, true
		}
		out = append(out, s)
	}
	for _, row := range done {
		out = append(out, r.roadStop(row, 0, PlaceDone))
	}
	return out
}

// stepOrder puts the checkpoints of a cycle, which have no step, after every step.
func stepOrder(step int) int {
	if step == 0 {
		return int(^uint(0) >> 2)
	}
	return step
}

func (r *road) roadStop(row index.Row, step int, place string) Stop {
	s := Stop{ID: row.ID, Number: row.NumberOrMark(), Module: row.Module, Title: row.Title, Summary: row.Summary, Status: row.Status, Step: step, Place: place}
	if row.Module != "" {
		s.ModuleTitle = r.byID[row.Module].Title
	}
	if owed := r.owed(row.ID); len(owed) > 0 {
		s.Work = &Work{Done: r.proven(owed), Of: len(owed)}
	}
	return s
}

// openPlace says whether an open checkpoint is at work now.
func (r *road) openPlace(row index.Row) string {
	if row.Status == stageStarted || row.Status == stageClaimed {
		return PlaceNow
	}
	return PlaceLater
}

// ready reports whether an open checkpoint could be taken up next: one that is on hold or halted stands still.
func (r *road) ready(row index.Row) bool {
	return !r.p.IsSide(row.Status)
}

// steps gives each open checkpoint its step, by the waits between them, and leaves out the ones in a cycle.
func (r *road) steps(open []index.Row) map[string]int {
	waits := r.openWaits(open)
	steps := map[string]int{}
	for changed := true; changed; {
		changed = false
		for _, row := range open {
			if _, ok := steps[row.ID]; ok {
				continue
			}
			if step, ok := stepAfter(waits[row.ID], steps); ok {
				steps[row.ID], changed = step, true
			}
		}
	}
	return steps
}

// stepAfter is one more than the latest step of what a checkpoint waits for, when all of those have a step.
func stepAfter(waits []string, steps map[string]int) (int, bool) {
	step := 1
	for _, w := range waits {
		s, ok := steps[w]
		if !ok {
			return 0, false
		}
		step = max(step, s+1)
	}
	return step, true
}

// openWaits lists, for each open checkpoint, the open checkpoints it waits for: through waits-for, and the one
// before it on the road of its module.
func (r *road) openWaits(open []index.Row) map[string][]string {
	isOpen := map[string]bool{}
	for _, row := range open {
		isOpen[row.ID] = true
	}
	out := map[string][]string{}
	before := map[string]string{}
	for _, row := range open {
		if prev, ok := before[row.Module]; ok {
			out[row.ID] = append(out[row.ID], prev)
		}
		before[row.Module] = row.ID
		out[row.ID] = append(out[row.ID], r.upstreamOpen(row.ID, isOpen)...)
	}
	return out
}

// upstreamOpen lists the open checkpoints that a road stop waits for, looking through the milestones and releases it
// waits for, as the page of the project does.
func (r *road) upstreamOpen(id string, isOpen map[string]bool) []string {
	var found []string
	seen := map[string]bool{id: true}
	queue := slices.Clone(r.wait[id])
	for len(queue) > 0 {
		next := queue[0]
		queue = queue[1:]
		row, ok := r.byID[next]
		if seen[next] || !ok || r.p.IsAway(row.Status) {
			continue
		}
		seen[next] = true
		if row.Kind == r.p.CheckpointKind() {
			if isOpen[next] {
				found = append(found, next)
			}
			continue
		}
		queue = append(queue, r.wait[next]...)
	}
	return found
}

// stepsOf gives the step of each open checkpoint on the one road, for the page, which orders by it as Sequence does.
func (r *road) stepsOf(rows []index.Row) map[string]int {
	out := map[string]int{}
	for _, s := range r.sequence(rows) {
		out[s.ID] = s.Step
	}
	return out
}
