// Package engine is the only way to read or change a project. It finds, locks, loads and saves the store,
// builds the index, makes every change with its rules, answers every question, writes the docs and the
// page, runs the checks, sets up a clone and holds the merge drivers of git.
//
// It takes plain values and gives plain values back. It reads no flags, prints nothing and knows no
// command: what a person must be told is part of what it returns, and the caller says it.
package engine

import (
	"errors"
	"fmt"
	"os"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
)

// Options say where the engine works.
type Options struct {
	// Dir is where the search for project.pmo starts.
	Dir string
	// WorkDir is the folder that a relative file name is taken from. It is the current folder when empty.
	WorkDir string
	// Preview, when it is not nil, makes the engine a previewing one: every change is made in memory, checked as
	// a real change is, and written nowhere. Preview then holds the files that a real run would write or remove.
	Preview *Preview
	// Version is the version of pmo that runs. It is written at the end of each doc it writes, and a pmo finds by it
	// that a newer one wrote the docs.
	Version string
	// Links, when it is not nil, is told what each write did to the links of the bodies, for a command whose result
	// has no room of its own for it.
	Links *Links
}

// Links is what a write did to the links of the bodies: the links it wrote again so that they reach what they
// reached before, and the links it broke.
type Links struct {
	Kept   []KeptLink
	Broken []BrokenLink
	// Lost are the links whose heading the run removed while another heading took its anchor.
	Lost []BrokenLink
}

// Engine works on the project whose store is found from Options.Dir. It finds the store again for each
// request, so one engine may serve many.
type Engine struct {
	p    *preset.Preset
	dir  string
	work string
	// preview is not nil for an engine that writes nothing.
	preview *Preview
	version string
	links   *Links
}

// New makes an engine. It touches no file.
func New(o Options) *Engine {
	return &Engine{p: preset.V1, dir: o.Dir, work: o.WorkDir, preview: o.Preview, version: o.Version, links: o.Links}
}

// Error is a failure that the engine explains in words. A Usage error says that the request itself is wrong,
// and not the store.
type Error struct {
	Usage bool
	Msg   string
	// Cause is the error that this one says in words, so that a caller can still tell what kind of failure it was.
	Cause error
}

func (e *Error) Error() string { return e.Msg }

func (e *Error) Unwrap() error { return e.Cause }

// ErrUnmerged is what a failure wraps when git holds the store as unmerged and the command cannot work on it.
var ErrUnmerged = errors.New("the store is unmerged")

// fail makes a failure from a format. A %w in the format keeps the error that it wraps as the cause.
func fail(format string, args ...any) error {
	wrapped := fmt.Errorf(format, args...)
	return &Error{Msg: wrapped.Error(), Cause: errors.Unwrap(wrapped)}
}

// failBecause is fail for a failure that has a cause the format does not show.
func failBecause(cause error, format string, args ...any) error {
	return &Error{Msg: fmt.Sprintf(format, args...), Cause: cause}
}

func usageErr(format string, args ...any) error {
	return &Error{Usage: true, Msg: fmt.Sprintf(format, args...)}
}

// workDir is the folder that relative file names are taken from.
func (e *Engine) workDir() string {
	if e.work != "" {
		return e.work
	}
	wd, err := os.Getwd()
	if err != nil {
		return "."
	}
	return wd
}

// startDir is where the search for the store starts.
func (e *Engine) startDir() string {
	if e.dir != "" {
		return e.dir
	}
	return e.workDir()
}

// storePath finds project.pmo.
func (e *Engine) storePath() (string, error) {
	p, err := store.Find(e.startDir())
	if err != nil {
		return "", fail("%w", err)
	}
	return p, nil
}

// read loads the store and the index and calls fn.
func (e *Engine) read(fn func(path string, x *index.Index) error) error {
	path, err := e.storePath()
	if err != nil {
		return err
	}
	m, err := store.LoadForReading(path)
	if err != nil {
		return fail("%w", err)
	}
	x, err := index.Build(m, e.p)
	if err != nil {
		return err
	}
	defer x.Close()
	return fn(path, x)
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
