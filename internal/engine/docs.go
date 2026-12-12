package engine

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"

	"github.com/jinhuang712/pmo/internal/history"
	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/render"
	"github.com/jinhuang712/pmo/internal/store"
	"github.com/jinhuang712/pmo/internal/views"
)

// dirMode is the mode of a folder that a doc needs.
const dirMode = 0o750

// DocResult is what was done with one doc, or with --check, what was found.
type DocResult struct {
	File   string `json:"file"`
	Action string `json:"action"` // wrote, unchanged, removed, or, with --check, current, out-of-date, missing, stale
}

// syncMode says whether syncDocs writes the docs or only compares them.
type syncMode int

const (
	syncWrite syncMode = iota
	syncCheck
)

// syncDocs brings the docs on disk to what the store says: it writes each doc
// whose bytes would change, removes the docs that were written before and
// that no item makes any more, and keeps the block of .gitattributes. A file
// that pmo did not write is never removed. prev names the docs the change
// has just left behind; the block of .gitattributes names the older ones.
// The docs of the plan are not written, and the ones an older pmo wrote are removed with the rest.
func (e *Engine) syncDocs(storePath string, x *index.Index, prev []string, mode syncMode) ([]DocResult, error) {
	dir := filepath.Dir(storePath)
	files, err := render.Render(x, e.p)
	if err != nil {
		return nil, err
	}
	var results []DocResult
	for _, f := range files {
		if err := guardWrite(dir, f.Name); err != nil {
			return nil, err
		}
		res, err := e.settle(dir, f, mode)
		if err != nil {
			return nil, err
		}
		results = append(results, res)
	}
	attrs, err := e.syncAttributes(dir, render.Names(files), mode)
	if err != nil {
		return nil, err
	}
	old, err := render.Unwritten(x, e.p)
	if err != nil {
		return nil, err
	}
	gone, err := e.removeStale(dir, slices.Concat(prev, old), attrs.docs, render.Names(files), mode)
	if err != nil {
		return nil, err
	}
	results = append(results, gone...)
	if attrs.result.Action != "" {
		results = append(results, attrs.result)
	}
	return results, nil
}

// guardWrite refuses a path of the store that pmo must not write: one that leaves the folder of the store, by a part that is
// a link, or that is reserved, such as a path in .git. The store is data that comes with a clone, so a path in it, and
// a link next to it, are no more to be trusted than any other file of a stranger.
func guardWrite(dir, name string) error {
	if err := store.Contained(dir, name); err != nil {
		return fail("refused: %v", err)
	}
	return nil
}

// writeFailure is the failure of a write or a remove under the folder of the store: a part of the path that is a link out of the
// folder is refused, as guardWrite refuses it before, and any other failure is a failure as it is.
func writeFailure(err error) error {
	if le, ok := errors.AsType[*store.LinkError](err); ok {
		return fail("refused: %v", le)
	}
	return fail("%w", err)
}

// attrsState is what syncAttributes found in .gitattributes.
type attrsState struct {
	docs   []string // the docs it named before
	result DocResult
}

// syncAttributes keeps the block of .gitattributes that names the docs. It does
// nothing when there is no .gitattributes, since only git needs the block.
func (e *Engine) syncAttributes(dir string, names []string, mode syncMode) (attrsState, error) {
	path := filepath.Join(dir, ".gitattributes")
	old, err := os.ReadFile(filepath.Clean(path))
	if os.IsNotExist(err) {
		return attrsState{}, nil
	}
	if err != nil {
		return attrsState{}, fail("%w", err)
	}
	st := attrsState{docs: render.BlockDocs(old)}
	nu := render.ApplyBlock(old, names)
	switch {
	case bytes.Equal(old, nu):
		st.result = DocResult{".gitattributes", unchangedOr(mode)}
	case mode == syncCheck:
		st.result = DocResult{".gitattributes", "out-of-date"}
	default:
		if err := store.WriteIn(dir, ".gitattributes", nu); err != nil {
			return st, writeFailure(err)
		}
		st.result = DocResult{".gitattributes", "wrote"}
	}
	return st, nil
}

func unchangedOr(mode syncMode) string {
	if mode == syncCheck {
		return "current"
	}
	return "unchanged"
}

