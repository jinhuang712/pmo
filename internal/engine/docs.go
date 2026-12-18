package engine

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"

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
	Action string `json:"action"` // wrote, unchanged, removed, left, hand-written, or, with --check, current, out-of-date, missing, stale, left, hand-written
	// By is the version of pmo that wrote a doc that is left: a newer one than this. For a doc written again for the
	// version alone, it is the older one that wrote it.
	By string `json:"by,omitempty"`
	// ForVersion says that a doc was written again only because this pmo writes it otherwise than the older one that
	// wrote it: the change of the store, if any, does not touch its text.
	ForVersion bool `json:"for_version,omitempty"`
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
// that pmo did not write is never removed. before holds the docs as the store
// made them before the change, and is nil when there is no change, as in render;
// the block of .gitattributes names the older ones.
// The docs of the plan are not written, and the ones an older pmo wrote are removed with the rest.
// allow is the file that import has just read, which its doc takes the place of: the one hand-written file pmo writes over.
func (e *Engine) syncDocs(storePath string, x *index.Index, before []render.File, mode syncMode, allow string) ([]DocResult, error) {
	dir := filepath.Dir(storePath)
	files, on, err := e.docsOnDisk(dir, x)
	if err != nil {
		return nil, err
	}
	if d, ok := on[allow]; ok {
		d.handWritten = false
		on[allow] = d
	}
	if by := newestWriter(on); newerThan(by, e.version) {
		return leftDocs(files, on, by, mode), nil
	}
	var results []DocResult
	for _, f := range files {
		res, err := e.settle(dir, f, on[f.Name], mode)
		if err != nil {
			return nil, err
		}
		results = append(results, e.markForVersion(res, f, on[f.Name], before))
	}
	attrs, err := e.syncAttributes(dir, render.Names(files), mode)
	if err != nil {
		return nil, err
	}
	old, err := render.Unwritten(x, e.p)
	if err != nil {
		return nil, err
	}
	gone, err := e.removeStale(dir, slices.Concat(render.Names(before), old), attrs.docs, render.Names(files), mode)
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
	if err := docPathError(dir, name); err != nil {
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

// syncAttributes keeps the block of .gitattributes that names the docs.
// The block is optional, and opening a named pipe could block the write.
func (e *Engine) syncAttributes(dir string, names []string, mode syncMode) (attrsState, error) {
	path := filepath.Join(dir, ".gitattributes")
	if specialFile(path) {
		return attrsState{}, nil
	}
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
		st.result = DocResult{File: ".gitattributes", Action: unchangedOr(mode)}
	case mode == syncCheck:
		st.result = DocResult{File: ".gitattributes", Action: "out-of-date"}
	default:
		if err := store.WriteIn(dir, ".gitattributes", nu); err != nil {
			return st, writeFailure(err)
		}
		st.result = DocResult{File: ".gitattributes", Action: "wrote"}
	}
	return st, nil
}

func unchangedOr(mode syncMode) string {
	if mode == syncCheck {
		return "current"
	}
	return "unchanged"
}

// specialFile reports a device, pipe, or socket that opening as a regular file
// could block. Directories are left for the existing read error to handle.
func specialFile(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.Mode().IsRegular() && !st.IsDir()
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
		res, err := cleanUp(dir, n, names, mode)
		if err != nil {
			return nil, err
		}
		out = append(out, res...)
	}
	return out, nil
}

// cleanUp deals with one doc that pmo wrote before and writes no more: a file that pmo did not write is left, one that
// is a doc written now under another spelling is renamed, and any other is removed, or reported stale by a check.
func cleanUp(dir, old string, names []string, mode syncMode) ([]DocResult, error) {
	if !generated(filepath.Join(dir, filepath.FromSlash(old))) {
		return nil, nil
	}
	if same := sameFileAs(dir, old, names); same != "" {
		return respell(dir, old, same, mode)
	}
	if mode == syncCheck {
		return []DocResult{{File: old, Action: "stale"}}, nil
	}
	if err := store.RemoveIn(dir, old); err != nil {
		return nil, writeFailure(err)
	}
	store.RemoveEmptyDirsIn(dir, filepath.ToSlash(filepath.Dir(old)))
	return []DocResult{{File: old, Action: "removed"}}, nil
}

