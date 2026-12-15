package history

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/store"
)

// ErrNoGit is the failure of a question that needs git, about a store that is not in a git repository.
var ErrNoGit = errors.New("the store is not in a git repository")

// Event is a change of an item and the commit that made it. A change that is not committed yet has no commit.
type Event struct {
	Commit string // the full name of the commit, or "" for the working tree
	At     int64  // the time of the commit, in seconds since 1970
	Change
}

// ItemHistory gives the changes of one item, newest first, from the commits that changed the store at path and
// then the working tree, whose store is cur. The item is followed through its former IDs. delivery is the link type
// by which a checkpoint delivers an item.
//
// The oldest versions are left out when the past is larger than what is read at once. A repository with no commit
// yet has only the working tree.
func ItemHistory(git Git, path string, cur *store.Model, id, delivery string) ([]Event, error) {
	versions, whole, p, err := storeVersions(git, filepath.Base(path))
	if err != nil {
		return nil, err
	}
	t := &tracker{names: map[string]bool{id: true}, delivery: delivery, last: newSide(store.New(), delivery)}
	if it := cur.Items[id]; it != nil {
		for _, w := range it.Was {
			t.names[w] = true
		}
	}
	t.quiet = !whole
	if len(versions) > 0 {
		err = readAll(p.git, versions, func(v version, data []byte) {
			m, sums, err := parse(data, t.last.m, t.sums)
			if err != nil {
				return
			}
			t.step(m, v)
			t.sums = sums
		})
		if err != nil {
			return nil, err
		}
	}
	t.step(cur, version{})
	slices.Reverse(t.events)
	return t.events, nil
}

// storeVersions names the versions of the store that are read, the oldest first, and says whether they are all.
func storeVersions(git Git, file string) ([]version, bool, place, error) {
	p, err := find(git, file)
	if err != nil {
		if out, e := git("rev-parse", "--is-inside-work-tree").Output(); e != nil || strings.TrimSpace(string(out)) != "true" {
			return nil, false, p, ErrNoGit
		}
		return nil, true, p, nil // no commit yet
	}
	versions, whole, err := p.list(p.head)
	return versions, whole, p, err
}

// tracker goes from one version of the store to the next and notes the changes of the item it follows.
type tracker struct {
	names    map[string]bool // every ID the item has had
	delivery string
	last     *side
	sums     sums
	quiet    bool // the first version is only where the changes start, since older ones were left out
	events   []Event
}

func (t *tracker) step(m *store.Model, v version) {
	next := newSide(m, t.delivery)
	if t.quiet {
		t.last, t.quiet = next, false
		return
	}
	p := pairOf(t.last, next, t.delivery)
	for id, it := range m.Items {
		if t.ours(it) {
			t.note(v, p.withBirth(id))
		}
	}
	for id := range t.last.m.Items {
		if t.names[id] && p.Removed(id) {
			t.note(v, p.Item(id))
		}
	}
	t.last = next
}

// ours reports whether an item is the one that is followed, and learns its ID when it was renamed to a new one.
func (t *tracker) ours(it *store.Item) bool {
	if t.names[it.ID] {
		return true
	}
	for _, w := range it.Was {
		if t.names[w] {
			t.names[it.ID] = true
			return true
		}
	}
	return false
}

// note keeps changes in the order that they are said, newest last until the end turns the whole list round.
func (t *tracker) note(v version, changes []Change) {
	commit, _, _ := strings.Cut(v.blob, ":")
	for _, c := range slices.Backward(changes) {
		t.events = append(t.events, Event{Commit: commit, At: v.at, Change: c})
	}
}

// StoreAt reads the store at path as a commit left it. ref is anything git takes as a commit. A commit that has no
// store has an empty one.
func StoreAt(git Git, path, ref string) (*store.Model, error) {
	if _, err := git("rev-parse", "--is-inside-work-tree").Output(); err != nil {
		return nil, ErrNoGit
	}
	commit, err := git("rev-parse", "--verify", "--quiet", "--end-of-options", ref+"^{commit}").Output()
	if err != nil {
		return nil, &UnknownRef{ref}
	}
	sha := strings.TrimSpace(string(commit))
	prefix, err := git("rev-parse", "--show-prefix").Output()
	if err != nil {
		return nil, err
	}
	file := strings.TrimSuffix(string(prefix), "\n") + filepath.Base(path)
	listed, err := git("ls-tree", "--name-only", sha, "--", ":(top,literal)"+file).Output()
	if err != nil {
		return nil, err
	}
	if len(listed) == 0 {
		return store.New(), nil
	}
	data, err := git("cat-file", "blob", sha+":"+file).Output()
	if err != nil {
		return nil, err
	}
	return store.Parse(data)
}

// StoresAt reads the stores at the commits named, skipping commits with no readable store.
// It gives nil when git cannot answer.
func StoresAt(git Git, path string, commits []string) map[string]*store.Model {
	p, err := find(git, filepath.Base(path))
	if err != nil {
		return nil
	}
	var versions []version
	seen := map[string]bool{}
	for _, commit := range commits {
		if commit == "" || strings.ContainsAny(commit, ":\r\n") || seen[commit] {
			continue
		}
		seen[commit] = true
		versions = append(versions, version{blob: commit + ":" + p.store})
	}
	existing, err := sizedBlobs(p.git, versions)
	if err != nil {
		return nil
	}
	stores := make(map[string]*store.Model, len(existing))
	if len(existing) == 0 {
		return stores
	}
	if err := readAll(p.git, existing, func(v version, data []byte) {
		if m, _, err := parse(data, nil, nil); err == nil {
			commit, _, _ := strings.Cut(v.blob, ":")
			stores[commit] = m
		}
	}); err != nil {
		return nil
	}
	return stores
}

// UnknownRef is the failure of a ref that git does not know.
type UnknownRef struct{ Ref string }

func (e *UnknownRef) Error() string { return "git knows no commit " + e.Ref }
