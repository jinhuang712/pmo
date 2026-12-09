package engine_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/jinhuang712/pmo/internal/engine"
)

// storeWith makes a store that holds one feature for each title, and gives its bytes.
func storeWith(t *testing.T, titles ...string) []byte {
	t.Helper()
	e, dir := newProject(t)
	for _, title := range titles {
		do[engine.Row](t, e, engine.Add{Kind: "feature", Title: title})
	}
	data, err := os.ReadFile(filepath.Clean(filepath.Join(dir, "project.pmo")))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// writeFiles writes base, ours and theirs into one folder, ours as project.pmo, and gives their paths.
func writeFiles(t *testing.T, contents ...[]byte) []string {
	t.Helper()
	dir := t.TempDir()
	var paths []string
	for i, c := range contents {
		p := filepath.Join(dir, []string{"base", "project.pmo", "theirs"}[i])
		if err := os.WriteFile(p, c, 0o600); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, p)
	}
	return paths
}

// Two sides that each added an item both keep it.
func TestMergeStoreKeepsBothSides(t *testing.T) {
	p := writeFiles(t, storeWith(t), storeWith(t, "Ours"), storeWith(t, "Theirs"))
	conflicts, err := engine.MergeStore(p[0], p[1], p[2])
	if err != nil || len(conflicts) != 0 {
		t.Fatalf("%v %v", conflicts, err)
	}
	rows, err := engine.New(engine.Options{Dir: filepath.Dir(p[1])}).List(engine.ListRequest{})
	if err != nil || len(rows) != 2 {
		t.Errorf("merged %v %v", rows, err)
	}
}

func TestMergeStoreRefusesWhatItCannotRead(t *testing.T) {
	p := writeFiles(t, []byte("not a store"), storeWith(t), storeWith(t))
	_, err := engine.MergeStore(p[0], p[1], p[2])
	if me, ok := errors.AsType[*engine.MergeError](err); !ok || me.Err == nil {
		t.Errorf("want a *engine.MergeError, got %T %v", err, err)
	}
}

func TestMergeDoc(t *testing.T) {
	p := writeFiles(t, []byte("a\nb\nc\n"), []byte("A\nb\nc\n"), []byte("a\nb\nC\n"))
	if err := engine.MergeDoc(p[0], p[1], p[2]); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Clean(p[1])); string(got) != "A\nb\nC\n" {
		t.Errorf("merged %q", got)
	}
	q := writeFiles(t, []byte("a\n"), []byte("b\n"), []byte("c\n"))
	if err := engine.MergeDoc(q[0], q[1], q[2]); err == nil {
		t.Error("both sides changed the same line, and the merge did not say so")
	}
	if got, _ := os.ReadFile(filepath.Clean(q[1])); string(got) != "b\n" {
		t.Errorf("ours changed: %q", got)
	}
}
