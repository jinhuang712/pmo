package engine

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/views"
)

// resolveIn turns the value of --in into an ID, or "" when it is empty.
func resolveIn(x *index.Index, in string) (string, error) {
	if in == "" {
		return "", nil
	}
	id, err := x.Resolve(in)
	if err != nil {
		return "", fail("--in: %w", err)
	}
	return id, nil
}

// FindRequest says what to search for.
type FindRequest struct {
	Text  string
	Kinds []string
	Refs  *Refs
	// In keeps the descendants of this item.
	In string
	// Limit is the most hits to give; 0 is the default. Whole returns every hit.
	Limit int
	Whole bool
}

// Find searches titles, summaries and bodies.
func (e *Engine) Find(q FindRequest) ([]Hit, error) {
	hits, _, err := e.FindTotal(q)
	return hits, err
}

// FindTotal is Find, and also says how many items match in all, which is more than the hits when the limit cut them.
func (e *Engine) FindTotal(q FindRequest) ([]Hit, int, error) {
	if err := checkValues("kind", q.Kinds, e.p.KindNames()); err != nil {
		return nil, 0, err
	}
	var hits []Hit
	var total int
	err := e.read(func(_ string, x *index.Index) error {
		id, err := resolveIn(x, q.In)
		if err != nil {
			return err
		}
		if hits, total, err = views.Find(x, views.FindOpts{Text: q.Text, Kinds: q.Kinds, In: id, Limit: q.Limit, Whole: q.Whole, Refs: q.Refs}); err != nil {
			return err
		}
		rp, err := e.replacements(x)
		for i := range hits {
			if r, ok := rp[hits[i].ID]; ok {
				hits[i].Replaced = &r
			}
		}
		return err
	})
	return nonNil(hits), total, err
}

// Summary says where the project stands, or one module of it when in names one.
func (e *Engine) Summary(in string) (*Summary, error) {
	var s *Summary
	err := e.read(func(path string, x *index.Index) error {
		id, err := e.moduleIn(x, in)
		if err != nil {
			return err
		}
		dir := filepath.Dir(path)
		query := views.NewQuery(x, e.p, factSource(path))
		s, err = query.Summary(projectName(dir), id)
		if err != nil {
			return err
		}
		if err := e.countLists(x, query, s); err != nil {
			return err
		}
		if lag := storeLag(filepath.Dir(path), filepath.Base(path), x, e.p); lag.CommitsBehind > 0 || lag.WorkCommitsBehind > 0 {
			s.Store = &views.StoreState{
				CommitsBehind:     lag.CommitsBehind,
				LastUpdatedAt:     lag.LastUpdatedAt,
				WorkCommitsBehind: lag.WorkCommitsBehind,
				WorkUpdatedAt:     lag.WorkUpdatedAt,
			}
		}
		return nil
	})
	return s, err
}

// moduleIn resolves the value of --in, which must name a module, or be empty.
func (e *Engine) moduleIn(x *index.Index, in string) (string, error) {
	id, err := resolveIn(x, in)
	if err != nil || id == "" {
		return id, err
	}
	return id, e.requireModule(x, id)
}

// requireModule fails unless the item is a module.
func (e *Engine) requireModule(x *index.Index, id string) error {
	r, ok, err := x.Get(id)
	if err != nil || !ok {
		return fail("item %s vanished", id)
	}
	if k, _ := e.p.Kind(r.Kind); k.Role != preset.RoleModule {
		return fail("--in: %s is %s %s, and summary shows a module", id, preset.Article(r.Kind), r.Kind)
	}
	return nil
}

func hasOpenCheckpoint(x *index.Index, p *preset.Preset) bool {
	rows, err := x.List(index.Filter{Kinds: []string{p.CheckpointKind()}})
	if err != nil {
		return false
	}
	return slices.ContainsFunc(rows, func(r index.Row) bool { return !p.IsClosed(r.Status) })
}

// The stages of work that the attention line counts, as the preset names them.
const (
	stageHalted  = "halted"
	stageStarted = "building"
	stageClaimed = "claimed"
)

// summaryList is a list that a line of the summary names: its flags after pmo list, the request that reads it, how its
// rows count on the line, and where the line keeps its command. Each count is the rows of the list, so the number and
// the list never disagree.
type summaryList struct {
	flags string
	req   ListRequest
	count func(sc *views.Scope, rows []Row)
	name  func(sc *views.Scope, cmd string)
}

// nameAttention keeps the command of a list of the attention line.
func nameAttention(sc *views.Scope, cmd string) { sc.AttentionLists = append(sc.AttentionLists, cmd) }