// sameFileAs finds the doc that pmo writes now which is the same file on disk as the path of a doc it wrote before,
// as manual.md and MANUAL.md are on a filesystem that ignores case. Such a file is the doc, under its old spelling, and
// removing it would remove the doc.
func sameFileAs(dir, old string, names []string) string {
	was, err := os.Stat(filepath.Join(dir, filepath.FromSlash(old)))
	if err != nil {
		return ""
	}
	for _, n := range names {
		if now, err := os.Stat(filepath.Join(dir, filepath.FromSlash(n))); err == nil && os.SameFile(was, now) {
			return n
		}
	}
	return ""
}

// respell gives a doc on disk the spelling its path has now, when only the case of a letter changed: the file is kept.
// A check reports it as out of date, since the file on disk is still spelled the old way.
func respell(dir, old, now string, mode syncMode) ([]DocResult, error) {
	if mode == syncCheck {
		return []DocResult{{File: now, Action: "out-of-date"}}, nil
	}
	if err := store.RenameIn(dir, old, now); err != nil {
		return nil, writeFailure(err)
	}
	return []DocResult{{File: now, Action: "renamed"}}, nil
}

// generated reports whether a file exists and starts with the comment of a generated doc.
func generated(file string) bool {
	// Opening a named pipe can block before the first read.
	if st, err := os.Stat(file); err != nil || !st.Mode().IsRegular() {
		return false
	}
	f, err := os.Open(filepath.Clean(file))
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	return render.IsGeneratedReader(f)
}

// onDisk is a doc as it lies on disk: its text without the version line, and the version that wrote it.
type onDisk struct {
	text    []byte
	by      string
	missing bool
	// handWritten says that the file at the path of the doc does not start with the comment of a generated doc: a
	// person put it there, and it may hold the only copy of their text, so pmo leaves it.
	handWritten bool
}

// docsOnDisk pairs the intended outputs with the files they would replace.
func (e *Engine) docsOnDisk(dir string, x *index.Index) ([]render.File, map[string]onDisk, error) {
	files, err := render.Render(x, e.p)
	if err != nil {
		return nil, nil, err
	}
	on, err := readDocs(dir, files)
	return files, on, err
}

// readDocs reads the docs that pmo would write, as they lie on disk.
func readDocs(dir string, files []render.File) (map[string]onDisk, error) {
	out := make(map[string]onDisk, len(files))
	for _, f := range files {
		if err := guardWrite(dir, f.Name); err != nil {
			return nil, err
		}
		path := filepath.Join(dir, filepath.FromSlash(f.Name))
		if specialFile(path) {
			out[f.Name] = onDisk{handWritten: true}
			continue
		}
		old, err := os.ReadFile(filepath.Clean(path))
		switch {
		case os.IsNotExist(err):
			out[f.Name] = onDisk{missing: true}
		case err != nil:
			return nil, fail("%w", err)
		default:
			text, by := unstampDoc(old)
			out[f.Name] = onDisk{text: text, by: by, handWritten: !render.IsGenerated(old)}
		}
	}
	return out, nil
}

// newestWriter is the latest version of pmo that wrote one of the docs, or "".
func newestWriter(docs map[string]onDisk) string {
	newest := ""
	for _, d := range docs {
		if newest == "" || newerThan(d.by, newest) {
			newest = d.by
		}
	}
	return newest
}

// leftDocs is what a pmo older than the one that wrote the docs does: it writes and removes nothing, and says which
// docs it would have changed. Its own way of writing them is older, and it would put back what the newer one took out.
func leftDocs(files []render.File, docs map[string]onDisk, by string, mode syncMode) []DocResult {
	out := make([]DocResult, 0, len(files))
	for _, f := range files {
		if d := docs[f.Name]; !d.missing && bytes.Equal(d.text, f.Data) {
			out = append(out, DocResult{File: f.Name, Action: unchangedOr(mode)})
			continue
		}
		out = append(out, DocResult{File: f.Name, Action: "left", By: by})
	}
	return out
}

