package engine_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/jinhuang712/pmo/internal/engine"
	"github.com/jinhuang712/pmo/internal/store"
)

// Keep the engine fixtures on the legacy text format. New projects use packed stores.
func newProject(t *testing.T) (*engine.Engine, string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, store.FileName), store.New().Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return engine.New(engine.Options{Dir: dir, WorkDir: dir}), dir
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

// A new store is of the newest version of the format, in the packed form, and a second init leaves it as it is.
func TestInitMakesTheStoreOnce(t *testing.T) {
	dir := t.TempDir()
	e := engine.New(engine.Options{Dir: dir, WorkDir: dir})
	done, err := e.Init()
	if err != nil || len(done) != 1 || done[0] != "created project.pmo" {
		t.Fatalf("init did %q, %v", done, err)
	}
	data, err := os.ReadFile(filepath.Clean(filepath.Join(dir, store.FileName)))
	if err != nil || !store.IsPacked(data) {
		t.Fatalf("expected a packed store, got error %v", err)
	}
	if done, err := e.Init(); err != nil || len(done) != 0 {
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
