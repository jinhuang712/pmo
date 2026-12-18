// Package history reads from git when each item of a store was added, last changed and moved from stage to stage.
// The store keeps no times of its own: git has them, and a time in the store would conflict at every merge.
package history

import (
	"bufio"
	"bytes"
	"cmp"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/jinhuang712/pmo/internal/store"
)

// Move is the moment at which an item came to a status.
type Move struct {
	Status        string
	From          string `json:",omitempty"` // stage left when moving to a side status
	At            int64
	Commit        string `json:",omitempty"` // the full name of the commit, or "" for the working tree
	Origin        string `json:",omitempty"` // originating side-branch commit for merged moves, if any
	Proof         string `json:",omitempty"` // proof recorded at that status change, if any
	Step          int    `json:",omitempty"` // monotonic walk step across git commits and working tree
	Unresolved    bool   `json:",omitempty"` // merge origin or prior store history unavailable across a gap
	ClearedResult bool   `json:",omitempty"` // committed transition cleared an existing must-pass link result
}

// Times are the moments of one item, in seconds since 1970. Added is 0 when the item is older than what was read.
type Times struct {
	Added, Changed     int64
	Moves              []Move
	ProofMoves         []Move `json:",omitempty"` // proof changes while status stayed unchanged
	CutStatus, CutFrom string `json:",omitempty"` // status and From at a truncated/shallow cut boundary
	CutCommit          string `json:",omitempty"` // oldest visible store commit SHA at a truncated/shallow cut boundary
	// Initial says that the item stands in the first version of the store. Its Added, and the first of its Moves,
	// are then the day the project came to pmo, or began, and not a moment of work on it.
	Initial bool `json:",omitempty"`
}

// maxBytes is how much of the past is read. The oldest versions are left out first, since the page has to be made in seconds.
const maxBytes = 256 * 1024 * 1024

// version is the store as one commit left it.
type version struct {
	blob     string // the name that git has for it: <commit>:<path>
	at       int64
	size     int
	parents  []string
	afterGap bool
}

// Git makes a git command that runs in the folder of the store.
type Git func(args ...string) *exec.Cmd

// Read gives the times of the items of cur, the store as it is on disk at path. What is not committed yet counts as changed now.
// Outside git, and when git cannot answer, there are no times.
func Read(git Git, path string, cur *store.Model, now time.Time) map[string]*Times {
	p, err := find(git, filepath.Base(path))
	if err != nil {
		return nil
	}
	w := p.walked()
	if w == nil {
		return nil
	}
	w.step(cur, now.Unix(), "")
	return w.times
}

// walked goes through the versions of the store up to the commit that is checked out, or through those that are
// new since the last time. It gives nothing when there is none.
func (p place) walked() *walk {
	if old, w := p.remember(); old != nil {
		if old.Commit == p.head {
			return w
		}
		if blob, err := p.walk(w, old.Commit+".."+p.head); err == nil {
			p.keep(w, cmp.Or(blob, old.Blob))
			return w
		}
	}
	w := &walk{times: map[string]*Times{}, last: store.New(), first: true}
	blob, err := p.walk(w, p.head)
	if err != nil || blob == "" {
		return nil
	}
	p.keep(w, blob)
	return w
}

type mainWalker struct {
	p          place
	w          *walk
	last       string
	whole, gap bool
}

func (mw *mainWalker) step(v version, data []byte) {
	if v.afterGap {
		mw.gap = true
	}
	m, sums, parseErr := parse(data, mw.w.last, mw.w.sums)
	if parseErr != nil {
		mw.gap = true
		return
	}
	mw.last = v.blob
	sha, _, _ := strings.Cut(v.blob, ":")
	moved := mw.w.step(m, v.at, sha)
	mw.w.sums = sums
	switch {
	case mw.gap:
		markAllUnresolved(mw.w, m)
	case !mw.whole:
		markUnresolved(mw.w, moved)
	case len(v.parents) > 1 && len(moved) > 0:
		mw.p.resolveMergeMoves(mw.w, v, moved, 0)
	}
	mw.gap = false
	if !mw.whole {
		mw.w.forgetAdded(sha)
		mw.whole = true
	}
}

