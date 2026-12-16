// Package views makes the views of a project that answer a question at a glance: the summary, a search, the road and
// the page that holds them. Each view is data first, so the text and the page show the same.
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
	// Incoming is the work of the module that checkpoints of other modules deliver.
	Incoming *Incoming `json:"incoming,omitempty"`
	Subwork  []Subwork `json:"subwork,omitempty"`
	// Milestone is the next bar on the road that is not cleared.
	Milestone        *MilestoneState `json:"milestone,omitempty"`
	StandingOnly     int             `json:"standing_only,omitempty"`
	VerifiedWithGaps int             `json:"verified_with_gaps,omitempty"`
	State            string          `json:"state"` // "open", "none open" or "none"
	// InModules counts the checkpoints of the modules, for the items under no module, whose road is theirs.
	InModules *ModuleCheckpoints `json:"in_modules,omitempty"`
	// Rules are the items that all work must follow, which an agent reads in full before it starts.
	Rules []RuleCount `json:"rules,omitempty"`
	// Questions are what only the owner can settle and what holds up work.
	Questions []Question `json:"questions,omitempty"`
	// Attention counts what needs attention, and AttentionLists are the commands that list it, each counted by the
	// list it names; Unplanned counts the open work that no checkpoint owns, which UnplannedList lists. The engine
	// fills them: the line of the project for the whole project, and the line of a module for that module.
	Attention      *AttentionSummary `json:"attention,omitempty"`
	AttentionLists []string          `json:"-"`
	Kinds          []KindCounts      `json:"kinds"`
	Unplanned      int               `json:"unplanned,omitempty"`
	UnplannedList  string            `json:"-"`
	AwayOnly       []OpenItem        `json:"away_only,omitempty"`
	Missing        *MissingSummary   `json:"missing,omitempty"`
	Uncovered      *UncoveredSummary `json:"uncovered,omitempty"`
	UncoveredList  string            `json:"-"`
	Open           []OpenItem        `json:"open"`
	// WholeProject names, for the scope of the items under no module in a project with modules, the keys of its counts
	// that cover the whole project, every module too, while its other keys count the items under no module alone. It
	// is empty for any other scope, whose counts are its own.
	WholeProject []string `json:"whole_project,omitempty"`
}

// wholeProjectKeys are the keys of the scope of the items under no module that count the whole project.
var wholeProjectKeys = []string{"attention", "unplanned", "missing", "uncovered"}

// Whole says that the attention, unplanned, missing and uncovered lines of the scope count the whole project.
func (sc Scope) Whole() bool { return len(sc.WholeProject) > 0 }

// AttentionSummary counts the items of any kind that are halted or claimed, the schedulable work that is building,
// the evals that missed, and the items that carry a note, as the lists that the attention line names keep them.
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
	// Planned preserves the remaining order even when its first item cannot start.
	Planned []PlannedItem `json:"planned,omitempty"`
	// Verify lists unblocked claims separately from work to take up.
	Verify []Claim `json:"verify,omitempty"`
	// PendingStops are direct delivery requirements outside the work queue.
	PendingStops []ContextItem `json:"pending_stops,omitempty"`
	// AssignmentConflicts identifies work placed in several checkpoints.
	AssignmentConflicts []AssignmentConflict `json:"assignment_conflicts,omitempty"`
	// Next is the first unblocked, ordered item with an unambiguous assignment.
	Next *OpenItem `json:"next,omitempty"`
	// Unordered counts, when nothing is next since nobody has said the order, the open items that nothing stops and
	// that have no place in the order of its work.
	Unordered int `json:"unordered,omitempty"`
	// Blocked counts, when nothing is next since every open item of its work is blocked, those items.
	Blocked int `json:"blocked,omitempty"`
	// Unmet counts, when nothing is next since nothing open can be taken up while evals have not passed, those evals.
	Unmet int `json:"unmet,omitempty"`
	// Paused counts, when nothing is next since all the open work is on hold or halted, those items.
	Paused int `json:"paused,omitempty"`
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
	// Replaced counts the rules that another replaces, which Count leaves out: they are records, no longer to follow.
	Replaced int `json:"replaced,omitempty"`
}

// StatusCount is a status and how many items are at it.
type StatusCount struct {
	Status string `json:"status"`
	Count  int    `json:"count"`
}