// settle writes a doc, or with check compares it, and says what it found. A doc whose text is as pmo would write it
// is left as it is, with the version that wrote it, so that a new release writes no doc for its version alone.
func (e *Engine) settle(dir string, f render.File, d onDisk, mode syncMode) (DocResult, error) {
	current := !d.missing && bytes.Equal(d.text, f.Data)
	switch {
	case d.handWritten:
		return DocResult{File: f.Name, Action: "hand-written"}, nil
	case mode == syncCheck && d.missing:
		return DocResult{File: f.Name, Action: "missing"}, nil
	case mode == syncCheck && current:
		return DocResult{File: f.Name, Action: "current"}, nil
	case mode == syncCheck:
		return DocResult{File: f.Name, Action: "out-of-date"}, nil
	case current:
		return DocResult{File: f.Name, Action: "unchanged"}, nil
	}
	if err := store.WriteIn(dir, f.Name, stampDoc(f.Data, e.version)); err != nil {
		return DocResult{}, writeFailure(err)
	}
	return DocResult{File: f.Name, Action: "wrote"}, nil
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
		results, err = e.syncDocs(path, x, nil, mode, "")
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
		out.Reminders, err = e.reminders(path, x)
		return err
	})
	out.Problems = nonNil(out.Problems)
	return out, err
}

// reminders lists everything that check reminds of: what the items hold, the conflicts git left, and the docs that
// are behind.
func (e *Engine) reminders(path string, x *index.Index) ([]Reminder, error) {
	return e.remindersWith(path, x, historySource(path, nil))
}

func (e *Engine) remindersWith(path string, x *index.Index, src views.HistorySource) ([]Reminder, error) {
	dir := filepath.Dir(path)
	out, err := views.Reminders(x, e.p, folderOf(dir), src)
	if err != nil {
		return nil, err
	}
	out = append(out, e.conflictReminders()...)
	return append(out, e.staleDocReminders(path, x)...), nil
}

// staleDocReminders reminds of the written docs that are not as the store would write them, which a merge, a
// checkout or a new pmo leaves behind. It is a reminder and no problem, as `render --check` is the gate that fails on
// it: the store itself is sound, and the next command that writes the docs makes them current again.
// A doc that cannot be compared, such as one whose path leaves the repository, is a problem of its item, which
// the check lists already, so it is not said twice.
func (e *Engine) staleDocReminders(path string, x *index.Index) []Reminder {
	results, err := e.syncDocs(path, x, nil, syncCheck, "")
	if err != nil {
		return nil
	}
	var behind, forVersion, kept []string
	for _, r := range results {
		switch {
		case r.Action == "current" || r.Action == "left": // a doc that a newer pmo wrote is not behind
		case r.Action == "hand-written":
			kept = append(kept, r.File)
		case r.ForVersion:
			forVersion = append(forVersion, r.File)
		default:
			behind = append(behind, r.File)
		}
	}
	var out []Reminder
	if len(forVersion) > 0 {
		// After an upgrade the first write would carry these into unrelated work, so they are best written alone.
		text := "an older pmo wrote a doc that this one writes otherwise: run `pmo render` alone and commit the docs on their own, apart from other work"
		out = append(out, Reminder{Text: text, IDs: forVersion, Files: true})
	}
	if len(behind) > 0 {
		out = append(out, Reminder{Text: "a written doc is out of date until `pmo render` writes it again", IDs: behind, Files: true})
	}
	if len(kept) > 0 {
		text := "a file that pmo did not write lies where a doc goes, and pmo leaves it: move it away and bring what it says into items"
		out = append(out, Reminder{Text: text, IDs: kept, Files: true})
	}
	return out
}
