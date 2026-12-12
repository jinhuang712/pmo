package views

import (
	"slices"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// Summary is where the project stands: one part for each module, and one for the items under none.
type Summary struct {
	Scopes []Scope     `json:"scopes"`
	Store  *StoreState `json:"store,omitempty"`
}

// StoreState says how far the committed store trails HEAD without judging thresholds.
type StoreState struct {
	CommitsBehind     int   `json:"commits_behind,omitempty"`
	LastUpdatedAt     int64 `json:"last_updated_at,omitempty"`
	WorkCommitsBehind int   `json:"work_commits_behind,omitempty"`
	WorkUpdatedAt     int64 `json:"work_updated_at,omitempty"`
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
	// InModules counts the checkpoints of the modules, for the items under no module, whose road is theirs.
	InModules *ModuleCheckpoints `json:"in_modules,omitempty"`
	// Rules are the items that all work must follow, which an agent reads in full before it starts.
	Rules []RuleCount `json:"rules,omitempty"`
	// Questions are what only the owner can settle and what holds up work.
	Questions []Question        `json:"questions,omitempty"`
	Attention *AttentionSummary `json:"attention,omitempty"`
	Kinds     []KindCounts      `json:"kinds"`
	Unplanned int               `json:"unplanned,omitempty"`
	Missing   *MissingSummary   `json:"missing,omitempty"`
	Uncovered *UncoveredSummary `json:"uncovered,omitempty"`
	Open      []OpenItem        `json:"open"`
}

// MissingSummary counts open leaf work items lacking optional planning metadata.
type MissingSummary struct {
	Effort   int `json:"effort,omitempty"`
	Priority int `json:"priority,omitempty"`
	Class    int `json:"class,omitempty"`
	Tags     int `json:"tags,omitempty"`
}

// AttentionSummary counts halted items, missed evals, active building, claimed, or explicitly noted non-closed items without reading git history.
type AttentionSummary struct {
	Halted      int `json:"halted,omitempty"`
	MissedEvals int `json:"missed_evals,omitempty"`
	Building    int `json:"building,omitempty"`
	Claimed     int `json:"claimed,omitempty"`
	Noted       int `json:"noted,omitempty"`
}

// CheckpointState is a checkpoint and how far its delivery is.
type CheckpointState struct {
	ID          string `json:"id"`
	Number      string `json:"number"`
	Mark        string `json:"mark"`
	Title       string `json:"title"`
	Phase       string `json:"phase"`
	Delivered   int    `json:"delivered"`
	Done        int    `json:"done"`
	Evals       int    `json:"evals,omitempty"`
	EvalsMet    int    `json:"evals_met,omitempty"`
	Tasksets    int    `json:"tasksets,omitempty"`
	TasksetsMet int    `json:"tasksets_met,omitempty"`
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
// not empty, is the ID of the one module to show. dir is where the project lies, for the tests that a proof names.
func MakeSummary(x *index.Index, p *preset.Preset, project, dir, in string) (*Summary, error) {
	rows, err := x.List(index.Filter{})
	if err != nil {
		return nil, err
	}
	s, err := newSummarizer(x, p, rows)
	if err != nil {
		return nil, err
	}
	if s.uncovered, err = UncoveredSet(x, p, dir); err != nil {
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
	s.groups = s.road.featureGroupIDs(rows)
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
	groups    map[string]bool
	uncovered map[string]bool
}

// scope summarizes the items of one module, or the items under none; it is nil when there are none.
func (s *summarizer) scope(name, module string, all []index.Row) *Scope {
	rows := s.scopeRows(module, all)
	if len(rows) == 0 {
		return nil
	}
	sc := &Scope{Name: name, Module: module, Kinds: s.kindCounts(rows), Open: s.openItems(rows)}
	sc.State, sc.Checkpoint = s.checkpoint(rows)
	if module == "" {
		sc.InModules = moduleCheckpoints(s.p, all)
	}
	sc.Milestone = s.milestone(rows)
	sc.Rules = s.rules(rows)
	sc.Questions = s.questions(rows)
	sc.Attention = s.attentionCount(rows)
	sc.Unplanned = s.unplannedOpen(rows)
	sc.Missing = missingSummary(s.p, rows, s.groups)
	sc.Uncovered = s.uncoveredSummary(rows)
	return sc
}

func missingSummary(p *preset.Preset, rows []index.Row, groups map[string]bool) *MissingSummary {
	work := p.WorkKinds()
	classes := p.ClassKinds()
	var m MissingSummary
	for _, r := range rows {
		if r.Status != "" && !p.IsClosed(r.Status) && !groups[r.ID] {
			countRowMissing(&m, r, work, classes)
		}
	}
	if m == (MissingSummary{}) {
		return nil
	}
	return &m
}

func countRowMissing(m *MissingSummary, r index.Row, work, classes []string) {
	if slices.Contains(classes, r.Kind) && r.Effort == "" {
		m.Effort++
	}
	if slices.Contains(work, r.Kind) {
		if r.Priority == "" {
			m.Priority++
		}
		if len(r.Tags) == 0 {
			m.Tags++
		}
	}
	if r.Kind == "issue" && r.Class == "" {
		m.Class++
	}
}

func (s *summarizer) isMissedEval(r index.Row) bool {
	k, ok := s.p.Kind(r.Kind)
	return ok && k.Eval && r.Result != "" && !s.p.Passes(r.Result)
}

func (s *summarizer) attentionCount(rows []index.Row) *AttentionSummary {
	var a AttentionSummary
	for _, r := range rows {
		s.addAttention(&a, r)
	}
	if a == (AttentionSummary{}) {
		return nil
	}
	return &a
}

func (s *summarizer) addAttention(a *AttentionSummary, r index.Row) {
	if r.Status == stageHalted {
		a.Halted++
	}
	if s.isMissedEval(r) {
		a.MissedEvals++
	}
	if r.Status == stageStarted && r.Kind != s.p.CheckpointKind() && !s.groups[r.ID] {
		a.Building++
	}
	if r.Status == stageClaimed {
		a.Claimed++
	}
	if r.Note != "" && !s.p.IsClosed(r.Status) {
		a.Noted++
	}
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
	scope := ExplicitGates
	if !s.p.IsClosed(r.Status) {
		scope = AllGates
	}
	gates := s.road.gates(r.ID, scope)
	tsKind := s.p.TasksetKind()
	evals, evalsMet, tasksets, tasksetsMet := 0, 0, 0, 0
	for _, g := range gates {
		if g.Kind == tsKind {
			tasksets++
			if g.Passed {
				tasksetsMet++
			}
			continue
		}
		evals++
		if g.Passed {
			evalsMet++
		}
	}
	return &CheckpointState{
		ID: r.ID, Number: r.NumberOrMark(), Mark: s.p.Mark(r.Status), Title: r.Title,
		Phase: s.road.phase(r), Delivered: len(owed), Done: s.road.proven(owed), Evals: evals, EvalsMet: evalsMet,
		Tasksets: tasksets, TasksetsMet: tasksetsMet, Next: s.road.next(r.ID),
	}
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
