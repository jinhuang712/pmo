package views

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jinhuang712/pmo/internal/history"
	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

const (
	hoursPerDay = 24
	ageDays3    = 3
	ageDays7    = 7
	ageDays14   = 14
	ageDays30   = 30
)

// AgeBuckets counts items across fixed disjoint age ranges so callers read project tempo without threshold filtering.
type AgeBuckets struct {
	D3     int `json:"d3"`
	D7     int `json:"d7"`
	D14    int `json:"d14"`
	D30    int `json:"d30"`
	Over30 int `json:"over30"`
	// FirstCommit counts the items that have stood so since the first commit of the store, on FirstCommitAt: unchanged
	// for the activity, and in their status for a stage. When that happened is not known: the day of the first commit
	// is the day the project came to pmo, and a project that moves brings hundreds of items along in it.
	FirstCommit   int   `json:"first_commit,omitempty"`
	FirstCommitAt int64 `json:"first_commit_at,omitempty"`
}

// addTimes counts an item by its times: as first committed, or by the age of its last change.
func (b *AgeBuckets) addTimes(t *history.Times, now time.Time) {
	switch {
	case asFirstCommitted(t):
		b.FirstCommit++
		b.FirstCommitAt = t.Added
	case t != nil:
		b.add(t.Changed, now)
	}
}

func (b *AgeBuckets) add(changedAt int64, now time.Time) {
	if changedAt <= 0 {
		return
	}
	*[]*int{&b.D3, &b.D7, &b.D14, &b.D30, &b.Over30}[ageBucket(changedAt, now)]++
}

// AgeLabels name the five age buckets, from the newest to the oldest, which do not overlap and fix no cutoff of
// their own: a reader judges what is old.
var AgeLabels = []string{"≤3d", "4–7d", "8–14d", "15–30d", ">30d"}

// ageBucket gives the place in AgeLabels of the bucket of a moment, by its age at now.
func ageBucket(at int64, now time.Time) int {
	day := hoursPerDay * time.Hour
	age := now.Sub(time.Unix(at, 0))
	for i, days := range []int{ageDays3, ageDays7, ageDays14, ageDays30} {
		if age <= time.Duration(days)*day {
			return i
		}
	}
	return len(AgeLabels) - 1
}

func (b AgeBuckets) total() int {
	return b.D3 + b.D7 + b.D14 + b.D30 + b.Over30 + b.FirstCommit
}

func (b AgeBuckets) String() string {
	var parts []string
	for i, count := range []int{b.D3, b.D7, b.D14, b.D30, b.Over30} {
		if count > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", count, AgeLabels[i]))
		}
	}
	if b.FirstCommit > 0 {
		parts = append(parts, fmt.Sprintf("%d since the first commit (%s)", b.FirstCommit, Day(b.FirstCommitAt)))
	}
	return strings.Join(parts, " · ")
}

// InboxItem is an item needing review or carrying an attached note.
type InboxItem struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Status    string `json:"status,omitempty"`
	Priority  string `json:"priority,omitempty"`
	Title     string `json:"title"`
	Summary   string `json:"summary,omitempty"`
	Note      string `json:"note,omitempty"`
	ChangedAt int64  `json:"changed_at,omitempty"`
	// SinceFirstCommit says that the item has stood so since the first commit of the store, and ChangedAt is that commit.
	SinceFirstCommit bool `json:"since_first_commit,omitempty"`
}

// RecentItem is an item created or updated in git history (optionally filtered by Since).
type RecentItem struct {
	InboxItem
	Event string `json:"event"`
	At    int64  `json:"at"`
}

// Inbox holds the conversational attention queue, honest age distributions, and recent items anchored to nodes.
type Inbox struct {
	Scope          string       `json:"scope,omitempty"`
	Since          string       `json:"since,omitempty"`
	Activity       *AgeBuckets  `json:"activity,omitempty"`
	Questions      []Question   `json:"questions"`
	Halted         []InboxItem  `json:"halted"`
	HaltedAge      *AgeBuckets  `json:"halted_age,omitempty"`
	MissedEvals    []InboxItem  `json:"missed_evals"`
	Building       []InboxItem  `json:"building"`
	BuildingAge    *AgeBuckets  `json:"building_age,omitempty"`
	Claimed        []InboxItem  `json:"claimed"`
	ClaimedAge     *AgeBuckets  `json:"claimed_age,omitempty"`
	Noted          []InboxItem  `json:"noted"`
	Unplanned      []InboxItem  `json:"unplanned"`
	UnplannedTotal int          `json:"unplanned_total"`
	Recent         []RecentItem `json:"recent"`
}

