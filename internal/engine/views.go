package engine

import (
	"path/filepath"
	"slices"
	"strings"
	"time"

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

// Sequence lists every checkpoint of the project in one order, as views.Sequence says.
func (e *Engine) Sequence() ([]Stop, error) {
	var out []Stop
	err := e.read(func(path string, x *index.Index) error {
		var err error
		out, err = views.Sequence(x, e.p, projectName(filepath.Dir(path)))
		return err
	})
	return out, err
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

// Matrix gives the open features by class and effort, of the descendants of in when it is given.
func (e *Engine) Matrix(in string) (*Matrix, error) {
	var m *Matrix
	err := e.read(func(_ string, x *index.Index) error {
		id, err := resolveIn(x, in)
		if err != nil {
			return err
		}
		m, err = views.MakeMatrix(x, e.p, id)
		return err
	})
	return m, err
}

// TagInventoryRequest configures the tag inventory and drift audit query.
type TagInventoryRequest struct {
	Kinds     []string
	In        string
	Open      bool
	AuditOnly bool
}

// Tags returns the project's tag counts by kind alongside drift and overlap audit signals.
func (e *Engine) Tags(q TagInventoryRequest) (*TagInventory, error) {
	if err := checkValues("kind", q.Kinds, e.p.KindNames()); err != nil {
		return nil, err
	}
	var inv *TagInventory
	err := e.read(func(_ string, x *index.Index) error {
		in, err := resolveIn(x, q.In)
		if err != nil {
			return err
		}
		inv, err = views.MakeTagInventory(x, e.p, views.TagOpts{
			Kinds:     q.Kinds,
			In:        in,
			Open:      q.Open,
			AuditOnly: q.AuditOnly,
		})
		return err
	})
	return inv, err
}

// InboxRequest configures the conversational attention inbox query.
type InboxRequest struct {
	In         string
	Since      time.Duration
	SinceLabel string
}

// Inbox collects activity gradients, questions, active building/claimed items, noted items, unplanned work, and recent changes.
func (e *Engine) Inbox(q InboxRequest) (*Inbox, error) {
	var out *Inbox
	err := e.read(func(path string, x *index.Index) error {
		id, err := e.moduleIn(x, q.In)
		if err != nil {
			return err
		}
		out, err = views.MakeInbox(x, e.p, views.InboxOpts{
			ModuleID:   id,
			Now:        time.Now(),
			Since:      q.Since,
			SinceLabel: q.SinceLabel,
			Times:      timesOf(path),
		})
		return err
	})
	return out, err
}
