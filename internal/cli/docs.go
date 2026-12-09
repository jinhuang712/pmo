package cli

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/history"
	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/render"
	"github.com/jinhuang712/pmo/internal/store"
	"github.com/jinhuang712/pmo/internal/views"
)

// dirMode is the mode of a folder that a doc needs.
const dirMode = 0o750

type docResult struct {
	File   string `json:"file"`
	Action string `json:"action"` // wrote, unchanged, removed, or, with --check, current, out-of-date, missing, stale
}

func (c *call) render() error {
	var check bool
	c.flags()
	c.fs.BoolVar(&check, "check", false, "write nothing; exit 4 when a doc is out of date")
	pos, err := c.parse()
	if err != nil {
		return err
	}
	if err := c.need(pos, 0, 0, "no arguments"); err != nil {
		return err
	}
	mode := syncWrite
	if check {
		mode = syncCheck
	}
	var results []docResult
	err = c.read(func(path string, x *index.Index) error {
		var err error
		results, err = c.syncDocs(path, x, nil, mode)
		return err
	})
	if err != nil {
		return err
	}
	return c.reportDocs(results, check)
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
func (c *call) syncDocs(storePath string, x *index.Index, prev []string, mode syncMode) ([]docResult, error) {
	dir := filepath.Dir(storePath)
	files, err := render.Render(x, c.p)
	if err != nil {
		return nil, err
	}
	var results []docResult
	for _, f := range files {
		res, err := c.settle(filepath.Join(dir, filepath.FromSlash(f.Name)), f, mode)
		if err != nil {
			return nil, err
		}
		results = append(results, res)
	}
	attrs, err := c.syncAttributes(dir, render.Names(files), mode)
	if err != nil {
		return nil, err
	}
	old, err := render.Unwritten(x, c.p)
	if err != nil {
		return nil, err
	}
	gone, err := c.removeStale(dir, slices.Concat(prev, old), attrs.docs, render.Names(files), mode)
	if err != nil {
		return nil, err
	}
	results = append(results, gone...)
	if attrs.result.Action != "" {
		results = append(results, attrs.result)
	}
	return results, nil
}

// attrsState is what syncAttributes found in .gitattributes.
type attrsState struct {
	docs   []string // the docs it named before
	result docResult
}

// syncAttributes keeps the block of .gitattributes that names the docs. It does
// nothing when there is no .gitattributes, since only git needs the block.
func (c *call) syncAttributes(dir string, names []string, mode syncMode) (attrsState, error) {
	path := filepath.Join(dir, ".gitattributes")
	old, err := os.ReadFile(filepath.Clean(path))
	if os.IsNotExist(err) {
		return attrsState{}, nil
	}
	if err != nil {
		return attrsState{}, fail("%v", err)
	}
	st := attrsState{docs: render.BlockDocs(old)}
	nu := render.ApplyBlock(old, names)
	switch {
	case bytes.Equal(old, nu):
		st.result = docResult{".gitattributes", unchangedOr(mode)}
	case mode == syncCheck:
		st.result = docResult{".gitattributes", "out-of-date"}
	default:
		if err := store.WriteAtomic(path, nu); err != nil {
			return st, fail("%v", err)
		}
		st.result = docResult{".gitattributes", "wrote"}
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
func (c *call) removeStale(dir string, prev, named, names []string, mode syncMode) ([]docResult, error) {
	var out []docResult
	keep := map[string]bool{}
	for _, n := range names {
		keep[n] = true
	}
	done := map[string]bool{}
	for _, n := range slices.Concat(prev, named) {
		if keep[n] || done[n] || !store.ValidPath(n) {
			continue
		}
		done[n] = true
		file := filepath.Join(dir, filepath.FromSlash(n))
		if !generated(file) {
			continue
		}
		if mode == syncCheck {
			out = append(out, docResult{n, "stale"})
			continue
		}
		if err := os.Remove(file); err != nil {
			return nil, fail("%v", err)
		}
		removeEmptyDirs(dir, filepath.Dir(file))
		out = append(out, docResult{n, "removed"})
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

// removeEmptyDirs removes a folder that has just been emptied, and the folders above it that it emptied in turn, up to root.
func removeEmptyDirs(root, dir string) {
	for dir != root && strings.HasPrefix(dir, root) {
		if os.Remove(dir) != nil {
			return
		}
		dir = filepath.Dir(dir)
	}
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
func (c *call) settle(path string, f render.File, mode syncMode) (docResult, error) {
	st, err := stateOf(path, f.Data)
	if err != nil {
		return docResult{}, fail("%v", err)
	}
	switch {
	case mode == syncCheck:
		return docResult{f.Name, map[docState]string{docMissing: "missing", docStale: "out-of-date", docCurrent: "current"}[st]}, nil
	case st == docCurrent:
		return docResult{f.Name, "unchanged"}, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), dirMode); err != nil {
		return docResult{}, fail("%v", err)
	}
	if err := store.WriteAtomic(path, f.Data); err != nil {
		return docResult{}, fail("%v", err)
	}
	return docResult{f.Name, "wrote"}, nil
}

func (c *call) reportDocs(results []docResult, check bool) error {
	stale := false
	for _, r := range results {
		stale = stale || r.Action == "out-of-date" || r.Action == "missing" || r.Action == "stale"
	}
	if err := c.printDocs(results, check); err != nil {
		return err
	}
	if stale {
		return reported()
	}
	return nil
}

func (c *call) printDocs(results []docResult, check bool) error {
	if c.json {
		return c.printJSON(results)
	}
	for _, r := range results {
		switch {
		case !check:
			c.printf("%s  %s\n", r.Action, r.File)
		case r.Action != "current":
			c.printf("%s  %s\n", r.File, r.Action)
		}
	}
	return nil
}

func (c *call) check() error {
	c.flags()
	pos, err := c.parse()
	if err != nil {
		return err
	}
	if err := c.need(pos, 0, 0, "no arguments"); err != nil {
		return err
	}
	var problems []index.Problem
	var reminders []views.Reminder
	err = c.read(func(path string, x *index.Index) error {
		if problems, err = x.Problems(); err != nil {
			return err
		}
		reminders, err = views.Reminders(x, c.p, filepath.Dir(path), func() map[string]*history.Times { return timesOf(path) })
		return err
	})
	if err != nil {
		return err
	}
	for _, r := range reminders {
		fmt.Fprintf(c.env.Stderr, "pmo: reminder: %s\n", r)
	}
	return c.reportProblems(problems)
}

// reportProblems prints the problems, and ends the command with the code that says there are some.
func (c *call) reportProblems(problems []index.Problem) error {
	if c.json {
		if err := c.printJSON(nonNil(problems)); err != nil {
			return err
		}
	} else {
		for _, p := range problems {
			c.printf("%s\n", p)
		}
	}
	if len(problems) > 0 {
		return reported()
	}
	return nil
}
