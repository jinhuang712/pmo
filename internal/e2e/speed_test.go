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

// medianRun cycles through the given commands and times each fresh process.
func medianRun(t *testing.T, dir string, commands ...[]string) time.Duration {
	t.Helper()
	times := make([]time.Duration, speedRuns)
	for i := range times {
		args := commands[i%len(commands)]
		start := time.Now()
		r := run(dir, "", pmoBin, args...)
		times[i] = time.Since(start)
		if r.code != 0 {
			t.Fatalf("pmo %v: exit %d: %s", args, r.code, r.err)
		}
	}
	slices.Sort(times)
	return times[len(times)/2]
}

func wantSpeed(t *testing.T, dir, name string, limit time.Duration, commands ...[]string) {
	t.Helper()
	got := medianRun(t, dir, commands...)
	t.Logf("%-28s %6.1f ms, at most %v ms", name, ms(got), limit.Milliseconds())
	if got > limit {
		t.Errorf("%s takes %v, over %v", name, got.Round(time.Microsecond*100), limit)
	}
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
	t.Logf("%-28s %6.1f ms (startup)", "pmo version", ms(medianRun(t, p.dir, []string{"version"})))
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
	wantSpeed(t, p.dir, "pmo show <id>", 8*time.Millisecond, []string{"show", id})
	wantSpeed(t, p.dir, "pmo list --open", 9*time.Millisecond, []string{"list", "--open"})
	wantSpeed(t, p.dir, "pmo summary", 12*time.Millisecond, []string{"summary"})
	wantSpeed(t, p.dir, "pmo find <word>", 15*time.Millisecond, []string{"find", word})
}

// TestSpeedOfEverydayWaits measures what a person at work waits for most, on a clone of PMO_BENCH_REPO with its whole
// history and a dashboard. It has no limit: the numbers are recorded, and the next ones are read against them.
func TestSpeedOfEverydayWaits(t *testing.T) {
	repo := testutil.BenchRepo(t)
	p := &project{t: t, dir: filepath.Join(t.TempDir(), "clone")}
	if r := run(repo, "", "git", "clone", "-q", "--local", repo, p.dir); r.code != 0 {
		t.Fatalf("git clone: %s", r.err)
	}
	p.pmoOK("dashboard")
	id, _ := someItemAndWord(t, p)
	t.Logf("%d items, %s commits", strings.Count(p.pmoOK("list", "--json", "--select", "id"), `"id"`), strings.TrimSpace(p.git("rev-list", "--count", "HEAD")))
	for _, wait := range []struct {
		name     string
		commands [][]string
	}{
		{"pmo check", [][]string{{"check"}}},
		{"pmo history <id>", [][]string{{"history", id}}},
		// Every sample must change the store, and so the dashboard.
		{"pmo set, with a dashboard", [][]string{{"set", id, "title=Renamed A"}, {"set", id, "title=Renamed B"}}},
	} {
		t.Logf("%-28s %6.1f ms", wait.name, ms(medianRun(t, p.dir, wait.commands...)))
	}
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
	wantSpeed(t, p.dir, "a read: pmo list", 45*time.Millisecond, []string{"list"})
	// Every sample must change the store and the generated document.
	wantSpeed(t, p.dir, "a write: pmo set", 150*time.Millisecond,
		[]string{"set", "doc-0007", "title=Renamed A"},
		[]string{"set", "doc-0007", "title=Renamed B"})
	p.pmoOK("render", "--check")
}
