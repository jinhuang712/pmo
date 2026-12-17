package views

import (
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// DeliveryAssessment is the closure of the required work, not the contents
// of a shipment. Each item carries one shortest path. All edges, including
// other ways to the same item, remain in their source's conditions.
type DeliveryAssessment struct {
	Ready bool           `json:"ready"`
	Items []DeliveryItem `json:"items"`
}

// DeliveryItem states the recorded work and the conditions reached on one path.
type DeliveryItem struct {
	ID           string        `json:"id"`
	Kind         string        `json:"kind"`
	Title        string        `json:"title"`
	Status       string        `json:"status"`
	Path         []string      `json:"path"`
	Proof        string        `json:"proof,omitempty"`
	AcceptedAt   string        `json:"accepted_at,omitempty"`
	Conditions   []Condition   `json:"conditions"`
	Observations []Observation `json:"observations,omitempty"`
	Limits       []string      `json:"limits,omitempty"`
}

// Observation is context only. A failed watch or an open child does not
// create an obligation. A separate must-pass or delivery link still can.
type Observation struct {
	Source string   `json:"source"`
	ID     string   `json:"id"`
	Title  string   `json:"title"`
	Status string   `json:"status,omitempty"`
	Now    *EvalObs `json:"now,omitempty"`
}

type deliveryReader struct {
	r        *road
	ev       *evidenceCache
	signals  *evidence
	groups   map[string]bool
	children map[string][]string
	limits   map[string][]string
}

// DeliveryOf includes the direct result for each requested item. Reuse
// the same gate, audit and history data across overlapping walks.
func DeliveryOf(x *index.Index, p *preset.Preset, ids []string, src HistorySource, reminders []Reminder) ([]Readiness, error) {
	rows, err := x.List(index.Filter{})
	if err != nil {
		return nil, err
	}
	links, err := x.Links()
	if err != nil {
		return nil, err
	}
	problems, err := x.Problems()
	if err != nil {
		return nil, err
	}
	r := newRoad(p, rows, links)
	ev := newEvidenceCache(x, p, r, src)
	d := &deliveryReader{
		r: r, ev: ev, signals: newEvidence(p, rows, links, r, nil), groups: r.featureGroupIDs(rows),
		children: map[string][]string{}, limits: map[string][]string{},
	}
	d.indexChildren(rows)
	d.indexLimits(problems, reminders)
	g := GateFinder{r: r}
	out := make([]Readiness, len(ids))
	for i, id := range ids {
		a := d.walk(id)
		out[i] = g.readiness(id, ev)
		out[i].Delivery = a
	}
	return out, nil
}

func (d *deliveryReader) indexChildren(rows []index.Row) {
	for _, row := range rows {
		if row.EParent != "" && len(d.r.deliverers(row)) == 0 {
			d.children[row.EParent] = append(d.children[row.EParent], row.ID)
		}
	}
}

func (d *deliveryReader) indexLimits(problems []index.Problem, reminders []Reminder) {
	for _, problem := range problems {
		switch problem.Code {
		case index.CodeMissingLink, index.CodeLink, index.CodeMergeMarkers, index.CodeParentLoop, index.CodeFormerTaken:
			d.limits[problem.ID] = append(d.limits[problem.ID], problem.Message)
		}
	}
	for _, rem := range reminders {
		if rem.proofRef {
			for _, id := range rem.IDs {
				d.limits[id] = append(d.limits[id], rem.Text+" ("+strings.Join(rem.Others[id], ", ")+")")
			}
		}
	}
}

// reach visits each item once and preserves every edge for cycle detection.
func (d *deliveryReader) reach(root string) ([]DeliveryItem, map[string][]string) {
	r := d.r
	ids := []string{root}
	paths := map[string][]string{root: {root}}
	edges := map[string][]string{}
	var items []DeliveryItem
	for i := 0; i < len(ids); i++ {
		id := ids[i]
		row := r.byID[id]
		item := DeliveryItem{
			ID: id, Kind: row.Kind, Title: row.Title, Status: row.Status, Proof: row.Proof,
			Path: paths[id], Conditions: r.conditions(id), Limits: slices.Clone(d.limits[id]),
		}
		for _, c := range item.Conditions {
			// Only status-bearing work needs its own assessment. An eval
			// used as a deliverable is assessed on the edge itself.
			if c.Status == "" {
				continue
			}
			edges[id] = append(edges[id], c.ID)
			if paths[c.ID] == nil {
				paths[c.ID] = append(slices.Clone(paths[id]), c.Type, c.ID)
				ids = append(ids, c.ID)
			}
		}
		items = append(items, item)
	}
	d.ev.preloadItems(ids)
	return items, edges
}

func (d *deliveryReader) walk(root string) *DeliveryAssessment {
	items, edges := d.reach(root)
	a := &DeliveryAssessment{Ready: true, Items: items}
	loop := tarjan{next: func(id string) []string { return edges[id] }, index: map[string]int{}, low: map[string]int{}, on: map[string]bool{}, in: map[string]bool{}}
	loop.visit(root)
	for i := range a.Items {
		item := &a.Items[i]
		if loop.in[item.ID] {
			item.Limits = append(item.Limits, "dependency cycle")
		}
		if i == 0 && d.ev.unmerged() {
			item.Limits = append(item.Limits, "unresolved merge")
		}
		if !d.assess(item) {
			a.Ready = false
		}
	}
	return a
}

func (d *deliveryReader) assess(item *DeliveryItem) bool {
	row := d.r.byID[item.ID]
	if d.r.multiDelivered(row) {
		item.Limits = append(item.Limits, "conflicting owners: "+strings.Join(d.r.deliverers(row), ", "))
	}
	if isAcceptedRow(d.r.p, row) {
		item.AcceptedAt = d.ev.evidenceCommit(row.ID)
		if item.AcceptedAt == "" {
			item.Limits = append(item.Limits, "acceptance history unavailable")
		}
	}
	item.Observations = d.observations(row.ID)
	ready := len(item.Limits) == 0
	for i := range item.Conditions {
		c := &item.Conditions[i]
		d.assessCondition(row, c)
		if !c.Clear() {
			ready = false
		}
	}
	return ready
}

// Clear means the direct condition passed and the wider assessment found
// no reason to question it.
func (c Condition) Clear() bool {
	return c.Passed && !c.Failed && c.Review == "" && c.Unknown == ""
}

func (d *deliveryReader) assessCondition(row index.Row, c *Condition) {
	if c.ID != "" && len(d.limits[c.ID]) > 0 && c.Status == "" {
		c.Unknown = strings.Join(d.limits[c.ID], ", ")
	}
	switch c.Type {
	case GapTaskset:
		d.assessTaskset(row, c)
	case GapEval:
		d.assessEvalTarget(row, c)
	case GapProof:
		// The proof text is on the item. Its meaning is for a reviewer.
	default:
		if other, ok := d.r.byID[c.ID]; ok {
			d.assessDependency(row, other, c)
		}
	}
}

func (d *deliveryReader) assessTaskset(row index.Row, c *Condition) {
	c.Failed = c.Result != "" && !c.Passed
	if other, ok := d.r.byID[c.ID]; ok && c.Source == standingSource {
		c.Why = string(d.ev.standingDuty(row, other))
	}
}

func (d *deliveryReader) assessEvalTarget(row index.Row, c *Condition) {
	other, ok := d.r.byID[c.ID]
	if !ok {
		if c.Unknown == "" {
			c.Unknown = "missing target"
		}
		return
	}
	if !isEvalKind(d.r.p, other.Kind) {
		if c.Unknown == "" {
			c.Unknown = "target is not an eval"
		}
		return
	}
	d.assessEval(row, other, c)
}

func (d *deliveryReader) assessDependency(row, other index.Row, c *Condition) {
	r := d.r
	if isEvalKind(r.p, other.Kind) {
		c.Evidence = &EvalEvidence{ID: other.ID, Title: other.Title, Now: snapOfRow(r.p, other).obs, Available: true}
		c.Failed = other.Result != "" && !r.evalSatisfied(other)
	} else if c.Passed && isAcceptedRow(r.p, row) {
		d.compareAcceptance(row.ID, c)
	}
}

func (d *deliveryReader) assessEval(row, other index.Row, c *Condition) {
	r := d.r
	ev := d.ev.evalEvidenceFor(row, r.passRes[[2]string{row.ID, c.ID}], other)
	c.Evidence = &ev
	c.Failed = other.Result != "" && !r.evalSatisfied(other)
	switch {
	case ev.Context == "late-link":
		c.Review = "requirement added after acceptance"
	case !ev.Available && isAcceptedRow(r.p, row):
		if c.Unknown == "" {
			c.Unknown = "acceptance evidence unavailable"
		}
	case ev.Accepted != nil && ev.Accepted.Target != ev.Now.Target:
		c.Review = "criterion changed since acceptance"
	case c.Passed:
		d.reviewPass(other, c)
	}
}

func (d *deliveryReader) reviewPass(other index.Row, c *Condition) {
	switch {
	case !d.r.evalSatisfied(other) && !c.Failed:
		c.Review = "saved pass lacks a current observation"
	case c.Evidence.Accepted != nil && !d.r.p.Passes(c.Evidence.Result):
		c.Review = "accepted without a passing result"
	}
}

// Compare the actual transitions, never wall-clock timestamps, last edits,
// or proof wording. A merge may have brought in a side branch's acceptance.
func (d *deliveryReader) compareAcceptance(id string, c *Condition) {
	parent, _ := d.ev.acceptanceMove(id)
	child, _ := d.ev.acceptanceMove(c.ID)
	from, to := moveCommit(child), moveCommit(parent)
	if from == "" || to == "" || from == to {
		return
	}
	included := child.Step <= parent.Step
	if parent.Origin != "" || child.Origin != "" {
		if d.ev.src.Ancestor == nil {
			c.Unknown = "acceptance order unavailable"
			return
		}
		var known bool
		included, known = d.ev.src.Ancestor(from, to)
		if !known {
			c.Unknown = "acceptance order unavailable"
			return
		}
	}
	if !included {
		c.Review = "dependent proof predates or excludes this verification"
	}
}

func (d *deliveryReader) observations(id string) []Observation {
	r := d.r
	var out []Observation
	add := func(source, dst string) {
		row := r.byID[dst]
		o := Observation{Source: source, ID: dst, Title: row.Title, Status: row.Status}
		if isEvalKind(r.p, row.Kind) {
			now := snapOfRow(r.p, row).obs
			o.Now = &now
		}
		out = append(out, o)
	}
	for _, dst := range d.signals.watched[id] {
		add(linkWatches, dst)
	}
	for _, dst := range d.signals.checkedBy[id] {
		add("checked-by", dst)
	}
	// A separate placement takes an entire subtree out of inherited work.
	queue := slices.Clone(d.children[id])
	seen := map[string]bool{id: true}
	for i := 0; i < len(queue); i++ {
		dst := queue[i]
		if seen[dst] {
			continue
		}
		seen[dst] = true
		row := r.byID[dst]
		if r.schedulable(row, d.groups) && !r.p.IsClosed(row.Status) {
			add("subwork", dst)
		}
		queue = append(queue, d.children[dst]...)
	}
	return out
}
