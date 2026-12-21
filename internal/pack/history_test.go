package pack

import (
	"bufio"
	"bytes"
	"io"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/jinhuang712/pmo/internal/testutil"
)

// version is one version of a text store in git.
type version struct {
	rev   string
	text  []byte
	items []Item
}

// itemText is the size of the text of items: their IDs, heads and bodies.
func itemText(items []Item) int {
	n := 0
	for _, it := range items {
		n += len(it.ID) + len(it.Head) + len(it.Body)
	}
	return n
}

// splitItems cuts a text store into items: an item starts at a line that
// starts with "== ", and its body starts after the first line that is
// exactly "---". A later item with the same ID replaces an earlier one.
func splitItems(text []byte) []Item {
	var items []Item
	at := map[string]int{}
	var cur *Item
	inBody := false
	for _, line := range bytes.SplitAfter(text, []byte("\n")) {
		switch {
		case bytes.HasPrefix(line, []byte("== ")):
			id := strings.TrimSpace(string(line[3:]))
			if k, ok := at[id]; ok {
				items[k] = Item{ID: id}
				cur = &items[k]
			} else {
				at[id] = len(items)
				items = append(items, Item{ID: id})
				cur = &items[len(items)-1]
			}
			inBody = false
		case cur == nil:
		case !inBody && string(bytes.TrimRight(line, "\n")) == "---":
			inBody = true
		case inBody:
			cur.Body = append(cur.Body, line...)
		default:
			cur.Head = append(cur.Head, line...)
		}
	}
	return items
}

func git(t testing.TB, dir string, args ...string) []byte {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.Output()
	if err != nil {
		t.Skipf("git %s: %v", strings.Join(args, " "), err)
	}
	return out
}

// history returns every version of project.pmo in the repository at dir,
// oldest first, up to the first that is packed. It skips the test when git or the history is not there.
func history(t testing.TB, dir string) []version {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	revs := strings.Fields(string(git(t, dir, "log", "--reverse", "--format=%H", "--", "project.pmo")))
	if len(revs) < 2 {
		t.Skip("no history of project.pmo here; a shallow clone?")
	}
	out := readTextVersions(t, dir, revs)
	if len(out) < 2 {
		t.Skip("fewer than two versions of project.pmo in text form here")
	}
	return out
}

func readTextVersions(t testing.TB, dir string, revs []string) []version {
	t.Helper()
	var in strings.Builder
	for _, rev := range revs {
		in.WriteString(rev)
		in.WriteString(":project.pmo\n")
	}
	cmd := exec.CommandContext(t.Context(), "git", "cat-file", "--batch")
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(in.String())
	raw, err := cmd.Output()
	if err != nil {
		t.Skipf("git cat-file --batch: %v", err)
	}
	return parseBatchVersions(t, revs, raw)
}

func parseBatchVersions(t testing.TB, revs []string, raw []byte) []version {
	t.Helper()
	r := bufio.NewReader(bytes.NewReader(raw))
	var out []version
	for _, rev := range revs {
		header, err := r.ReadString('\n')
		if err != nil {
			t.Fatalf("git cat-file header for %s: %v", rev, err)
		}
		fields := strings.Fields(header)
		if len(fields) != 3 {
			t.Fatalf("git cat-file %s: %q", rev, strings.TrimSpace(header))
		}
		size, err := strconv.Atoi(fields[2])
		if err != nil {
			t.Fatalf("git cat-file size for %s: %v", rev, err)
		}
		text := make([]byte, size)
		if _, err := io.ReadFull(r, text); err != nil {
			t.Fatalf("git cat-file body for %s: %v", rev, err)
		}
		if _, err := r.ReadByte(); err != nil {
			t.Fatalf("git cat-file trailer for %s: %v", rev, err)
		}
		if IsPacked(text) {
			break // the history in text form ends where the store was packed
		}
		out = append(out, version{rev: rev, text: text})
	}
	if err := parallel(len(out), 1, func(lo, hi int) error {
		for i := lo; i < hi; i++ {
			out[i].items = splitItems(out[i].text)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

// ownRepo is the root of this repository.
func ownRepo(t testing.TB) string {
	return strings.TrimSpace(string(git(t, ".", "rev-parse", "--show-toplevel")))
}

// benchRepo is the repository that PMO_BENCH_REPO names, for measuring
// only. Its content stays out of this repository.
func benchRepo(t testing.TB) string { return testutil.BenchRepo(t) }

// replay writes every version on the one before, and returns the files.
func replay(t testing.TB, versions []version) [][]byte {
	t.Helper()
	return baseRule{RebaseShare, MinBase}.replay(t, versions)
}

func (rule baseRule) replay(t testing.TB, versions []version) [][]byte {
	t.Helper()
	var files [][]byte
	var prev *Pack
	for _, v := range versions {
		data, err := rule.write(prev, v.items)
		if err != nil {
			t.Fatal(err)
		}
		next, err := Read(data)
		if err != nil {
			t.Fatal(err)
		}
		if prev != nil && bytes.Equal(next.base.raw, prev.base.raw) {
			reuseUnpackedBase(next, prev)
		}
		prev = next
		files = append(files, data)
	}
	return files
}

// reuseUnpackedBase carries forward already-unpacked base segments when a
// sequential write kept the exact same base bytes, so repeated writes hit
// the warm encoder dictionary cache without skipping cold Read checks.
func reuseUnpackedBase(next, prev *Pack) {
	next.base.unpacked = prev.base.unpacked
	next.base.segRaw = slices.Clone(prev.base.segRaw)
}
