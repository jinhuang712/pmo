package engine_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jinhuang712/pmo/internal/engine"
)

// A change writes the docs again, and Render and CheckDocs keep them as the store says.
func TestDocsFollowTheStore(t *testing.T) {
	e, dir := newProject(t)
	do[engine.Row](t, e, engine.Add{Kind: "doc", Title: "Guide", Path: "GUIDE.md", Body: "How to start."})
	guide := filepath.Join(dir, "GUIDE.md")
	data, err := os.ReadFile(filepath.Clean(guide))
	if err != nil || !strings.Contains(string(data), "How to start.") {
		t.Fatalf("the change did not write the doc: %q %v", data, err)
	}
	if err := os.Remove(guide); err != nil {
		t.Fatal(err)
	}
	found, err := e.CheckDocs()
	if err != nil || !hasResult(found, "GUIDE.md", "missing") {
		t.Errorf("check %v %v", found, err)
	}
	if _, err := os.Stat(guide); err == nil {
		t.Error("a check wrote the doc")
	}
	done, err := e.Render()
	if err != nil || !hasResult(done, "GUIDE.md", "wrote") {
		t.Errorf("render %v %v", done, err)
	}
	checked, err := e.Check()
	if err != nil || len(checked.Problems) != 0 {
		t.Errorf("problems %v %v", checked.Problems, err)
	}
}

func hasResult(results []engine.DocResult, file, action string) bool {
	for _, r := range results {
		if r.File == file && r.Action == action {
			return true
		}
	}
	return false
}

// A file that pmo did not write is never written over.
func TestAHandWrittenFileIsKept(t *testing.T) {
	e, dir := newProject(t)
	if err := os.WriteFile(filepath.Join(dir, "NOTES.md"), []byte("mine\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Do(engine.Add{Kind: "doc", Title: "Notes", Path: "NOTES.md"}); err == nil {
		t.Fatal("a doc took the place of a file pmo did not write")
	}
}

// The page is written where it is asked for, and the one next to the store is kept up with the store.
func TestThePageFollowsTheStore(t *testing.T) {
	e, dir := newProject(t)
	file, err := e.WritePage("")
	if err != nil || file != filepath.Join(dir, engine.PageName) {
		t.Fatalf("%s %v", file, err)
	}
	before, _ := os.ReadFile(filepath.Clean(file))
	do[engine.Row](t, e, engine.Add{Kind: "feature", Title: "New work"})
	e.KeepPage()
	after, _ := os.ReadFile(filepath.Clean(file))
	if string(before) == string(after) || !strings.Contains(string(after), "New work") {
		t.Error("the page was not written again")
	}
	other, err := e.WritePage("out/page.html")
	if err != nil || other != filepath.Join(dir, "out", "page.html") {
		t.Errorf("%s %v", other, err)
	}
}