// InboxOpts configures MakeInbox.
type InboxOpts struct {
	ModuleID   string
	Now        time.Time
	Since      time.Duration
	SinceLabel string
	Times      map[string]*history.Times
}

// MakeInbox builds an attention queue across the whole store or one module.
func MakeInbox(x *index.Index, p *preset.Preset, opts InboxOpts) (*Inbox, error) {
	rows, err := x.List(index.Filter{})
	if err != nil {
		return nil, err
	}
	s, err := newSummarizer(x, p, rows)
	if err != nil {
		return nil, err
	}
	scoped := filterInboxScope(s, opts.ModuleID, rows)
	since := opts.SinceLabel
	if since == "" && opts.Since > 0 {
		since = opts.Since.String()
	}
	out := &Inbox{
		Scope:       opts.ModuleID,
		Since:       since,
		Activity:    s.collectActivity(scoped, opts.Times, opts.Now),
		Questions:   s.questions(scoped),
		Halted:      []InboxItem{},
		MissedEvals: []InboxItem{},
		Building:    []InboxItem{},
		Claimed:     []InboxItem{},
		Noted:       []InboxItem{},
		Unplanned:   []InboxItem{},
		Recent:      []RecentItem{},
	}
	if out.Questions == nil {
		out.Questions = []Question{}
	}
	seen := markSeenQuestions(out.Questions)
	out.Halted, out.HaltedAge = s.collectStage(scoped, opts, seen, func(r index.Row) bool {
		return r.Status == stageHalted
	})
	out.MissedEvals = s.collectMissedEvals(scoped, seen)
	out.Building, out.BuildingAge = s.collectStage(scoped, opts, seen, func(r index.Row) bool {
		return r.Status == stageStarted && r.Kind != p.CheckpointKind() && !s.groups[r.ID]
	})
	out.Claimed, out.ClaimedAge = s.collectStage(scoped, opts, seen, func(r index.Row) bool {
		return r.Status == stageClaimed
	})
	out.Noted = s.collectNoted(scoped, seen)
	out.Unplanned = s.collectUnplanned(scoped)
	out.UnplannedTotal = len(out.Unplanned)
	out.Recent = s.collectRecent(scoped, opts.Times, opts.Now, opts.Since)
	return out, nil
}

func filterInboxScope(s *summarizer, moduleID string, rows []index.Row) []index.Row {
	var out []index.Row
	for _, r := range rows {
		if moduleID != "" && r.Module != moduleID {
			continue
		}
		if !s.isModule(r) {
			out = append(out, r)
		}
	}
	return out
}

func markSeenQuestions(qs []Question) map[string]bool {
	seen := make(map[string]bool, len(qs))
	for _, q := range qs {
		seen[q.ID] = true
	}
	return seen
}

func (s *summarizer) isDocNode(r index.Row) bool {
	k, ok := s.p.Kind(r.Kind)
	return ok && (k.Role == preset.RoleSection || k.Role == preset.RoleLead)
}

func (s *summarizer) collectActivity(rows []index.Row, times map[string]*history.Times, now time.Time) *AgeBuckets {
	if len(times) == 0 {
		return nil
	}
	var b AgeBuckets
	for _, r := range rows {
		if !s.isDocNode(r) {
			b.addTimes(times[r.ID], now)
		}
	}
	if b.total() == 0 {
		return nil
	}
	return &b
}

func toInboxItem(r index.Row) InboxItem {
	return InboxItem{ID: r.ID, Kind: r.Kind, Status: r.Status, Priority: r.Priority, Title: r.Title, Summary: r.Summary, Note: r.Note}
}

