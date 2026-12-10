package views

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// Summary is where the project stands: one part for each module, and one for the items under none.
type Summary struct {
	Scopes       []Scope `json:"scopes"`
	DriftCommits int     `json:"drift_commits,omitempty"`
}

// Scope is one module, or the items under no module.
type Scope struct {
	// Name is the title of the module, or the name of the project folder.
	Name   string `json:"name"`
	Module string `json:"module,omitempty"` // the ID of the module
	// Checkpoint is the first checkpoint that is not closed, and State says what there is when it is none.
	Checkpoint *CheckpointState `json:"checkpoint,omitempty"`
	// Milestone is the next bar on the road that is not cleared.
	Milestone *MilestoneState `json:"milestone,omitempty"`
	State     string          `json:"state"` // "open", "none open" or "none"
	// Rules are the items that all work must follow, which an agent reads in full before it starts.
	Rules []RuleCount `json:"rules,omitempty"`
	// Questions are what only the owner can settle and what holds up work.
	Questions []Question        `json:"questions,omitempty"`
	Attention *AttentionSummary `json:"attention,omitempty"`
	Kinds     []KindCounts      `json:"kinds"`
	Unplanned int               `json:"unplanned,omitempty"`
	Open      []OpenItem        `json:"open"`
}

// AttentionSummary counts claimed or explicitly noted non-closed items without reading git history.
type AttentionSummary struct {
	Claimed int `json:"claimed,omitempty"`
	Noted   int `json:"noted,omitempty"`
}

// CheckpointState is a checkpoint and how far its delivery is.
type CheckpointState struct {
	ID        string `json:"id"`
	Number    string `json:"number"`
	Mark      string `json:"mark"`
	Title     string `json:"title"`
	Phase     string `json:"phase"`
	Delivered int    `json:"delivered"`
	Done      int    `json:"done"`
	// Next is the open item that comes next in the order of its work, when the work has an order.
	Next *OpenItem `json:"next,omitempty"`
}

// MilestoneState is a milestone and how many checkpoints still stand before it.
type MilestoneState struct {
	ID    string `json:"id"`
	Mark  string `json:"mark"`
	Title string `json:"title"`
	Left  int    `json:"left"`
}

// KindCounts is how many items of a kind are at each status.
type KindCounts struct {
	Kind   string        `json:"kind"`
	Counts []StatusCount `json:"counts"`
}

// RuleCount is a kind of rule and how many there are.
type RuleCount struct {
	Kind   string   `json:"kind"`
	Count  int      `json:"count"`
	Tags   []string `json:"tags,omitempty"`
	Scoped int      `json:"scoped,omitempty"`
}

// StatusCount is a status and how many items are at it.
type StatusCount struct {
	Status string `json:"status"`
	Count  int    `json:"count"`
}

// OpenItem is an item of high priority that is not closed.
type OpenItem struct {
	ID       string `json:"id"`
	Priority string `json:"priority"`
	Status   string `json:"status"`
	Title    string `json:"title"`
}

// MakeSummary collects the summary. project names the part for the items under no module; in, when it is
// not empty, is the ID of the one module to show.
func MakeSummary(x *index.Index, p *preset.Preset, project, in string) (*Summary, error) {
	rows, err := x.List(index.Filter{})
	if err != nil {
		return nil, err
	}
	s, err := newSummarizer(x, p, rows)
	if err != nil {
		return nil, err
	}
	out := &Summary{}
	if in == "" {
		out.add(s.scope(project, "", rows))
	}
	for _, r := range rows {
		if s.isModule(r) && (in == "" || in == r.ID) {
			out.add(s.scope(r.Title, r.ID, rows))
		}
	}
	return out, nil
}

func newSummarizer(x *index.Index, p *preset.Preset, rows []index.Row) (*summarizer, error) {
	links, err := x.Links()
	if err != nil {
		return nil, err
	}
	s := &summarizer{p: p, byID: map[string]index.Row{}, road: newRoad(p, rows, links)}
	s.unplanned = s.road.unplannedSet(rows)
	for _, r := range rows {
		s.byID[r.ID] = r
	}
	return s, nil
}

