package cli

import (
	"bytes"
	"os"
	"path/filepath"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/render"
	"github.com/jinhuang712/pmo/internal/store"
)

type docResult struct {
	File   string `json:"file"`
	Action string `json:"action"` // wrote, unchanged, or, with --check, current, out-of-date, missing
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
	var results []docResult
	err = c.read(func(path string, x *index.Index) error {
		files, err := render.Render(x, c.p)
		if err != nil {
			return err
		}
		for _, f := range files {
			res, err := c.settle(filepath.Join(filepath.Dir(path), f.Name), f, check)
			if err != nil {
				return err
			}
			results = append(results, res)
		}
		return nil
	})
	if err != nil {
		return err
	}
	return c.reportDocs(results, check)
}

// writeDocs writes the docs of the preset next to the store, as render does,
// and leaves a doc alone whose bytes would not change.
func (c *call) writeDocs(storePath string, x *index.Index) error {
	files, err := render.Render(x, c.p)
	if err != nil {
		return err
	}
	for _, f := range files {
		if _, err := c.settle(filepath.Join(filepath.Dir(storePath), f.Name), f, false); err != nil {
			return err
		}
	}
	return nil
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
func (c *call) settle(path string, f render.File, check bool) (docResult, error) {
	st, err := stateOf(path, f.Data)
	if err != nil {
		return docResult{}, fail("%v", err)
	}
	switch {
	case check:
		return docResult{f.Name, map[docState]string{docMissing: "missing", docStale: "out-of-date", docCurrent: "current"}[st]}, nil
	case st == docCurrent:
		return docResult{f.Name, "unchanged"}, nil
	}
	if err := store.WriteAtomic(path, f.Data); err != nil {
		return docResult{}, fail("%v", err)
	}
	return docResult{f.Name, "wrote"}, nil
}

func (c *call) reportDocs(results []docResult, check bool) error {
	stale := false
	for _, r := range results {
		stale = stale || r.Action == "out-of-date" || r.Action == "missing"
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
	err = c.read(func(_ string, x *index.Index) error {
		problems, err = x.Problems()
		return err
	})
	if err != nil {
		return err
	}
	if c.json {
		err = c.printJSON(nonNil(problems))
	} else {
		for _, p := range problems {
			c.printf("%s\n", p)
		}
	}
	if err != nil {
		return err
	}
	if len(problems) > 0 {
		return reported()
	}
	return nil
}
