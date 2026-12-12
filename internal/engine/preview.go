package engine

import (
	"path/filepath"
	"slices"

	"github.com/jinhuang712/pmo/internal/store"
)

// Preview collects what a previewing engine (Options.Preview) found that a real run would write or remove. The
// engine that holds it writes nothing: it makes every check of a real run, and the files are only named here.
type Preview struct {
	store string
	files []string
}

// Files names, in the order that a real run touches them and without repeats, the store when its bytes would
// change, then each doc, attached file or other file that would be written or removed, as paths from the folder
// of the store.
func (p *Preview) Files() []string {
	var out []string
	if p.store != "" {
		out = append(out, p.store)
	}
	for _, f := range p.files {
		if !slices.Contains(out, f) {
			out = append(out, f)
		}
	}
	return out
}

// settled turns what a comparison of the docs found into what a write would have done, and notes each file that
// a write would have touched.
func (p *Preview) settled(results []DocResult) []DocResult {
	if p == nil {
		return results
	}
	out := make([]DocResult, len(results))
	for i, r := range results {
		switch r.Action {
		case "missing", "out-of-date":
			r.Action = "wrote"
			p.files = append(p.files, r.File)
		case "stale":
			r.Action = "removed"
			p.files = append(p.files, r.File)
		case "current":
			r.Action = "unchanged"
		}
		out[i] = r
	}
	return out
}

// syncModeOf is the mode that the docs are brought to the store in: a previewing engine only compares them.
func (e *Engine) syncModeOf() syncMode {
	if e.preview != nil {
		return syncCheck
	}
	return syncWrite
}

// updateStore changes the store as store.Update does, or for a previewing engine only tries the change and notes
// the store when its bytes would change.
func (e *Engine) updateStore(path string, fn, saved func(m *store.Model) error) error {
	if e.preview == nil {
		return store.Update(path, fn, saved)
	}
	changed, err := store.Trial(path, fn, saved)
	if changed && err == nil {
		e.preview.store = filepath.Base(path)
	}
	return err
}
