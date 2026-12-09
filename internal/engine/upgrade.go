package engine

import (
	"path/filepath"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/store"
)

// Upgraded is what an upgrade did. From and To are versions of the format; they are equal when the store was
// already of the newest version and nothing changed. Steps counts the items whose place in the work of a
// checkpoint moved to the links that deliver them, Links the links that now hold one, and Dropped the items that
// had a step and that no link delivers, whose step had nowhere to go.
type Upgraded struct {
	From    int `json:"from"`
	To      int `json:"to"`
	Steps   int `json:"steps"`
	Links   int `json:"links"`
	Dropped int `json:"dropped"`
}

// Upgrade changes the store to the newest version of the format in one step: the step of each item moves to every
// link that delivers it, and nothing else changes. A store that git holds unmerged is refused, so that the merge
// is finished first and the upgrade is a change of its own; the merge driver could merge it, but a person who
// settles the conflicts by hand would read a file that changed under them.
func (e *Engine) Upgrade() (Upgraded, error) {
	path, err := e.storePath()
	if err != nil {
		return Upgraded{}, err
	}
	if unmerged(path) {
		return Upgraded{}, fail("%s is unmerged; finish the merge or the rebase first, then upgrade", store.FileName)
	}
	var out Upgraded
	s := &session{e: e}
	after, err := s.mutate(mutation{guard: unguarded, fn: func(m *store.Model, _ *index.Index) error {
		out = upgradeModel(m)
		return nil
	}})
	if err != nil {
		return Upgraded{}, err
	}
	after.Close()
	return out, nil
}

// upgradeModel makes the model of the newest version and counts what moved. Until the packed form is built, the
// store is then written as the text form of version 2; the packed form changes what is written here and nowhere else.
func upgradeModel(m *store.Model) Upgraded {
	out := Upgraded{From: m.Version, To: m.Version}
	had := 0
	for _, it := range m.Items {
		if it.Step != "" {
			had++
		}
	}
	if !m.Upgrade() {
		return out
	}
	out.To = m.Version
	r, moved := m.Resolver(), map[string]bool{}
	for _, it := range m.Items {
		for _, l := range it.Links {
			if it.LinkValue(l, store.StepKey) != "" {
				out.Links++
				moved[r.Current(l.Target)] = true
			}
		}
	}
	out.Steps, out.Dropped = len(moved), had-len(moved)
	return out
}

// unmerged reports whether git holds the store as unmerged.
func unmerged(path string) bool {
	out, err := gitCmd(filepath.Dir(path), "ls-files", "--unmerged", "--", filepath.Base(path)).Output()
	return err == nil && strings.TrimSpace(string(out)) != ""
}
