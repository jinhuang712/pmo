package engine

import (
	"path/filepath"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/store"
)

// The way out of the packed form and back: the text form of a store, which a person can read, diff and repair, and
// a text put back as the content of the store.

// Text gives the text form of a store file: of the store when file is "", and otherwise of the file, which git names
// when it shows a diff. A file in text form is given as it is, so a diff of a text store is the diff it always was,
// also when the file has merge markers. A packed file is given as the text of version 2.
func (e *Engine) Text(file string) ([]byte, error) {
	path := file
	var data []byte
	var err error
	if path == "" {
		path, err = e.storePath()
		if err != nil {
			return nil, err
		}
		data, err = store.ReadCapped(path)
	} else {
		if !filepath.IsAbs(path) {
			path = filepath.Join(e.workDir(), path)
		}
		data, err = StoreFileLimit.ReadFile(path, path)
	}
	if err != nil {
		return nil, err
	}
	if !store.IsPacked(data) {
		return data, nil
	}
	m, err := store.Parse(data)
	if err != nil {
		return nil, fail("%s: %w", path, err)
	}
	return m.Bytes(), nil
}

// Replaced is what a replace did: how many items it added, changed and removed, and whether the settings changed.
type Replaced struct {
	File     string `json:"file"`
	Added    int    `json:"added"`
	Changed  int    `json:"changed"`
	Removed  int    `json:"removed"`
	Settings bool   `json:"settings"`
	// Form is the form the store is written in, which is the one it had.
	Form string `json:"form"`
}

// Replace puts the content of a store file in place of the content of the store: its items and its settings. The
// file is in text form, of either version, or packed. The store keeps its form, and its version unless the file is
// newer: a text of version 1 put into a store of version 2 is upgraded on the way, as pmo upgrade does. A packed
// store is written on the file it was read from, so a text that differs in a few items changes only those. The change
// is checked against the rules of the preset like any other.
func (e *Engine) Replace(file string) (Replaced, error) {
	out := Replaced{File: file}
	path := file
	if !filepath.IsAbs(path) {
		path = filepath.Join(e.workDir(), path)
	}
	data, err := StoreFileLimit.ReadFile(path, file)
	if err != nil {
		return out, err
	}
	in, err := store.Parse(data)
	if err != nil {
		return out, fail("%s: %w", file, err)
	}
	s := &session{e: e}
	after, err := s.mutate(mutation{fn: func(m *store.Model, _ *index.Index) error {
		out.Added, out.Changed, out.Removed, out.Settings = replaceContent(m, in)
		out.Form = m.Form.String()
		return nil
	}})
	if err != nil {
		return out, err
	}
	after.Close()
	return out, nil
}

// replaceContent gives m the items and the settings of in, at the newer version of the two, and counts what changed.
func replaceContent(m, in *store.Model) (added, changed, removed int, settings bool) {
	if in.Version < m.Version {
		in.Upgrade()
	}
	if m.Version < in.Version {
		m.Upgrade()
	}
	for id, it := range in.Items {
		old := m.Items[id]
		switch {
		case old == nil:
			added++
		case store.ItemText(old, m.Version) != store.ItemText(it, m.Version):
			changed++
		}
	}
	for id := range m.Items {
		if in.Items[id] == nil {
			removed++
		}
	}
	settings = !store.SameSettings(m, in)
	m.Items, m.Settings = in.Items, in.Settings
	return added, changed, removed, settings
}
