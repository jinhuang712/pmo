package engine

import (
	"errors"
	"os/exec"
	"path/filepath"
	"slices"

	"github.com/jinhuang712/pmo/internal/history"
	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/store"
	"github.com/jinhuang712/pmo/internal/views"
)

// FieldItem is the field of a change that adds or removes an item: To is its ID when it was added, From when removed.
const FieldItem = history.FieldItem

// The fields of a change that name another item by its ID.
const (
	FieldID         = history.FieldID
	FieldParent     = history.FieldParent
	FieldLink       = history.FieldLink
	FieldMerge      = history.FieldMerge
	FieldLinkResult = history.FieldLinkResult
	FieldPlan       = history.FieldPlan
)

// The list fields of a change that adds or removes a tag, scope or standing kind.
const (
	FieldTag   = history.FieldTag
	FieldScope = history.FieldScope
	FieldOn    = history.FieldOn
)

// HistoryLine is one change of an item, as `pmo history` prints it.
type HistoryLine struct {
	Date   string `json:"date"`   // the day of the commit, YYYY-MM-DD, or "now" for what is not committed
	Commit string `json:"commit"` // the short name of the commit, or "" for what is not committed
	Change string `json:"change"`
	Field  string `json:"field"`
	From   string `json:"from"`
	To     string `json:"to"`
	Link   string `json:"link,omitempty"`
}

// History gives the changes of one item, newest first, as git and the working tree tell them.
func (e *Engine) History(ref string) ([]HistoryLine, error) {
	var path, id string
	var resolveErr error
	err := e.read(func(p string, x *index.Index) error {
		path = p
		id, resolveErr = x.Resolve(ref)
		return nil
	})
	if err != nil {
		return nil, err
	}
	if resolveErr != nil {
		id = ref
	}
	// The bodies are read too, since a change of a body is a change.
	m, err := store.Load(path)
	if err != nil {
		return nil, fail("%w", err)
	}
	events, err := history.ItemHistory(gitAt(path), path, m, id, e.p.DeliveryLink)
	if err != nil {
		return nil, gitFailure(path, err)
	}
	if len(events) == 0 && resolveErr != nil {
		return nil, fail("%w", resolveErr)
	}
	out := make([]HistoryLine, len(events))
	for i, ev := range events {
		out[i] = historyLine(ev)
	}
	return out, nil
}

func historyLine(ev history.Event) HistoryLine {
	l := HistoryLine{Date: "now", Change: ev.Words(), Field: ev.Field, From: ev.From, To: ev.To, Link: ev.Link}
	if ev.Commit != "" {
		l.Date = views.Day(ev.At)
		l.Commit = shortCommit(ev.Commit)
	}
	return l
}

// shortCommitLen is how much of the name of a commit is printed.
const shortCommitLen = 7

func shortCommit(sha string) string {
	if len(sha) > shortCommitLen {
		return sha[:shortCommitLen]
	}
	return sha
}

func gitAt(path string) history.Git {
	dir := filepath.Dir(path)
	return func(args ...string) *exec.Cmd { return gitCmd(dir, args...) }
}

// gitFailure says in words why git could not answer.
func gitFailure(path string, err error) error {
	var unknown *history.UnknownRef
	switch {
	case errors.Is(err, history.ErrNoGit):
		return fail("%s is not in a git repository, and git keeps the history of the store", filepath.Dir(path))
	case errors.As(err, &unknown):
		return fail("%s", unknown.Error())
	}
	return failBecause(err, "git could not read the history of the store: %v", err)
}

// DiffLine is one line of `pmo diff`: an item that was added or removed, or one change of an item in both.
type DiffLine struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Title  string `json:"title"`
	Change string `json:"change"`
	Field  string `json:"field"`
	From   string `json:"from"`
	To     string `json:"to"`
	Link   string `json:"link,omitempty"`
}

// Diff compares the store as the commit from left it (default HEAD) with the store as the commit to left it,
// or with the working tree when to is "". The items come in the tree order of the later store, and those that
// were removed after them.
func (e *Engine) Diff(from *string, to string) ([]DiffLine, error) {
	path, err := e.storePath()
	if err != nil {
		return nil, err
	}
	a, b, err := e.diffSides(path, from, to)
	if err != nil {
		return nil, err
	}
	pair := history.NewPair(a, b, e.p.DeliveryLink)
	out := []DiffLine{}
	for _, id := range treeOrder(b, e) {
		out = append(out, diffLines(pair.Item(id), b.Items[id])...)
	}
	for _, id := range treeOrder(a, e) {
		if pair.Removed(id) {
			out = append(out, diffLines(pair.Item(id), a.Items[id])...)
		}
	}
	return out, nil
}

// diffSides reads the two stores to compare.
func (e *Engine) diffSides(path string, from *string, to string) (*store.Model, *store.Model, error) {
	git := gitAt(path)
	var a *store.Model
	var err error
	if from == nil {
		a, err = history.StoreAtHead(git, path)
	} else {
		a, err = history.StoreAt(git, path, *from)
	}
	if err != nil {
		return nil, nil, gitFailure(path, err)
	}
	if to != "" {
		b, err := history.StoreAt(git, path, to)
		if err != nil {
			return nil, nil, gitFailure(path, err)
		}
		return a, b, nil
	}
	b, err := store.Load(path)
	if err != nil {
		return nil, nil, fail("%w", err)
	}
	return a, b, nil
}

func diffLines(changes []history.Change, it *store.Item) []DiffLine {
	out := make([]DiffLine, len(changes))
	for i, c := range changes {
		out[i] = DiffLine{
			ID: c.ID, Kind: it.Kind, Title: it.Title, Change: c.Words(),
			Field: c.Field, From: c.From, To: c.To, Link: c.Link,
		}
	}
	return out
}

// treeOrder lists the IDs of the items of a store in tree order, and after them, by ID, any that the tree does not reach.
func treeOrder(m *store.Model, e *Engine) []string {
	ids := make([]string, 0, len(m.Items))
	seen := make(map[string]bool, len(m.Items))
	for _, r := range e.rowsOf(m) {
		ids, seen[r.ID] = append(ids, r.ID), true
	}
	var rest []string
	for id := range m.Items {
		if !seen[id] {
			rest = append(rest, id)
		}
	}
	slices.Sort(rest)
	return append(ids, rest...)
}

// rowsOf lays out the items of a store in tree order. A store that cannot be laid out has no rows, and treeOrder
// then lists its items by ID.
func (e *Engine) rowsOf(m *store.Model) []index.Row {
	x, err := index.Build(m, e.p)
	if err != nil {
		return nil
	}
	rows, err := x.List(index.Filter{})
	if err != nil {
		return nil
	}
	return rows
}