// walk takes the walk through the versions of the store in a range of commits, and names the last one.
func (p place) walk(w *walk, commits string) (last string, err error) {
	versions, whole, err := p.list(commits)
	if err != nil || len(versions) == 0 {
		return "", err
	}
	mw := mainWalker{p: p, w: w, whole: whole && (!w.first || !p.shallow)}
	err = readAll(p.git, versions, mw.step)
	return mw.last, err
}

// list names the versions of the store in a range of commits, the oldest first, and says whether they are all of them.
// A merge counts as one step, at the time it was made, since that is when its changes came to this branch.
func (p place) list(commits string) (versions []version, whole bool, err error) {
	out, err := p.git("log", "--first-parent", "--format=%H %at %P", commits, "--", ":/"+p.store).Output()
	if err != nil {
		return nil, false, err
	}
	var all []version
	for line := range strings.Lines(string(out)) {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		seconds, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil {
			return nil, false, err
		}
		all = append(all, version{blob: fields[0] + ":" + p.store, at: seconds, parents: fields[2:]})
	}
	return newest(p.git, all)
}

// newest keeps the versions that fit in maxBytes, and turns them round so that the oldest comes first.
func newest(git Git, all []version) (kept []version, whole bool, err error) {
	if len(all) == 0 {
		return nil, true, nil
	}
	existing, err := sizedBlobs(git, all)
	if err != nil {
		return nil, false, err
	}
	if len(all) > 0 && len(existing) == 0 {
		return nil, false, nil
	}
	total := 0
	for _, v := range existing {
		if total += v.size; total > maxBytes {
			return kept, false, nil
		}
		kept = append([]version{v}, kept...)
	}
	return kept, true, nil
}

func parseSizedVersion(v version, line string) (version, bool) {
	size, kind, _ := strings.Cut(line, " ")
	n, err := strconv.Atoi(size)
	// In place of a size and type, git prints the name and "missing" for a missing store.
	if err != nil || kind != "blob" {
		return version{}, false
	}
	v.size = n
	return v, true
}

// sizedBlobs keeps the versions with a store blob and records their sizes.
func sizedBlobs(git Git, versions []version) ([]version, error) {
	if len(versions) == 0 {
		return nil, nil
	}
	cmd := git("cat-file", "--batch-check=%(objectsize) %(objecttype)")
	cmd.Stdin = strings.NewReader(names(versions))
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	if len(lines) != len(versions) {
		return nil, fmt.Errorf("git cat-file returned %d sizes for %d versions", len(lines), len(versions))
	}
	var existing []version
	sawGap := false
	for i, line := range lines {
		v, ok := parseSizedVersion(versions[i], line)
		if !ok {
			sawGap = true
			continue
		}
		if sawGap && len(existing) > 0 {
			existing[len(existing)-1].afterGap = true
		}
		sawGap = false
		existing = append(existing, v)
	}
	if sawGap && len(existing) > 0 {
		existing[len(existing)-1].afterGap = true
	}
	return existing, nil
}

func names(versions []version) string {
	var b strings.Builder
	for _, v := range versions {
		b.WriteString(v.blob)
		b.WriteByte('\n')
	}
	return b.String()
}

// readAll reads every version through one git process and gives the bytes of each to fn.
func readAll(git Git, versions []version, fn func(version, []byte)) error {
	cmd := git("cat-file", "--batch")
	cmd.Stdin = strings.NewReader(names(versions))
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	in := bufio.NewReader(pipe)
	for _, v := range versions {
		data, err := readBlob(in, v.size)
		if err != nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			return err
		}
		fn(v, data)
	}
	return cmd.Wait()
}

