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
	// In keeps the descendants of this item.
	In string
	// Limit is the most hits to give; 0 is the default.
	Limit int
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
		if hits, total, err = views.Find(x, views.FindOpts{Text: q.Text, Kinds: q.Kinds, In: id, Limit: q.Limit}); err != nil {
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

// BoardRequest says what a board shows.
type BoardRequest struct {
	Kinds []string
	// In keeps the descendants of this item.
	In string
	// By splits each block by one of ByFields.
	By string
	// All also shows the statuses that an item is done with.
	All bool
}

// Board gives the items by stage.
func (e *Engine) Board(q BoardRequest) (*Board, error) {
	if err := checkValues("kind", q.Kinds, e.p.KindNames()); err != nil {
		return nil, err
	}
	if q.By != "" && !slices.Contains(views.ByFields, q.By) {
		return nil, usageErr("--by takes one of: %s", strings.Join(views.ByFields, ", "))
	}
	var b *Board
	err := e.read(func(_ string, x *index.Index) error {
		in, err := resolveIn(x, q.In)
		if err != nil {
			return err
		}
		b, err = views.MakeBoard(x, e.p, views.BoardOpts{Kinds: q.Kinds, In: in, By: q.By, All: q.All})
		return err
	})
	return b, err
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
		s, err = views.MakeSummary(x, e.p, projectName(dir), folderOf(dir), id)
		if err != nil {
			return err
		}
		if err := e.countLists(x, path, s); err != nil {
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
		return fail("--in: %s is a %s, and summary shows a module", id, r.Kind)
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

// summaryList is a list that a line of the summary names: its flags after pmo list, the request that reads it, and
// how its rows count on the line. Each count is the rows of the list, so the number and the list never disagree.
type summaryList struct {
	flags string
	req   ListRequest
	count func(sc *views.Scope, rows []Row)
}

// summaryLists are the lists of the attention line, in its order, and the list of the unplanned last.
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
		{"--status halted,building,claimed --schedulable true --by status --sort stage_since,priority --select stage_since,note",
			ListRequest{Statuses: []string{stageHalted, stageStarted, stageClaimed}, Facts: []KeyFilter{schedulable}}, countStages},
		{strings.Join(evals, ",") + " --result " + strings.Join(missed, ","),
			ListRequest{Kinds: evals, Facts: []KeyFilter{{Name: "result", Want: missed}}},
			func(sc *views.Scope, rows []Row) { attention(sc).MissedEvals = len(rows) }},
		{"--note :any --sort priority --select note", ListRequest{Facts: []KeyFilter{{Name: "note", Want: []string{FactAny}}}},
			func(sc *views.Scope, rows []Row) { attention(sc).Noted = len(rows) }},
		{"--open --schedulable true --owner :none", ListRequest{Open: true, Facts: []KeyFilter{schedulable, {Name: "owner", Want: []string{FactNone}}}},
			func(sc *views.Scope, rows []Row) { sc.Unplanned = len(rows) }},
	}
}

// countLists counts, for each line of the summary, what needs attention and the unplanned work by the lists that the
// line names: for the line of the project the whole project, and for the line of a module the module, which its
// commands name with --in. A part that counts nothing names no command.
func (e *Engine) countLists(x *index.Index, path string, s *Summary) error {
	lists := e.summaryLists()
	for i := range s.Scopes {
		if err := e.countScope(x, path, &s.Scopes[i], lists); err != nil {
			return err
		}
	}
	return nil
}

// countScope counts the lists of one line; the last of the lists is that of the unplanned.
func (e *Engine) countScope(x *index.Index, path string, sc *views.Scope, lists []summaryList) error {
	sc.Attention, sc.AttentionLists, sc.Unplanned, sc.UnplannedList = nil, nil, 0, ""
	for j, l := range lists {
		l.req.In = sc.Module
		rows, err := e.list(x, l.req, path)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			continue
		}
		l.count(sc, rows)
		if cmd := "pmo list " + l.flags; j == len(lists)-1 {
			sc.UnplannedList = cmd
		} else {
			sc.AttentionLists = append(sc.AttentionLists, cmd)
		}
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

// countStages counts the work at each stage of the stage list.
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
