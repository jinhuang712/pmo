package engine_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jinhuang712/pmo/internal/engine"
)

func TestImportMakesADocOfAFile(t *testing.T) {
	e, dir := newProject(t)
	text := "Before.\n\n# Notes\n\nBody.\n\n## Part one\none\n# Another top\ntwo\n"
	if err := os.WriteFile(filepath.Join(dir, "NOTES.md"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	done, err := e.Import(engine.Import{File: "NOTES.md"})
	if err != nil {
		t.Fatal(err)
	}
	if done.ID != "notes" || done.Sections != 2 || done.Path != "NOTES.md" || len(done.Notes) != 1 {
		t.Errorf("%+v", done)
	}
	if lead, err := e.Show("notes-lead"); err != nil || lead.Body != "Before." {
		t.Errorf("lead %+v %v", lead, err)
	}
	if _, err := e.Import(engine.Import{File: "NOTES.md", ID: "again"}); err == nil {
		t.Error("imported a doc that pmo wrote")
	}
}
