package engine_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/jinhuang712/pmo/internal/engine"
)

// newProject makes an empty project in a folder of its own, outside any git repository, and the engine that works on it.
func newProject(t *testing.T) (*engine.Engine, string) {
	t.Helper()
	dir := t.TempDir()
	e := engine.New(engine.Options{Dir: dir, WorkDir: dir})
	done, err := e.Init()
	if err != nil {
		t.Fatal(err)
	}
	if len(done) != 1 || done[0] != "created project.pmo" {
		t.Fatalf("init did %q", done)
	}
	return e, dir
}

// do makes one change and gives its result, of the type the change names.
func do[R any](t *testing.T, e *engine.Engine, ch engine.Change) R {
	t.Helper()
	a, err := e.Do(ch)
	if err != nil {
		t.Fatalf("%T: %v", ch, err)
	}
	r, ok := a.Results[0].(R)
	if !ok {
		t.Fatalf("%T gave a %T", ch, a.Results[0])
	}
	return r
}

func TestInitMakesTheStoreOnce(t *testing.T) {
	e, dir := newProject(t)
	if _, err := os.Stat(filepath.Join(dir, "project.pmo")); err != nil {
		t.Fatal(err)
	}
	done, err := e.Init()
	if err != nil || len(done) != 0 {
		t.Errorf("a second init did %q, %v", done, err)
	}
}

func TestNoStoreIsAnError(t *testing.T) {
	dir := t.TempDir()
	_, err := engine.New(engine.Options{Dir: dir}).List(engine.ListRequest{})
	if ee, ok := errors.AsType[*engine.Error](err); !ok || ee.Usage {
		t.Errorf("want an *engine.Error, got %T %v", err, err)
	}
}
