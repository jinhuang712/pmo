package engine_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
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

// Two branches that two versions of pmo wrote change the last line of a doc each, and the merge keeps the newest.
func TestMergeDocKeepsTheNewestVersionThatWroteIt(t *testing.T) {
	stamp := func(text, v string) []byte { return []byte(text + "\n<!-- pmo-doc: " + v + " -->\n") }
	p := writeFiles(t, stamp("a\nb\nc\n", "0.1.10"), stamp("A\nb\nc\n", "0.1.12"), stamp("a\nb\nC\n", "0.1.11"))
	if err := engine.MergeDoc(p[0], p[1], p[2]); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Clean(p[1])); string(got) != string(stamp("A\nb\nC\n", "0.1.12")) {
		t.Errorf("merged %q", got)
	}
	q := writeFiles(t, []byte("a\nb\nc\n"), []byte("A\nb\nc\n"), stamp("a\nb\nC\n", "0.1.11"))
	if err := engine.MergeDoc(q[0], q[1], q[2]); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Clean(q[1])); string(got) != string(stamp("A\nb\nC\n", "0.1.11")) {
		t.Errorf("merged with a side that an older pmo wrote %q", got)
	}
}

func TestMergeAttrs(t *testing.T) {
	base := "*.pmo merge=pmo\n.gitattributes merge=pmo-attrs\n*.png binary\n# pmo: generated docs, do not edit this block\nFEATURES.md merge=pmo-doc\n# pmo: end\n"
	ours := "*.pmo merge=pmo\n.gitattributes merge=pmo-attrs\n*.png binary\n# pmo: generated docs, do not edit this block\nGOALS.md merge=pmo-doc\n# pmo: end\n"
	theirs := "*.pmo merge=pmo\n.gitattributes merge=pmo-attrs\n*.png binary\n*.svg binary\n# pmo: generated docs, do not edit this block\nFEATURES.md merge=pmo-doc\nROADMAP.md merge=pmo-doc\n# pmo: end\n"
	p := writeFiles(t, []byte(base), []byte(ours), []byte(theirs))
	clean, err := engine.MergeAttrs(p[0], p[1], p[2])
	if err != nil || !clean {
		t.Fatalf("clean=%v err=%v", clean, err)
	}
	want := "*.pmo merge=pmo\n.gitattributes merge=pmo-attrs\n*.png binary\n*.svg binary\n# pmo: generated docs, do not edit this block\nGOALS.md merge=pmo-doc\nROADMAP.md merge=pmo-doc\n# pmo: end\n"
	if got, _ := os.ReadFile(filepath.Clean(p[1])); string(got) != want {
		t.Errorf("merged .gitattributes:\n%s\nwant:\n%s", got, want)
	}
	// User lines that conflict outside the block report clean=false while still merging the block.
	q := writeFiles(t, []byte(base), []byte(strings.Replace(ours, "*.png binary", "*.png ours", 1)), []byte(strings.Replace(theirs, "*.png binary", "*.png theirs", 1)))
	clean, err = engine.MergeAttrs(q[0], q[1], q[2])
	if err != nil || clean {
		t.Fatalf("expected user-line conflict: clean=%v err=%v", clean, err)
	}
	gotConflict, _ := os.ReadFile(filepath.Clean(q[1]))
	if !strings.Contains(string(gotConflict), "<<<<<<<") || !strings.Contains(string(gotConflict), "GOALS.md merge=pmo-doc\nROADMAP.md merge=pmo-doc") {
		t.Errorf("conflicted merge result:\n%s", gotConflict)
	}
}