func (s *Summary) add(sc *Scope) {
	if sc != nil {
		s.Scopes = append(s.Scopes, *sc)
	}
}

type summarizer struct {
	p         *preset.Preset
	byID      map[string]index.Row
	road      *road
	unplanned map[string]bool
}

// scope summarizes the items of one module, or the items under none; it is nil when there are none.
func (s *summarizer) scope(name, module string, all []index.Row) *Scope {
	rows := s.scopeRows(module, all)
	if len(rows) == 0 {
		return nil
	}
	sc := &Scope{Name: name, Module: module, Kinds: s.kindCounts(rows), Open: s.openItems(rows)}
	sc.State, sc.Checkpoint = s.checkpoint(rows)
	sc.Milestone = s.milestone(rows)
	sc.Rules = s.rules(rows)
	sc.Questions = s.questions(rows)
	sc.Attention = s.attentionCount(rows)
	sc.Unplanned = s.unplannedOpen(rows)
	return sc
}

func (s *summarizer) attentionCount(rows []index.Row) *AttentionSummary {
	var a AttentionSummary
	for _, r := range rows {
		if r.Status == stageClaimed {
			a.Claimed++
		}
		if r.Note != "" && !s.p.IsClosed(r.Status) {
			a.Noted++
		}
	}
	if a.Claimed == 0 && a.Noted == 0 {
		return nil
	}
	return &a
}

func (s *summarizer) scopeRows(module string, all []index.Row) []index.Row {
	var rows []index.Row
	for _, r := range all {
		if r.Module == module && r.ID != module && !s.isModule(r) {
			rows = append(rows, r)
		}
	}
	return rows
}

func (s *summarizer) kindCounts(rows []index.Row) []KindCounts {
	out := []KindCounts{}
	for _, k := range s.p.Kinds {
		if counts := s.counts(k, rows); len(counts) > 0 {
			out = append(out, KindCounts{Kind: k.Name, Counts: counts})
		}
	}
	return out
}

func (s *summarizer) unplannedOpen(rows []index.Row) int {
	n := 0
	for _, r := range rows {
		if s.unplanned[r.ID] && r.Status != "" && !s.p.IsClosed(r.Status) {
			n++
		}
	}
	return n
}

func (s *summarizer) isModule(r index.Row) bool {
	k, ok := s.p.Kind(r.Kind)
	return ok && k.Role == preset.RoleModule
}

// checkpoint finds the current checkpoint: the first open one in order with active work,
// or else the first open one in order.
func (s *summarizer) checkpoint(rows []index.Row) (string, *CheckpointState) {
	open, anyCP := s.openCheckpoints(rows)
	if !anyCP {
		return "none", nil
	}
	if len(open) == 0 {
		return "none open", nil
	}
	for _, r := range open {
		if s.isActiveCheckpoint(r) {
			return "open", s.progress(r)
		}
	}
	return "open", s.progress(open[0])
}

func (s *summarizer) openCheckpoints(rows []index.Row) (open []index.Row, anyCP bool) {
	for _, r := range rows {
		if r.Kind != s.p.CheckpointKind() {
			continue
		}
		anyCP = true
		if !s.p.IsClosed(r.Status) {
			open = append(open, r)
		}
	}
	return open, anyCP
}

func (s *summarizer) isActiveCheckpoint(cp index.Row) bool {
	if cp.Status == stageStarted || cp.Status == stageClaimed {
		return true
	}
	return slices.ContainsFunc(s.road.owed(cp.ID), func(it index.Row) bool {
		return it.Status == stageStarted || it.Status == stageClaimed
	})
}

