package history

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jinhuang712/pmo/internal/store"
)

type snapshotForm struct {
	name, header string
	packed       bool
}

func TestMovesAndStoresAtCommits(t *testing.T) {
	for _, form := range []snapshotForm{
		{name: "text-v1", header: "pmo 1\n"},
		{name: "text-v2", header: "pmo 2\n"},
		{name: "packed", header: "pmo 2\n", packed: true},
	} {
		t.Run(form.name, func(t *testing.T) {
			repo := newMergeTestRepo(t)
			repo.dir = filepath.Join(repo.dir, " a store")
			if err := os.Mkdir(repo.dir, 0o750); err != nil {
				t.Fatal(err)
			}
			repo.path = filepath.Join(repo.dir, store.FileName)
			git := repo.readGit
			repo.run(git("-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", "before the store"))
			noStore := repo.run(git("rev-parse", "HEAD"))

			m := modelOf(t, form.header+"\n== feature\nkind: feature\n\ntitle: Feature\n\nstatus: agreed\n\n---\nThe agreed method.\n")
			if form.packed {
				m.Pack()
			}
			first, m := commitSnapshot(repo, m, form, "agreed", "@1000000000 +0000")
			now := time.Unix(1000000200, 0)
			firstMove := Move{Status: "agreed", At: 1000000000, Commit: first, Step: 1}
			if ts := Read(git, repo.path, m, now)["feature"]; ts == nil || !slices.Equal(ts.Moves, []Move{firstMove}) {
				t.Fatalf("first read: %+v", ts)
			}
			second, m := commitSnapshot(repo, m, form, "building", "@1000000100 +0000")
			m.Items["feature"].Status = "claimed"
			want := []Move{firstMove,
				{Status: "building", At: 1000000100, Commit: second, Step: 2},
				{Status: "claimed", At: now.Unix(), Step: 3},
			}
			for range 2 {
				if ts := Read(git, repo.path, m, now)["feature"]; ts == nil || !slices.Equal(ts.Moves, want) {
					t.Fatalf("moves: %+v, want %+v", ts, want)
				}
			}

			assertSnapshots(repo, first, second, noStore)
		})
	}
}

func commitSnapshot(repo *mergeTestRepo, m *store.Model, form snapshotForm, status, date string) (string, *store.Model) {
	t := repo.t
	t.Helper()
	t.Setenv("GIT_AUTHOR_DATE", date)
	m.Items["feature"].Status = status
	data, err := m.File()
	if err != nil {
		t.Fatal(err)
	}
	sha := repo.commit(string(data))
	blob, err := repo.readGit("cat-file", "blob", sha+":./"+store.FileName).Output()
	if err != nil {
		t.Fatal(err)
	}
	if form.packed {
		if !store.IsPacked(blob) {
			t.Fatalf("commit %s: expected a packed store", sha)
		}
	} else if !bytes.HasPrefix(blob, []byte(form.header)) {
		t.Fatalf("commit %s: expected store header %q", sha, form.header)
	}
	// Continue from the actual commit so the next packed version writes
	// changes over its base as it would in a real working tree.
	return sha, modelOf(t, string(blob))
}

func assertSnapshots(repo *mergeTestRepo, first, second, noStore string) {
	t := repo.t
	t.Helper()
	git := repo.readGit
	snapshots := StoresAt(git, repo.path, []string{first, "", noStore, "no-such-commit", second, first})
	if len(snapshots) != 2 {
		t.Fatalf("got %d stores, want 2", len(snapshots))
	}
	for sha, status := range map[string]string{first: "agreed", second: "building"} {
		single, err := StoreAt(git, repo.path, sha)
		if err != nil {
			t.Fatal(err)
		}
		for _, snapshot := range []*store.Model{single, snapshots[sha]} {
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
