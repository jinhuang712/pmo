package views

import (
	"fmt"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// Summary is where the project stands: one part for each module, and one for the items under none.
type Summary struct {
	Scopes []Scope `json:"scopes"`
}

// Scope is one module, or the items under no module.
type Scope struct {
	// Name is the title of the module, or the name of the project folder.
	Name   string `json:"name"`
	Module string `json:"module,omitempty"` // the ID of the module
	// Checkpoint is the first checkpoint that is not closed, and State says what there is when it is none.
	Checkpoint *CheckpointState `json:"checkpoint,omitempty"`
	State      string           `json:"state"` // "open", "none open" or "none"
	Kinds      []KindCounts     `json:"kinds"`
	Open       []OpenItem       `json:"open"`
}

// CheckpointState is a checkpoint and how far its delivery is.
type CheckpointState struct {
	ID        string `json:"id"`
	Number    string `json:"number"`
	Mark      string `json:"mark"`
	Title     string `json:"title"`
	Delivered int    `json:"delivered"`
	Done      int    `json:"done"`
}

// KindCounts is how many items of a kind are at each status.
type KindCounts struct {
	Kind   string        `json:"kind"`
	Counts []StatusCount `json:"counts"`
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
	s := &summarizer{p: p, byID: map[string]index.Row{}, delivers: map[string][]string{}}
	for _, r := range rows {
		s.byID[r.ID] = r
	}
	for _, l := range links {
		if l.Type == p.DeliveryLink {
			s.delivers[l.Src] = append(s.delivers[l.Src], l.Dst)
		}
	}
	return s, nil
}

func (s *Summary) add(sc *Scope) {
	if sc != nil {
		s.Scopes = append(s.Scopes, *sc)
	}
}

type summarizer struct {
	p        *preset.Preset
	byID     map[string]index.Row
	delivers map[string][]string
}

// scope summarizes the items of one module, or the items under none; it is nil when there are none.
func (s *summarizer) scope(name, module string, all []index.Row) *Scope {
	var rows []index.Row
	for _, r := range all {
		if r.Module == module && r.ID != module && !s.isModule(r) {
			rows = append(rows, r)
		}
	}
	if len(rows) == 0 {
		return nil
	}
	sc := &Scope{Name: name, Module: module, Kinds: []KindCounts{}, Open: []OpenItem{}}
	sc.State, sc.Checkpoint = s.checkpoint(rows)
	for _, k := range s.p.Kinds {
		if counts := s.counts(k, rows); len(counts) > 0 {
			sc.Kinds = append(sc.Kinds, KindCounts{Kind: k.Name, Counts: counts})
		}
	}
	sc.Open = s.openItems(rows)
	return sc
}

func (s *summarizer) isModule(r index.Row) bool {
	k, ok := s.p.Kind(r.Kind)
	return ok && k.Role == preset.RoleModule
}

// checkpoint finds the current checkpoint: the first one in order that is not closed.
func (s *summarizer) checkpoint(rows []index.Row) (string, *CheckpointState) {
	state := "none"
	for _, r := range rows {
		if r.Kind != s.p.MilestoneKind() {
			continue
		}
		state = "none open"
		if !s.p.IsClosed(r.Status) {
			return "open", s.progress(r)
		}
	}
	return state, nil
}

// progress says how many of the items that a checkpoint delivers have been proven.
func (s *summarizer) progress(r index.Row) *CheckpointState {
	cp := &CheckpointState{ID: r.ID, Number: r.NumberOrMark(), Mark: s.p.Mark(r.Status), Title: r.Title}
	seen := map[string]bool{}
	for _, dst := range s.delivers[r.ID] {
		t, ok := s.byID[dst]
		if !ok || seen[dst] {
			continue
		}
		seen[dst] = true
		cp.Delivered++
		if t.Status == s.p.DoneStatus {
			cp.Done++
		}
	}
	return cp
}

// counts says how many items of a kind are at each status, in the order of the pipeline.
func (s *summarizer) counts(k preset.Kind, rows []index.Row) []StatusCount {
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
	return out.String()
}

func (sc Scope) writeText(out *strings.Builder, p *preset.Preset) {
	if sc.Module != "" {
		fmt.Fprintf(out, "%s [%s]\n", sc.Name, sc.Module)
	} else {
		fmt.Fprintf(out, "%s\n", sc.Name)
	}
	switch {
	case sc.Checkpoint != nil:
		c := sc.Checkpoint
		fmt.Fprintf(out, "  checkpoint: %s %s %s [%s] — %d of %d delivered items verified\n", c.Mark, c.Number, c.Title, c.ID, c.Done, c.Delivered)
	case sc.State == "none open":
		out.WriteString("  checkpoint: none open\n")
	default:
		out.WriteString("  checkpoint: no checkpoints\n")
	}
	for _, k := range sc.Kinds {
		parts := make([]string, len(k.Counts))
		for i, c := range k.Counts {
			parts[i] = fmt.Sprintf("%d %s", c.Count, c.Status)
		}
		fmt.Fprintf(out, "  %s: %s\n", k.Kind, strings.Join(parts, " · "))
	}
	if len(sc.Open) > 0 {
		fmt.Fprintf(out, "  open %s:\n", strings.Join(p.Priorities[:min(2, len(p.Priorities))], "/"))
		for _, it := range sc.Open {
			fmt.Fprintf(out, "    %s  %s  %s  %s\n", it.ID, it.Priority, it.Status, it.Title)
		}
	}
}
