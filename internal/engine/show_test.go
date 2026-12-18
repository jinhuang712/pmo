package engine

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jinhuang712/pmo/internal/store"
)

func TestShowItemsDatesUncommittedPackedBodyEdit(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		if out, err := gitCmd(dir, args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q")
	m := store.New()
	m.Pack()
	m.Put(&store.Item{ID: "work", Kind: "feature", Title: "Work", Status: "building", Body: "Committed body"})
	path := filepath.Join(dir, store.FileName)
	data, err := m.File()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	git("add", store.FileName)
	git("-c", "user.name=PMO test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false",
		"commit", "--date=2000-01-01T00:00:00Z", "-qm", "Record work")
	if err := store.Update(path, func(m *store.Model) error {
		m.Items["work"].Body = "Uncommitted body"
		return nil
	}, nil); err != nil {
		t.Fatal(err)
	}

	start := time.Now().Unix()
	e := New(Options{Dir: dir})
	items, err := e.ShowItems(ShowRequest{Refs: []string{"work"}})
	if err != nil || len(items) != 1 {
		t.Fatalf("ShowItems: %d items, %v", len(items), err)
	}
	it := items[0]
	if it.Body != "Uncommitted body" || it.Changed == nil || *it.Changed < start || *it.Changed > time.Now().Unix() ||
		it.ChangedAtFirst || !it.StageAtFirst {
		t.Fatalf("body %q, facts %+v", it.Body, it.Facts)
	}
}
