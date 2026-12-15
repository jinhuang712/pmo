package engine_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jinhuang712/pmo/internal/engine"
	"github.com/jinhuang712/pmo/internal/history"
	"github.com/jinhuang712/pmo/internal/store"
)

func TestMovesAndStoresAtCommits(t *testing.T) {
	for _, form := range []string{"text", "packed"} {
		t.Run(form, func(t *testing.T) {
			testMovesAndStoresForm(t, form)
		})
	}
}

func testMovesAndStoresForm(t *testing.T, form string) {
	t.Helper()
	dir := t.TempDir()
	sub := filepath.Join(dir, " a store")
	if err := os.Mkdir(sub, 0o750); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) *exec.Cmd {
		return engine.GitCmd(sub, append([]string{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
	}
	gitIn(t, dir, "init", "-q", "--template=", dir)
	gitIn(t, sub, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", "before the store")
	noStore := strings.TrimSpace(gitIn(t, sub, "rev-parse", "HEAD"))

	path := filepath.Join(sub, "project.pmo")
	m, err := store.Parse([]byte("pmo 1\n\n== feature\nkind: feature\n\ntitle: Feature\n\nstatus: agreed\n\n---\nThe agreed method.\n"))
	if err != nil {
		t.Fatal(err)
	}
	repo := featureHistoryRepo{t: t, sub: sub, path: path, m: m, form: form}
	first := repo.commit("agreed", "@1000000000 +0000")
	now := time.Unix(1000000200, 0)
	firstMoves := []history.Move{{Status: "agreed", At: 1000000000, Commit: first, Step: 1}}
	if ts := history.Read(git, path, m, now)["feature"]; ts == nil || !slices.Equal(ts.Moves, firstMoves) {
		t.Fatalf("first read: %+v", ts)
	}
	second := repo.commit("building", "@1000000100 +0000")
	m.Items["feature"].Status = "claimed"
	want := append(slices.Clone(firstMoves), history.Move{Status: "building", At: 1000000100, Commit: second, Step: 2}, history.Move{Status: "claimed", At: now.Unix(), Step: 3})
	for range 2 {
		if ts := history.Read(git, path, m, now)["feature"]; ts == nil || !slices.Equal(ts.Moves, want) {
			t.Fatalf("moves: %+v, want %+v", ts, want)
		}
	}
	assertHistorySnapshots(t, git, path, map[string]string{first: "agreed", second: "building"}, []string{first, "", noStore, "no-such-commit", second, first})
}

type featureHistoryRepo struct {
	t               *testing.T
	sub, path, form string
	m               *store.Model
}

func (r featureHistoryRepo) commit(status, date string) string {
	r.t.Helper()
	r.m.Items["feature"].Status = status
	if r.form == "packed" {
		r.m.Pack()
	}
	if err := os.WriteFile(r.path, r.m.Bytes(), 0o600); err != nil {
		r.t.Fatal(err)
	}
	gitIn(r.t, r.sub, "add", "project.pmo")
	gitIn(r.t, r.sub, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "commit", "-q", "--date="+date, "-m", status)
	return strings.TrimSpace(gitIn(r.t, r.sub, "rev-parse", "HEAD"))
}

func assertHistorySnapshots(t *testing.T, git history.Git, path string, want map[string]string, query []string) {
	t.Helper()
	stores := history.StoresAt(git, path, query)
	if len(stores) != len(want) {
		t.Fatalf("got %d stores, want %d", len(stores), len(want))
	}
	for sha, status := range want {
		single, err := history.StoreAt(git, path, sha)
		if err != nil {
			t.Fatal(err)
		}
		for _, snapshot := range []*store.Model{single, stores[sha]} {
			if snapshot == nil {
				t.Fatalf("missing snapshot at %s", sha)
			}
			it := snapshot.Items["feature"]
			if it == nil || it.Status != status || !strings.Contains(it.Body, "The agreed method.") {
				t.Errorf("at %s: %+v, want %s and the agreed method", sha, it, status)
			}
		}
	}
}
