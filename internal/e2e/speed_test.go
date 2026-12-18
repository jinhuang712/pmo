package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/jinhuang712/pmo/internal/synth"
	"github.com/jinhuang712/pmo/internal/testutil"
)

// The limits of specs/ENGINE.md for a packed store, measured on the built program as a person runs it: the median
// of many runs of the process. They run only when PMO_BENCH_REPO names the real project whose store they are
// measured on, since a busy machine makes them fail.

// speedRuns is how many times each command runs; the median counts.
const speedRuns = 31

// medianRun runs pmo in dir many times and gives the median time of one run.
func medianRun(t *testing.T, dir string, args ...string) time.Duration {
	t.Helper()
	times := make([]time.Duration, 0, speedRuns)
	for range speedRuns {
		start := time.Now()
		if r := run(dir, "", pmoBin, args...); r.code != 0 && r.code != 4 {
			t.Fatalf("pmo %v: exit %d: %s", args, r.code, r.err)
		}
		times = append(times, time.Since(start))
	}
	slices.Sort(times)
	return times[len(times)/2]
}

// wantSpeed measures commands against their limits and logs every one, with the time of a pmo that only prints
// its version, which is the floor.
func wantSpeed(t *testing.T, dir string, limits []speedLimit) {
	t.Helper()
	t.Logf("%-28s %6.1f ms (the floor)", "pmo version", ms(medianRun(t, dir, "version")))
	for _, l := range limits {
		got := medianRun(t, dir, l.args...)
		t.Logf("%-28s %6.1f ms, at most %v ms", l.name, ms(got), l.limit.Milliseconds())
		if got > l.limit {
			t.Errorf("%s takes %v, over %v", l.name, got.Round(time.Microsecond*100), l.limit)
		}
	}
}

// speedLimit is a command, the name it is logged by, and its limit. The name hides what the command names in a store
// that is not this project's.
type speedLimit struct {
	name  string
	args  []string
	limit time.Duration
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

// packedCopy puts a store in text form in a new repository and packs it there.
func packedCopy(t *testing.T, text []byte) *project {
	t.Helper()
	p := &project{t: t, dir: t.TempDir()}
	p.git("init", "-q")
	if err := os.WriteFile(filepath.Join(p.dir, "project.pmo"), text, 0o600); err != nil {
		t.Fatal(err)
	}
	p.pmoOK("upgrade")
	if !p.isPacked() {
		t.Fatal("the upgrade did not pack the store")
	}
	return p
}

// TestSpeedOfAPackedRealStore measures the commands of a question on the store of PMO_BENCH_REPO, packed.
func TestSpeedOfAPackedRealStore(t *testing.T) {
	repo := testutil.BenchRepo(t)
	r := run(repo, "", "git", "show", "HEAD:project.pmo")
	if r.code != 0 {
		t.Fatalf("git show: %s", r.err)
	}
	p := packedCopy(t, []byte(r.out))
	id, word := someItemAndWord(t, p)
	wantSpeed(t, p.dir, []speedLimit{
		{"pmo show <id>", []string{"show", id}, 8 * time.Millisecond},
		{"pmo list --open", []string{"list", "--open"}, 9 * time.Millisecond},
		{"pmo summary", []string{"summary"}, 12 * time.Millisecond},
		{"pmo find <word>", []string{"find", word}, 15 * time.Millisecond},
	})
}

// someItemAndWord picks the item in the middle of the store, and the longest word of its title, which find finds.
func someItemAndWord(t *testing.T, p *project) (string, string) {
	t.Helper()
	var rows []struct{ ID, Title string }
	if err := json.Unmarshal([]byte(p.pmoOK("list", "--json")), &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) == 0 {
		t.Fatal("the benchmark project has no items")
	}
	it := rows[len(rows)/2]
	words := strings.FieldsFunc(strings.ToLower(it.Title), func(r rune) bool { return !unicode.IsLetter(r) })
	slices.SortStableFunc(words, func(a, b string) int { return len(b) - len(a) })
	if len(words) == 0 {
		t.Fatal("the middle item has no word in its title")
	}
	// A common word may put the item beyond the default first 20 hits.
	// Check all IDs here, leaving the timed search at its usual limit.
	var hits []struct{ ID string }
	out := p.pmoOK("find", words[0], "--limit", strconv.Itoa(len(rows)), "--json", "--select", "id")
	if err := json.Unmarshal([]byte(out), &hits); err != nil {
		t.Fatal(err)
	}
	for _, hit := range hits {
		if hit.ID == it.ID {
			return it.ID, words[0]
		}
	}
	t.Fatal("the longest word of the middle item's title did not find it")
	return "", ""
}

// TestSpeedOfALargePackedStore measures a read and a write on the large synthetic store, packed.
func TestSpeedOfALargePackedStore(t *testing.T) {
	testutil.BenchRepo(t)
	p := packedCopy(t, synth.Store(synth.Large))
	p.pmoOK("render")
	wantSpeed(t, p.dir, []speedLimit{
		{"a read: pmo list", []string{"list"}, 45 * time.Millisecond},
		{"a write: pmo set", []string{"set", "doc-0007", "title=Renamed"}, 150 * time.Millisecond},
	})
}