// readBlob reads one answer of git cat-file: a line about the blob, its bytes, and the end of a line.
func readBlob(in *bufio.Reader, size int) ([]byte, error) {
	head, err := in.ReadString('\n')
	if err != nil {
		return nil, err
	}
	if !strings.HasSuffix(strings.TrimSpace(head), " "+strconv.Itoa(size)) {
		return nil, fmt.Errorf("git cat-file said %q", head)
	}
	data := make([]byte, size+1)
	if _, err := io.ReadFull(in, data); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(data, []byte("\n")), nil
}

// walk goes from one version of the store to the next and notes what changed. A version that does not parse, such
// as one with merge markers, is passed over.
type walk struct {
	times map[string]*Times
	last  *store.Model
	sums  sums // the fingerprints of last, when it was packed
	first bool // the next version is the first one of the store
	steps int  // monotonic step counter across store snapshots
}

func (w *walk) step(m *store.Model, at int64, commit string) []string {
	w.steps++
	var moved []string
	next := make(map[string]*Times, len(m.Items))
	for id, it := range m.Items {
		was, old := w.before(it)
		t := w.times[was]
		switch {
		case old == nil || t == nil:
			t, old = &Times{Added: at, Changed: at, Initial: w.first}, &store.Item{}
		case old == it: // the same fingerprint: nothing changed
		case !SameItem(old, it):
			t.Changed = at
		}
		cleared := hasClearedLinkResult(old, it)
		switch {
		case it.Status != "" && it.Status != old.Status:
			t.Moves = append(t.Moves, Move{Status: it.Status, From: it.From, At: at, Commit: commit, Proof: it.Proof, Step: w.steps, ClearedResult: cleared})
			moved = append(moved, id)
		case it.Status != "" && (it.Proof != old.Proof || cleared):
			t.ProofMoves = append(t.ProofMoves, Move{Status: it.Status, From: it.From, At: at, Commit: commit, Proof: it.Proof, Step: w.steps, ClearedResult: cleared})
		}
		next[id] = t
	}
	w.times, w.last, w.first = next, m, false
	return moved
}

func hasClearedLinkResult(old, cur *store.Item) bool {
	for link, kvs := range old.LinkValues {
		for _, kv := range kvs {
			if kv.Key == store.ResultKey && kv.Value != "" && cur.LinkValue(link, store.ResultKey) == "" {
				return true
			}
		}
	}
	return false
}

// before finds an item in the version before, also under an ID that it had then.
func (w *walk) before(it *store.Item) (string, *store.Item) {
	if old := w.last.Items[it.ID]; old != nil {
		return it.ID, old
	}
	for _, id := range it.Was {
		if old := w.last.Items[id]; old != nil {
			return id, old
		}
	}
	return "", nil
}

// same reports whether nothing of an item changed. Its rank does not count: it changes when a neighbour moves. Nor
// does a place in the work of a checkpoint, on the item in version 1 or on a link in version 2, so the upgrade from
// one to the other changes no item.
// SameItem reports whether two item snapshots match aside from order ranks and checkpoint step numbers.
func SameItem(a, b *store.Item) bool {
	x, y := *a, *b
	x.Rank, y.Rank = "", ""
	x.Step, y.Step = "", ""
	x.LinkValues, y.LinkValues = withoutSteps(x.LinkValues), withoutSteps(y.LinkValues)
	return reflect.DeepEqual(x, y)
}

// withoutSteps copies the values of the links without the step of each, and gives nil when nothing is left.
func withoutSteps(vals map[store.Link][]store.KV) map[store.Link][]store.KV {
	var out map[store.Link][]store.KV
	for l, kvs := range vals {
		for _, kv := range kvs {
			if kv.Key == store.StepKey {
				continue
			}
			if out == nil {
				out = map[store.Link][]store.KV{}
			}
			out[l] = append(out[l], kv)
		}
	}
	return out
}

// forgetAdded drops what the first version says when older ones were left out: an item in it may be older than it.
func (w *walk) forgetAdded(commit string) {
	for id, t := range w.times {
		t.Added, t.Moves, t.ProofMoves, t.Initial = 0, nil, nil, false
		if it := w.last.Items[id]; it != nil {
			t.CutStatus, t.CutFrom, t.CutCommit = it.Status, it.From, commit
		}
	}
}
