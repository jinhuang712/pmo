package engine

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/store"
)

// Upgraded is what an upgrade did. From and To are versions of the format, and FromForm and ToForm the forms of
// the file, "text" or "packed"; they are all equal when the store was packed already and nothing changed. Steps
// counts the items whose place in the work of a checkpoint moved to the links that deliver them, Links the links
// that now hold one, and Dropped the items that had a step and that no link delivers, whose step had nowhere to go.
// Before and After are the sizes of the file in bytes. In git, the upgrade then sets git up for the packed store as
// pmo init does, and Git says what that did.
type Upgraded struct {
	From     int    `json:"from"`
	To       int    `json:"to"`
	FromForm string `json:"from_form"`
	ToForm   string `json:"to_form"`
	Steps    int    `json:"steps"`
	Links    int    `json:"links"`
	Dropped  int    `json:"dropped"`
	Before   int64  `json:"before"`
	After    int64  `json:"after"`
	// Git says what was set up in git for the packed store, as pmo init says it.
	Git []string `json:"git"`
}

// Upgrade changes the store to the newest version of the format, in the packed form, in one step: the step of each
// item moves to every link that delivers it, and nothing else changes. A store that git holds unmerged is refused, so that the merge
// is finished first and the upgrade is a change of its own; the merge driver could merge it, but a person who
// settles the conflicts by hand would read a file that changed under them.
func (e *Engine) Upgrade() (Upgraded, error) {
	path, err := e.storePath()
	if err != nil {
		return Upgraded{}, err
	}
	if unmerged(path) {
		return Upgraded{}, failBecause(ErrUnmerged, "%s is unmerged; finish the merge or the rebase first, then upgrade", store.FileName)
	}
	var out Upgraded
	s := &session{e: e}
	after, err := s.mutate(mutation{guard: unguarded, fn: func(m *store.Model, _ *index.Index) error {
		out = upgradeModel(m)
		out.Before = fileSize(path)
		return nil
	}})
	if err != nil {
		return Upgraded{}, err
	}
	after.Close()
	out.After = fileSize(path)
	out.Git = []string{}
	if dir := filepath.Dir(path); inGitRepo(dir) {
		done, err := e.wireGit(dir)
		if err != nil {
			return out, err
		}
		out.Git = append(out.Git, done...)
	}
	return out, nil
}

// StoreForm is the format of a store: where it is, the version of its format, and its form, "text" or "packed". A
// store that does not read, such as one of a newer format, has Error in place of them, which says why.
type StoreForm struct {
	Path   string `json:"path"`
	Format int    `json:"format,omitempty"`
	Form   string `json:"form,omitempty"`
	Error  string `json:"error,omitempty"`
}

// StoreForm reads the format of the store, and is false when there is no store.
func (e *Engine) StoreForm() (StoreForm, bool) {
	path, err := e.storePath()
	if err != nil {
		return StoreForm{}, false
	}
	m, err := store.Load(path)
	if err != nil {
		return StoreForm{Path: path, Error: strings.TrimPrefix(err.Error(), path+": ")}, true
	}
	return StoreForm{Path: path, Format: m.Version, Form: m.Form.String()}, true
}

// fileSize is the size of a file in bytes, or 0 when it cannot be read.
func fileSize(path string) int64 {
	st, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return st.Size()
}

// upgradeModel makes the model of the newest version in the packed form, and counts what moved. A store that is
// packed already is left as it is.
func upgradeModel(m *store.Model) Upgraded {
	out := Upgraded{From: m.Version, FromForm: m.Form.String()}
	if m.Version < store.FormatVersion {
		out.Steps, out.Links, out.Dropped = liftSteps(m)
	}
	if m.Form != store.PackedForm {
		m.Pack()
	}
	out.To, out.ToForm = m.Version, m.Form.String()
	return out
}

// liftSteps changes a model of version 1 to version 2, and counts the items whose step moved, the links that now
// hold one, and the items whose step was dropped.
func liftSteps(m *store.Model) (steps, links, dropped int) {
	had := 0
	for _, it := range m.Items {
		if it.Step != "" {
			had++
		}
	}
	m.Upgrade()
	r, moved := m.Resolver(), map[string]bool{}
	for _, it := range m.Items {
		for _, l := range it.Links {
			if it.LinkValue(l, store.StepKey) != "" {
				links++
				moved[r.Current(l.Target)] = true
			}
		}
	}
	return len(moved), links, had - len(moved)
}

// unmerged reports whether git holds the store as unmerged.
func unmerged(path string) bool {
	out, err := gitCmd(filepath.Dir(path), "ls-files", "--unmerged", "--", filepath.Base(path)).Output()
	return err == nil && strings.TrimSpace(string(out)) != ""
}
