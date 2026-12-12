package store_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/jinhuang712/pmo/internal/store"
)

func wantOnlyCanary(t *testing.T, out string) {
	t.Helper()
	entries, err := os.ReadDir(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "canary.md" {
		t.Errorf("the folder outside holds %v, want canary.md alone", entries)
	}
	if got, _ := os.ReadFile(filepath.Clean(filepath.Join(out, "canary.md"))); string(got) != "mine" {
		t.Errorf("the file outside changed: %q", got)
	}
}

// The path was looked at and was fine, and a link is put in its place before the write. The write itself refuses it.
func TestAWriteThroughALinkSwappedInAfterTheCheckIsRefusedByTheWrite(t *testing.T) {
	repo, out := outside(t)
	if err := os.WriteFile(filepath.Join(out, "canary.md"), []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, "docs"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := store.Contained(repo, "docs/NOTES.md"); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(repo, "docs")); err != nil {
		t.Fatal(err)
	}
	link(t, out, filepath.Join(repo, "docs"))

	err := store.WriteIn(repo, "docs/NOTES.md", []byte("x"))
	if _, ok := errors.AsType[*store.LinkError](err); !ok {
		t.Fatalf("write through a link out: %v", err)
	}
	if _, ok := errors.AsType[*store.LinkError](store.WriteIn(repo, "docs/new/deep.md", []byte("x"))); !ok {
		t.Error("a folder made through a link out was not refused")
	}
	if _, ok := errors.AsType[*store.LinkError](store.RemoveIn(repo, "docs/canary.md")); !ok {
		t.Error("a remove through a link out was not refused")
	}
	wantOnlyCanary(t, out)
}

func TestAWriteThroughAFinalLinkOutAndAnAbsoluteLinkIsRefused(t *testing.T) {
	repo, out := outside(t)
	if err := os.WriteFile(filepath.Join(out, "canary.md"), []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	link(t, out, filepath.Join(repo, "abs"))
	if _, ok := errors.AsType[*store.LinkError](store.WriteIn(repo, "abs/x.md", []byte("x"))); !ok {
		t.Error("an absolute link out was followed")
	}
	wantOnlyCanary(t, out)
}

func TestAWriteMakesItsFoldersAndFollowsALinkThatStaysInside(t *testing.T) {
	repo, _ := outside(t)
	link(t, "inner", filepath.Join(repo, "alias"))
	for _, rel := range []string{"new/dir/doc.md", "alias/a.md"} {
		if err := store.WriteIn(repo, rel, []byte("hi")); err != nil {
			t.Fatalf("%s: %v", rel, err)
		}
	}
	if got, _ := os.ReadFile(filepath.Clean(filepath.Join(repo, "inner", "a.md"))); string(got) != "hi" {
		t.Errorf("the write through the inner link: %q", got)
	}
	if err := store.RemoveIn(repo, "new/dir/doc.md"); err != nil {
		t.Fatal(err)
	}
	store.RemoveEmptyDirsIn(repo, "new/dir")
	if _, err := os.Stat(filepath.Join(repo, "new")); !os.IsNotExist(err) {
		t.Errorf("the emptied folders stay: %v", err)
	}
	if _, err := os.Stat(repo); err != nil {
		t.Errorf("the root went with them: %v", err)
	}
}
