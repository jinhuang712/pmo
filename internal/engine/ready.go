package engine

import (
	"errors"
	"os/exec"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/history"
	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
	"github.com/jinhuang712/pmo/internal/views"
)

// Readiness is what stands between one item and its done status, and Gap is one such thing.
type (
	Readiness    = views.Readiness
	DeliveryItem = views.DeliveryItem
	Observation  = views.Observation
	Condition    = views.Condition
	Gap          = views.Gap
	EvalEvidence = views.EvalEvidence
	EvalObs      = views.EvalObs
)

func historySource(path string, preloaded map[string]*history.Times) views.HistorySource {
	return views.HistorySource{
		Times: func() map[string]*history.Times {
			if preloaded != nil {
				return preloaded
			}
			return timesOf(path)
		},
		Stores: func(commits []string) map[string]*store.Model {
			return history.StoresAt(gitAt(path), path, commits)
		},
		InGit: func() bool {
			return history.InGit(gitAt(path))
		},
		Ancestor: func(earlier, later string) (bool, bool) {
			err := gitAt(path)("merge-base", "--is-ancestor", earlier, later).Run()
			var exit *exec.ExitError
			return err == nil, err == nil || (errors.As(err, &exit) && exit.ExitCode() == 1)
		},
		Unmerged: func() bool {
			return unmerged(path)
		},
	}
}

// GapProof is the gap of an item that has no proof yet.
const GapProof = views.GapProof

// Ready says for each item what stands between it and its done status, in the order given and an item once, and
// what check reminds of about it. An item of a kind that has no status has no done status, and asking about it is a
// usage error.
func (e *Engine) Ready(refs []string) ([]Readiness, error) {
	return e.ready(refs, directScope)
}

// Delivery adds the transitive assessment without changing the direct verdict.
func (e *Engine) Delivery(refs []string) ([]Readiness, error) {
	return e.ready(refs, deliveryScope)
}

type readinessScope int

const (
	directScope readinessScope = iota
	deliveryScope
)

func (e *Engine) ready(refs []string, scope readinessScope) ([]Readiness, error) {
	var out []Readiness
	err := e.read(func(path string, x *index.Index) error {
		ids, err := e.readyIDs(x, refs)
		if err != nil {
			return err
		}
		src := views.MemoHistory(historySource(path, nil))
		all, err := e.remindersWith(path, x, src)
		if err != nil {
			return err
		}
		if scope == deliveryScope {
			out, err = views.DeliveryOf(x, e.p, ids, src, all)
		} else {
			out, err = views.ReadinessOf(x, e.p, ids, src)
		}
		if err != nil {
			return err
		}
		for i := range out {
			out[i].Reminders = remindersAbout(all, out[i].ID)
		}
		return err
	})
	return out, err
}

// remindersAbout gives the reminders that name an item, each in words with the other items it is about.
func remindersAbout(all []Reminder, id string) []string {
	var out []string
	for _, r := range all {
		if r.Files || !slices.Contains(r.IDs, id) {
			continue
		}
		if others := r.Others[id]; len(others) > 0 {
			out = append(out, r.Text+" ("+strings.Join(others, ", ")+")")
			continue
		}
		out = append(out, r.Text)
	}
	return out
}

// readyIDs resolves every reference before anything is asked, so that one that fails ends the run with no answer.
func (e *Engine) readyIDs(x *index.Index, refs []string) ([]string, error) {
	var ids []string
	seen := map[string]bool{}
	for _, ref := range refs {
		id, err := x.Resolve(ref)
		if err != nil {
			return nil, fail("%w", err)
		}
		row, _, err := x.Get(id)
		if err != nil {
			return nil, err
		}
		if k, ok := e.p.Kind(row.Kind); !ok || !k.Status {
			return nil, usageErr("%s is %s %s, which has no status to be ready for", id, preset.Article(row.Kind), row.Kind)
		}
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	return ids, nil
}