// milestone finds the next milestone that is not cleared, and counts the open checkpoints before it.
func (s *summarizer) milestone(rows []index.Row) *MilestoneState {
	left := 0
	for _, r := range rows {
		switch {
		case s.p.IsClosed(r.Status):
		case r.Kind == s.p.CheckpointKind():
			left++
		case r.Kind == s.p.GateKind():
			return &MilestoneState{ID: r.ID, Mark: s.p.Mark(r.Status), Title: r.Title, Left: left}
		}
	}
	return nil
}

// progress says how many of the items that a checkpoint delivers have been proven.
func (s *summarizer) progress(r index.Row) *CheckpointState {
	owed := s.road.owed(r.ID)
	return &CheckpointState{ID: r.ID, Number: r.NumberOrMark(), Mark: s.p.Mark(r.Status), Title: r.Title,
		Phase: s.road.phase(r), Delivered: len(owed), Done: s.road.proven(owed), Next: s.road.next(r.ID)}
}

// rules counts the rules, by kind.
func (s *summarizer) rules(rows []index.Row) []RuleCount {
	var out []RuleCount
	for _, k := range s.p.Kinds {
		if !k.Rule {
			continue
		}
		if rc := s.ruleStats(k.Name, rows); rc.Count > 0 {
			out = append(out, rc)
		}
	}
	return out
}

func (s *summarizer) ruleStats(kind string, rows []index.Row) RuleCount {
	rc := RuleCount{Kind: kind}
	for _, r := range rows {
		if r.Kind != kind {
			continue
		}
		rc.Count++
		if len(r.Scopes) > 0 || r.Module != "" {
			rc.Scoped++
		}
		rc.Tags = append(rc.Tags, r.Tags...)
	}
	slices.Sort(rc.Tags)
	rc.Tags = slices.Compact(rc.Tags)
	return rc
}

// evalCounts says how many checks are met, missed, recorded and not measured.
func (s *summarizer) evalCounts(k preset.Kind, rows []index.Row) []StatusCount {
	n := map[string]int{}
	for _, r := range rows {
		if r.Kind == k.Name {
			n[s.p.EvalState(r.Value, r.Result).Name]++
		}
	}
	var out []StatusCount
	for _, st := range preset.EvalStates {
		if n[st.Name] > 0 {
			out = append(out, StatusCount{Status: st.Name, Count: n[st.Name]})
		}
	}
	return out
}

// counts says how many items of a kind are at each status, in the order of the pipeline.
func (s *summarizer) counts(k preset.Kind, rows []index.Row) []StatusCount {
	if k.Eval {
		return s.evalCounts(k, rows)
	}
	if !k.Status {
		return nil
	}
	n := map[string]int{}
	for _, r := range rows {
		if r.Kind == k.Name {
			n[r.Status]++
		}
	}
	var out []StatusCount
	for _, st := range s.p.Statuses {
		if n[st.Name] > 0 {
			out = append(out, StatusCount{Status: st.Name, Count: n[st.Name]})
		}
	}
	return out
}

// openItems lists the items of the two highest priorities that are not closed.
func (s *summarizer) openItems(rows []index.Row) []OpenItem {
	urgent := s.p.Priorities[:min(2, len(s.p.Priorities))]
	var in []index.Row
	for _, r := range rows {
		if slices.Contains(urgent, r.Priority) && r.Status != "" && !s.p.IsClosed(r.Status) {
			in = append(in, r)
		}
	}
	sortRows(s.p, in)
	out := []OpenItem{}
	for _, r := range in {
		out = append(out, OpenItem{ID: r.ID, Priority: r.Priority, Status: r.Status, Title: r.Title})
	}
	return out
}

// Text writes the summary as plain text.
func (s *Summary) Text(p *preset.Preset) string {
	var out strings.Builder
	for i, sc := range s.Scopes {
		if i > 0 {
			out.WriteString("\n")
		}
		sc.writeText(&out, p)
	}
	if s.DriftCommits > 0 {
		if out.Len() > 0 {
			out.WriteString("\n")
		}
		fmt.Fprintf(&out, "drift: %d commits since project.pmo was updated — capture issues (pmo add issue) or update status (pmo set)\n", s.DriftCommits)
	}
	return out.String()
}