func (s *summarizer) collectStage(rows []index.Row, opts InboxOpts, seen map[string]bool, match func(index.Row) bool) ([]InboxItem, *AgeBuckets) {
	var matched []index.Row
	for _, r := range rows {
		if match(r) {
			matched = append(matched, r)
			seen[r.ID] = true
		}
	}
	sortRows(s.p, matched)
	slices.SortStableFunc(matched, func(a, b index.Row) int {
		return cmpChangedOldestFirst(stageAt(opts.Times[a.ID], a.Status), stageAt(opts.Times[b.ID], b.Status))
	})
	var buckets AgeBuckets
	out := make([]InboxItem, len(matched))
	for i, r := range matched {
		it := toInboxItem(r)
		it.ChangedAt = stageAt(opts.Times[r.ID], r.Status)
		if it.SinceFirstCommit = inStatusSinceFirstCommit(opts.Times[r.ID], r.Status); it.SinceFirstCommit {
			buckets.FirstCommit++
			buckets.FirstCommitAt = it.ChangedAt
		} else {
			buckets.add(it.ChangedAt, opts.Now)
		}
		out[i] = it
	}
	if buckets.total() == 0 {
		return out, nil
	}
	return out, &buckets
}

// stageAt is when an item last came to its status, as git saw it, or when it last changed when git saw no move.
func stageAt(t *history.Times, status string) int64 {
	if t == nil {
		return 0
	}
	for _, m := range slices.Backward(t.Moves) {
		if m.Status == status {
			return m.At
		}
	}
	return t.Changed
}

func cmpChangedOldestFirst(a, b int64) int {
	switch {
	case a == b:
		return 0
	case a <= 0:
		return 1
	case b <= 0:
		return -1
	default:
		return cmp.Compare(a, b)
	}
}

func (s *summarizer) collectMissedEvals(rows []index.Row, seen map[string]bool) []InboxItem {
	var matched []index.Row
	for _, r := range rows {
		if s.isMissedEval(r) {
			matched = append(matched, r)
			seen[r.ID] = true
		}
	}
	return s.sortedInboxItems(matched)
}

func (s *summarizer) collectNoted(rows []index.Row, seen map[string]bool) []InboxItem {
	var matched []index.Row
	for _, r := range rows {
		if r.Note != "" && !s.p.IsClosed(r.Status) && !seen[r.ID] {
			matched = append(matched, r)
		}
	}
	return s.sortedInboxItems(matched)
}

func (s *summarizer) collectUnplanned(rows []index.Row) []InboxItem {
	var matched []index.Row
	for _, r := range rows {
		if s.unplanned[r.ID] && r.Status != "" && !s.p.IsClosed(r.Status) {
			matched = append(matched, r)
		}
	}
	return s.sortedInboxItems(matched)
}

func (s *summarizer) sortedInboxItems(rows []index.Row) []InboxItem {
	sortRows(s.p, rows)
	out := make([]InboxItem, len(rows))
	for i, r := range rows {
		out[i] = toInboxItem(r)
	}
	return out
}

func (s *summarizer) collectRecent(rows []index.Row, times map[string]*history.Times, now time.Time, since time.Duration) []RecentItem {
	if len(times) == 0 {
		return []RecentItem{}
	}
	var cutoff int64
	if since > 0 {
		cutoff = now.Add(-since).Unix()
	}
	out := []RecentItem{}
	for _, r := range rows {
		if s.isDocNode(r) {
			continue
		}
		// an item as the first commit left it came in with the store, and nothing happened to it since
		if t := times[r.ID]; t != nil && t.Changed > 0 && (cutoff == 0 || t.Changed >= cutoff) && !asFirstCommitted(t) {
			out = append(out, RecentItem{InboxItem: toInboxItem(r), Event: recentEvent(t, cutoff), At: t.Changed})
		}
	}
	slices.SortFunc(out, func(a, b RecentItem) int {
		return cmp.Or(cmp.Compare(b.At, a.At), strings.Compare(a.ID, b.ID))
	})
	return out
}

func recentEvent(t *history.Times, cutoff int64) string {
	if n := len(t.Moves); n > 0 && t.Moves[n-1].At >= cutoff && (t.Moves[n-1].At > t.Added || n > 1) {
		if cutoff > 0 || t.Moves[n-1].At >= t.Changed {
			return "moved to " + t.Moves[n-1].Status
		}
	}
	if t.Added > 0 && t.Added >= cutoff && (cutoff > 0 || t.Changed == t.Added) {
		return "added"
	}
	return "changed"
}