// summaryLists are the lists of the attention line, in its order, then the list of the unplanned and that of the
// uncovered. The stops, halted and claimed, need a person whatever the kind of the item, a checkpoint or a group of
// features too, while the work that is building is schedulable work alone, since a group or a checkpoint builds
// through its work.
func (e *Engine) summaryLists() []summaryList {
	schedulable := KeyFilter{Name: "schedulable", Want: []string{"true"}}
	var evals []string
	for _, k := range e.p.Kinds {
		if k.Eval {
			evals = append(evals, k.Name)
		}
	}
	missed := e.p.Results[1:]
	return []summaryList{
		{
			"--status halted,claimed --by status --sort -status,stage_since,priority --select stage_since,note",
			ListRequest{Statuses: []string{stageHalted, stageClaimed}},
			countStages, nameAttention,
		},
		{
			"--status building --schedulable true --sort stage_since,priority --select stage_since,note",
			ListRequest{Statuses: []string{stageStarted}, Facts: []KeyFilter{schedulable}},
			countStages, nameAttention,
		},
		{
			strings.Join(evals, ",") + " --result " + strings.Join(missed, ","),
			ListRequest{Kinds: evals, Facts: []KeyFilter{{Name: "result", Want: missed}}},
			func(sc *views.Scope, rows []Row) { attention(sc).MissedEvals = len(rows) }, nameAttention,
		},
		{
			"--note :any --sort priority --select note",
			ListRequest{Facts: []KeyFilter{{Name: "note", Want: []string{FactAny}}}},
			func(sc *views.Scope, rows []Row) { attention(sc).Noted = len(rows) }, nameAttention,
		},
		{
			"--open --schedulable true --owner :none",
			ListRequest{Open: true, Facts: []KeyFilter{schedulable, {Name: "owner", Want: []string{FactNone}}}},
			func(sc *views.Scope, rows []Row) { sc.Unplanned = len(rows) },
			func(sc *views.Scope, cmd string) { sc.UnplannedList = cmd },
		},
		{
			"feature --class must-have --away false --evidence :none",
			ListRequest{Kinds: []string{"feature"}, Classes: []string{"must-have"}, Facts: []KeyFilter{{Name: "away", Want: []string{"false"}}, {Name: "evidence", Want: []string{FactNone}}}},
			func(sc *views.Scope, rows []Row) { sc.Uncovered = &views.UncoveredSummary{Features: len(rows)} },
			func(sc *views.Scope, cmd string) { sc.UncoveredList = cmd },
		},
		{
			"--status " + e.p.DoneStatus + " --direct-gaps :any",
			ListRequest{Statuses: []string{e.p.DoneStatus}, Facts: []KeyFilter{{Name: "direct_gaps", Want: []string{FactAny}}}},
			func(sc *views.Scope, rows []Row) { sc.VerifiedWithGaps = len(rows) },
			func(sc *views.Scope, cmd string) { sc.EvidenceList = cmd },
		},
	}
}

// countLists counts, for each line of the summary, what needs attention and the unplanned work by the lists that the
// line names: for the line of the project the whole project, and for the line of a module the module, which its
// commands name with --in. A part that counts nothing names no command.
func (e *Engine) countLists(x *index.Index, query *views.Query, s *Summary) error {
	lists := e.summaryLists()
	for i := range s.Scopes {
		if err := e.countScope(x, query, &s.Scopes[i], lists); err != nil {
			return err
		}
	}
	return nil
}

// countScope counts the lists of one line.
func (e *Engine) countScope(x *index.Index, query *views.Query, sc *views.Scope, lists []summaryList) error {
	sc.Attention, sc.AttentionLists, sc.Unplanned, sc.UnplannedList = nil, nil, 0, ""
	sc.Uncovered, sc.UncoveredList, sc.EvidenceList = nil, "", ""
	for _, l := range lists {
		l.req.In = sc.Module
		rows, err := e.list(x, l.req, query)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			continue
		}
		l.count(sc, rows)
		l.name(sc, "pmo list "+l.flags)
	}
	return nil
}

// attention gives the counts of what needs attention of a line, made when the first one counts.
func attention(sc *views.Scope) *views.AttentionSummary {
	if sc.Attention == nil {
		sc.Attention = &views.AttentionSummary{}
	}
	return sc.Attention
}

// countStages counts the items at each stage of a list of stops or of building work.
func countStages(sc *views.Scope, rows []Row) {
	a := attention(sc)
	for _, r := range rows {
		switch r.Status {
		case stageHalted:
			a.Halted++
		case stageStarted:
			a.Building++
		case stageClaimed:
			a.Claimed++
		}
	}
}
