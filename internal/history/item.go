package history

import (
	"errors"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/pack"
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
	t := &tracker{
		id: id, events: map[string][]Event{id: nil},
		delivery: delivery, last: newSide(store.New(), delivery),
	}
	if it := cur.Items[id]; it != nil {
		for _, w := range it.Was {
			t.events[w] = nil
		}
	}
	t.quiet = !whole
	if len(versions) > 0 {
		err = readAll(p.git, versions, func(v version, data []byte) {
			m, file, err := parse(data, t.last.m, t.file)
			if err != nil {
				return
			}
			t.step(m, v)
			t.file = file
		})
		if err != nil {
			return nil, err
		}
	}
	t.step(cur, version{})
	events := t.events[t.id]
	slices.Reverse(events)
	return events, nil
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
	id       string // follows the requested ID when it changes
	delivery string
	last     *side
	file     *pack.Pack         // the packed file of last, or nil for one in text form
	quiet    bool               // the first version is only where the changes start, since older ones were left out
	events   map[string][]Event // keep former IDs separate until a rename joins their histories
}

func (t *tracker) step(m *store.Model, v version) {
	next := newSide(m, t.delivery)
	if t.quiet {
		t.last, t.quiet = next, false
		return
	}
	p := pairOf(t.last, next, t.delivery)
	t.id = p.newID(t.id)
	for old, id := range p.renamed {
		if events, ok := t.events[old]; ok {
			// A merge carries its own account of all earlier plans. Only a
			// rename carries the old item's events into the current history.
			if len(p.origins(m.Items[id])) == 1 {
				t.events[id] = events
			} else if _, tracked := t.events[id]; !tracked {
				t.events[id] = nil
			}
			delete(t.events, old)
		}
	}
	for id := range t.events {
		t.note(v, p.withBirth(id))
	}
	t.last = next
}

// note keeps changes in the order that they are said, newest last until the end turns the whole list round.
func (t *tracker) note(v version, changes []Change) {
	commit, _, _ := strings.Cut(v.blob, ":")
	for _, c := range slices.Backward(changes) {
		t.events[c.ID] = append(t.events[c.ID], Event{Commit: commit, At: v.at, Change: c})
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

// StoreAtHead reads the default diff baseline, which is empty while the current branch is unborn.
func StoreAtHead(git Git, path string) (*store.Model, error) {
	m, err := StoreAt(git, path, "HEAD")
	var unknown *UnknownRef
	if errors.As(err, &unknown) && unbornHead(git) {
		return store.New(), nil
	}
	return m, err
}

func unbornHead(git Git) bool {
	ref, err := git("symbolic-ref", "--quiet", "HEAD").Output()
	if err != nil || !strings.HasPrefix(string(ref), "refs/heads/") {
		return false
	}
	err = git("show-ref", "--verify", "--quiet", "--", strings.TrimSpace(string(ref))).Run()
	var status *exec.ExitError
	return errors.As(err, &status) && status.ExitCode() == 1
}

// StoresAt reads the stores at the commits named, skipping commits with no readable store.
// It gives nil when git cannot answer. The stores share the items that did not change from one to the next, so they
// are only for reading.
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
	var last *store.Model
	var lastFile *pack.Pack
	if err := readAll(p.git, existing, func(v version, data []byte) {
		m, file, err := parse(data, last, lastFile)
		if err != nil {
			return
		}
		commit, _, _ := strings.Cut(v.blob, ":")
		stores[commit] = m
		last, lastFile = m, file
	}); err != nil {
		return nil
	}
	return stores
}

// UnknownRef is the failure of a ref that git does not know.
type UnknownRef struct{ Ref string }

func (e *UnknownRef) Error() string { return "git knows no commit " + e.Ref }