// removeStale removes the docs that were written and that no item makes any more.
func (e *Engine) removeStale(dir string, prev, named, names []string, mode syncMode) ([]DocResult, error) {
	var out []DocResult
	keep := map[string]bool{}
	for _, n := range names {
		keep[n] = true
	}
	done := map[string]bool{}
	for _, n := range slices.Concat(prev, named) {
		if keep[n] || done[n] || store.Contained(dir, n) != nil {
			continue
		}
		done[n] = true
		file := filepath.Join(dir, filepath.FromSlash(n))
		if !generated(file) {
			continue
		}
		if mode == syncCheck {
			out = append(out, DocResult{n, "stale"})
			continue
		}
		if err := store.RemoveIn(dir, n); err != nil {
			return nil, writeFailure(err)
		}
		store.RemoveEmptyDirsIn(dir, filepath.ToSlash(filepath.Dir(n)))
		out = append(out, DocResult{n, "removed"})
	}
	return out, nil
}

// headSize is how much of a file is read to tell whether pmo wrote it: the comment of a generated doc stands
// at its start, or after its front matter.
const headSize = 64 * 1024

// generated reports whether a file exists and starts with the comment of a generated doc.
func generated(file string) bool {
	f, err := os.Open(filepath.Clean(file))
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	head := make([]byte, headSize)
	n, _ := io.ReadFull(f, head)
	return render.IsGenerated(head[:n])
}

// docState is how a doc on disk compares with the one pmo would write.
type docState int

const (
	docMissing docState = iota
	docStale
	docCurrent
)

func stateOf(path string, data []byte) (docState, error) {
	old, err := os.ReadFile(filepath.Clean(path))
	switch {
	case os.IsNotExist(err):
		return docMissing, nil
	case err != nil:
		return docMissing, err
	case bytes.Equal(old, data):
		return docCurrent, nil
	}
	return docStale, nil
}

// settle writes a doc, or with check compares it, and says what it found.
func (e *Engine) settle(dir string, f render.File, mode syncMode) (DocResult, error) {
	st, err := stateOf(filepath.Join(dir, filepath.FromSlash(f.Name)), f.Data)
	if err != nil {
		return DocResult{}, fail("%w", err)
	}
	switch {
	case mode == syncCheck:
		return DocResult{f.Name, map[docState]string{docMissing: "missing", docStale: "out-of-date", docCurrent: "current"}[st]}, nil
	case st == docCurrent:
		return DocResult{f.Name, "unchanged"}, nil
	}
	if err := store.WriteIn(dir, f.Name, f.Data); err != nil {
		return DocResult{}, writeFailure(err)
	}
	return DocResult{f.Name, "wrote"}, nil
}

// Render writes every doc of the project that is not as the store says, removes the docs that no item makes any
// more, and keeps the block of .gitattributes. It says what it did with each.
func (e *Engine) Render() ([]DocResult, error) { return e.sync(syncWrite) }

// CheckDocs writes nothing, and says for each doc whether it is current, out of date, missing or stale.
func (e *Engine) CheckDocs() ([]DocResult, error) { return e.sync(syncCheck) }

func (e *Engine) sync(mode syncMode) ([]DocResult, error) {
	var results []DocResult
	err := e.read(func(path string, x *index.Index) error {
		var err error
		results, err = e.syncDocs(path, x, nil, mode)
		return err
	})
	return results, err
}

// Checked is what a check found: the rules the store breaks, and what the project should do soon.
type Checked struct {
	Problems  []Problem
	Reminders []Reminder
}

// Check lists the problems in the store and the reminders. It first reads the whole file: every checksum and every
// fingerprint of a packed store, which a question does not need.
func (e *Engine) Check() (Checked, error) {
	var out Checked
	path, err := e.storePath()
	if err != nil {
		return out, err
	}
	if err := store.Verify(path); err != nil {
		return out, fail("%w", err)
	}
	err = e.read(func(path string, x *index.Index) error {
		var err error
		if out.Problems, err = x.Problems(); err != nil {
			return err
		}
		out.Reminders, err = views.Reminders(x, e.p, filepath.Dir(path), func() map[string]*history.Times { return timesOf(path) })
		out.Reminders = append(out.Reminders, e.conflictReminders()...)
		return err
	})
	out.Problems = nonNil(out.Problems)
	return out, err
}