// writeCheckpoint says where on the road the project is, and what comes next there.
func (sc Scope) writeCheckpoint(out *strings.Builder) {
	switch {
	case sc.Checkpoint != nil:
		c := sc.Checkpoint
		fmt.Fprintf(out, "  checkpoint: %s %s %s [%s] — %s, %d of %d delivered items verified\n", c.Mark, c.Number, c.Title, c.ID, c.Phase, c.Done, c.Delivered)
		if n := c.Next; n != nil {
			fmt.Fprintf(out, "  next: %s  %s  %s  %s\n", n.ID, cmp.Or(n.Priority, "-"), n.Status, n.Title)
		}
	case sc.State == "none open":
		out.WriteString("  checkpoint: none open\n")
	default:
		out.WriteString("  checkpoint: no checkpoints\n")
	}
}

func (sc Scope) writeText(out *strings.Builder, p *preset.Preset) {
	if sc.Module != "" {
		fmt.Fprintf(out, "%s [%s]\n", sc.Name, sc.Module)
	} else {
		fmt.Fprintf(out, "%s\n", sc.Name)
	}
	sc.writeCheckpoint(out)
	if m := sc.Milestone; m != nil {
		fmt.Fprintf(out, "  milestone: %s %s [%s] — %d open checkpoints before it\n", m.Mark, m.Title, m.ID, m.Left)
	}
	for _, r := range sc.Rules {
		sc.writeRule(out, r)
	}
	sc.writeQuestions(out)
	sc.writeAttention(out)
	for _, k := range sc.Kinds {
		parts := make([]string, len(k.Counts))
		for i, c := range k.Counts {
			parts[i] = fmt.Sprintf("%d %s", c.Count, c.Status)
		}
		fmt.Fprintf(out, "  %s: %s\n", k.Kind, strings.Join(parts, " · "))
	}
	if sc.Unplanned > 0 {
		fmt.Fprintf(out, "  unplanned: %d open\n", sc.Unplanned)
	}
	if len(sc.Open) > 0 {
		fmt.Fprintf(out, "  open %s:\n", strings.Join(p.Priorities[:min(2, len(p.Priorities))], "/"))
		for _, it := range sc.Open {
			fmt.Fprintf(out, "    %s  %s  %s  %s\n", it.ID, it.Priority, it.Status, it.Title)
		}
	}
}

func (sc Scope) writeRule(out *strings.Builder, r RuleCount) {
	if r.Count <= 12 && r.Scoped == 0 && len(r.Tags) == 0 {
		fmt.Fprintf(out, "  %s: %d to follow, best read in full before any work: pmo tree %s --full\n", r.Kind, r.Count, r.Kind)
		return
	}
	var notes []string
	if len(r.Tags) > 0 {
		notes = append(notes, "tags: "+strings.Join(r.Tags, ", "))
	}
	if r.Scoped > 0 {
		notes = append(notes, fmt.Sprintf("%d scoped", r.Scoped))
	}
	notes = append(notes, "use --titles, --tag, or --for <path>")
	fmt.Fprintf(out, "  %s: %d to follow (%s): pmo tree %s --full\n", r.Kind, r.Count, strings.Join(notes, "; "), r.Kind)
}

func (sc Scope) writeAttention(out *strings.Builder) {
	if sc.Attention == nil {
		return
	}
	var parts []string
	if sc.Attention.Claimed > 0 {
		parts = append(parts, fmt.Sprintf("%d claimed", sc.Attention.Claimed))
	}
	if sc.Attention.Noted > 0 {
		parts = append(parts, fmt.Sprintf("%d noted", sc.Attention.Noted))
	}
	fmt.Fprintf(out, "  attention: %s (run pmo inbox)\n", strings.Join(parts, ", "))
}
