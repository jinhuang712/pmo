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
	inboxListLimit = 10
	inboxRecentCap = 15
	hoursPerDay    = 24
)

// InboxItem is an item needing review or carrying an attached note.
type InboxItem struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Status   string `json:"status,omitempty"`
	Priority string `json:"priority,omitempty"`
	Title    string `json:"title"`
	Summary  string `json:"summary,omitempty"`
	Note     string `json:"note,omitempty"`
}

// RecentItem is an item created or updated within the requested time window.
type RecentItem struct {
	InboxItem
	Event string `json:"event"`
	At    int64  `json:"at"`
}

// Inbox holds the conversational attention queue, always anchored to items.
type Inbox struct {
	Scope          string       `json:"scope,omitempty"`
	SinceDays      int          `json:"since_days"`
	Questions      []Question   `json:"questions"`
	Claimed        []InboxItem  `json:"claimed"`
	Noted          []InboxItem  `json:"noted"`
	Unplanned      []InboxItem  `json:"unplanned"`
	UnplannedTotal int          `json:"unplanned_total"`
	Recent         []RecentItem `json:"recent"`
}

// InboxOpts configures MakeInbox.
type InboxOpts struct {
	ModuleID string
	Now      time.Time
	Since    time.Duration
	Times    map[string]*history.Times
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
	out := &Inbox{
		Scope:     opts.ModuleID,
		SinceDays: max(1, int(opts.Since/(hoursPerDay*time.Hour))),
		Questions: s.questions(scoped),
		Claimed:   []InboxItem{},
		Noted:     []InboxItem{},
		Unplanned: []InboxItem{},
		Recent:    []RecentItem{},
	}
	if out.Questions == nil {
		out.Questions = []Question{}
	}
	seen := markSeenQuestions(out.Questions)
	out.Claimed = s.collectClaimed(scoped, seen)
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

func toInboxItem(r index.Row) InboxItem {
	return InboxItem{ID: r.ID, Kind: r.Kind, Status: r.Status, Priority: r.Priority, Title: r.Title, Summary: r.Summary, Note: r.Note}
}

func (s *summarizer) collectClaimed(rows []index.Row, seen map[string]bool) []InboxItem {
	var matched []index.Row
	for _, r := range rows {
		if r.Status == stageClaimed {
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
	if len(times) == 0 || since <= 0 {
		return []RecentItem{}
	}
	cutoff := now.Add(-since).Unix()
	out := []RecentItem{}
	for _, r := range rows {
		if k, ok := s.p.Kind(r.Kind); ok && (k.Role == preset.RoleSection || k.Role == preset.RoleLead) {
			continue
		}
		if t := times[r.ID]; t != nil && t.Changed >= cutoff {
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
		return "moved to " + t.Moves[n-1].Status
	}
	if t.Added > 0 && t.Added >= cutoff {
		return "added"
	}
	return "changed"
}

// Text formats the inbox for human/agent review, omitting empty sections.
func (ib *Inbox) Text() string {
	if len(ib.Questions)+len(ib.Claimed)+len(ib.Noted)+ib.UnplannedTotal+len(ib.Recent) == 0 {
		return "nothing needs attention\n"
	}
	var out strings.Builder
	writeInboxQuestions(&out, ib.Questions)
	writeInboxSection(&out, inboxSection{heading: "claimed", items: ib.Claimed, total: len(ib.Claimed)})
	writeInboxSection(&out, inboxSection{heading: "noted", items: ib.Noted, total: len(ib.Noted)})
	writeInboxSection(&out, inboxSection{heading: "unplanned", items: ib.Unplanned, total: ib.UnplannedTotal, capN: inboxListLimit, moreCmd: "run pmo list --unplanned --open"})
	writeInboxRecent(&out, ib.SinceDays, ib.Recent)
	return out.String()
}

type inboxSection struct {
	heading string
	items   []InboxItem
	total   int
	capN    int
	moreCmd string
}

func writeInboxQuestions(out *strings.Builder, qs []Question) {
	if len(qs) == 0 {
		return
	}
	fmt.Fprintf(out, "questions (%d):\n", len(qs))
	for _, q := range qs {
		fmt.Fprintf(out, "  %s  %s  %s — holds up %s\n", q.ID, cmp.Or(q.Priority, "-"), q.Title, strings.Join(q.HoldsUp, ", "))
		if q.Note != "" {
			fmt.Fprintf(out, "    note: %s\n", q.Note)
		}
	}
}

func writeInboxSection(out *strings.Builder, sec inboxSection) {
	if sec.total == 0 {
		return
	}
	fmt.Fprintf(out, "%s (%d):\n", sec.heading, sec.total)
	shown := sec.items
	if sec.capN > 0 && len(shown) > sec.capN {
		shown = shown[:sec.capN]
	}
	for _, it := range shown {
		fmt.Fprintf(out, "  %s  %s  %s  %s  %s\n", it.ID, cmp.Or(it.Priority, "-"), cmp.Or(it.Status, "-"), it.Kind, it.Title)
		if it.Note != "" {
			fmt.Fprintf(out, "    note: %s\n", it.Note)
		}
	}
	if sec.capN > 0 && sec.total > len(shown) {
		fmt.Fprintf(out, "  ... and %d more (%s)\n", sec.total-len(shown), sec.moreCmd)
	}
}

func writeInboxRecent(out *strings.Builder, days int, recent []RecentItem) {
	if len(recent) == 0 {
		return
	}
	fmt.Fprintf(out, "recent (%dd, %d):\n", days, len(recent))
	shown := recent
	if len(shown) > inboxRecentCap {
		shown = shown[:inboxRecentCap]
	}
	for _, it := range shown {
		when := time.Unix(it.At, 0).UTC().Format("2006-01-02")
		fmt.Fprintf(out, "  %s  %s  %s  %s (%s %s)\n", it.ID, cmp.Or(it.Status, "-"), it.Kind, it.Title, it.Event, when)
	}
	if len(recent) > len(shown) {
		fmt.Fprintf(out, "  ... and %d more\n", len(recent)-len(shown))
	}
}