// OpenItem names an item and its current status and priority.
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
		root := s.scope(project, "", rows)
		if root != nil && slices.ContainsFunc(rows, s.isModule) {
			root.WholeProject = wholeProjectKeys
		}
		out.add(root)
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
	s := &summarizer{p: p, byID: map[string]index.Row{}, road: newRoad(p, rows, links), replaced: Replacements(p, links)}
	s.groups = s.road.featureGroupIDs(rows)
	s.unplanned = s.road.unplannedSet(rows, s.groups)
	s.subwork = s.road.indexSubwork(rows, s.groups)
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
	subwork   subworkIndex
	// replaced are the decisions and design rules that another replaces, which are records and no longer to follow.
	replaced map[string]Replacement
}

// scope summarizes the items of one module, or the items under none; it is nil when there are none.
func (s *summarizer) scope(name, module string, all []index.Row) *Scope {
	rows := s.scopeRows(module, all)
	if len(rows) == 0 {
		return nil
	}
	sc := &Scope{Name: name, Module: module, Kinds: s.kindCounts(rows), Open: s.openItems(rows)}
	sc.State, sc.Checkpoint = s.checkpoint(rows)
	for _, row := range rows {
		if row.Kind == s.p.CheckpointKind() {
			sc.Subwork = s.subwork.inCheckpoint(sc.Subwork, row.ID)
		}
		if s.road.onlyAway(row, s.groups) {
			sc.AwayOnly = append(sc.AwayOnly, openItem(row))
		}
	}
	s.countVerifiedGaps(sc, rows)
	if module == "" {
		sc.InModules = moduleCheckpoints(s.p, name, all)
	} else {
		sc.Incoming = s.incoming(module, rows)
	}
	sc.Milestone = s.milestone(rows)
	sc.Rules = s.rules(rows)
	sc.Questions = s.questions(rows)
	sc.Missing = s.missing(module, rows, all)
	return sc
}

// countVerifiedGaps counts the direct obligations in force today. A new
// standing taskset can apply to older work without changing its history.
func (s *summarizer) countVerifiedGaps(sc *Scope, rows []index.Row) {
	for _, row := range rows {
		if row.Status != s.p.DoneStatus {
			continue
		}
		gap, standingOnly := directGaps(s.road.conditions(row.ID))
		if gap {
			sc.VerifiedWithGaps++
			if standingOnly {
				sc.StandingOnly++
			}
		}
	}
}

func directGaps(conditions []Condition) (gap, standingOnly bool) {
	standingOnly = true
	for _, c := range conditions {
		if !c.Passed {
			gap = true
			standingOnly = standingOnly && c.Source == standingSource
		}
	}
	return gap, gap && standingOnly
}

// missing counts the open work that lacks a field as pmo list --missing keeps it, scoped as the line's commands are:
// the module for the line of a module, and the whole project for the line of the project.
func (s *summarizer) missing(module string, rows, all []index.Row) *MissingSummary {
	if module == "" {
		rows = all
	}
	return missingSummary(s.p, rows, s.groups)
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
		if s.road.isActiveCheckpoint(r) {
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

func (r *road) isActiveCheckpoint(cp index.Row) bool {
	if cp.Status == stageStarted || cp.Status == stageClaimed {
		return true
	}
	return slices.ContainsFunc(r.owed(cp.ID), func(it index.Row) bool {
		return (it.Status == stageStarted || it.Status == stageClaimed) && !r.isStop(it.ID)
	})
}

// Choose the milestone in this scope, then count its direct checkpoint
// prerequisites across the whole project, including waits by place.
func (s *summarizer) milestone(rows []index.Row) *MilestoneState {
	for _, r := range rows {
		if r.Kind != s.p.GateKind() || s.p.IsClosed(r.Status) {
			continue
		}
		m := &MilestoneState{ID: r.ID, Mark: s.p.Mark(r.Status), Title: r.Title}
		for _, id := range s.road.directWaits(r.ID) {
			if cp := s.byID[id]; cp.Kind == s.p.CheckpointKind() && !s.p.IsClosed(cp.Status) {
				m.Left++
			}
		}
		return m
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
	state := &CheckpointState{
		ID: r.ID, Number: r.NumberOrMark(), Mark: s.p.Mark(r.Status), Title: r.Title,
		Phase: s.road.phase(r), Delivered: len(owed), Done: s.road.proven(owed), Evals: evals, EvalsMet: evalsMet,
		Tasksets: tasksets, TasksetsMet: tasksetsMet,
	}
	s.road.nextWork(state, owed)
	return state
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
		out = append(out, openItem(r))
	}
	return out
}
