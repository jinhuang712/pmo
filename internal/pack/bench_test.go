package pack

import (
	"os"
	"sync"
	"testing"
	"time"
)

// benchVersions is the history the benchmarks run on: PMO_BENCH_REPO when
// it is set, and this repository's own otherwise.
func benchVersions(b *testing.B) []version {
	if os.Getenv("PMO_BENCH_REPO") != "" {
		return history(b, benchRepo(b))
	}
	return history(b, ownRepo(b))
}

var benchCache struct {
	sync.Mutex
	data  []byte
	items []Item
}

// benchFile is the last file of the replayed history and its items. The
// history is replayed once in a run.
func benchFile(b *testing.B) ([]byte, []Item) {
	benchCache.Lock()
	defer benchCache.Unlock()
	if benchCache.data == nil {
		versions := benchVersions(b)
		files := replay(b, versions)
		benchCache.data, benchCache.items = files[len(files)-1], versions[len(versions)-1].items
	}
	return benchCache.data, benchCache.items
}

// TestBenchSpeed checks the targets of speed on the last version of
// PMO_BENCH_REPO, each by the best of five runs of its benchmark, so that a
// busy machine does not fail it.
func TestBenchSpeed(t *testing.T) {
	benchRepo(t)
	for _, c := range []struct {
		name  string
		bench func(*testing.B)
		limit time.Duration
	}{
		{"read everything", BenchmarkReadEverything, time.Millisecond},
		{"read the heads", BenchmarkReadHeads, 200 * time.Microsecond},
		{"write one change", BenchmarkWriteOneChange, 3 * time.Millisecond},
	} {
		best := time.Hour
		for range 5 {
			best = min(best, time.Duration(testing.Benchmark(c.bench).NsPerOp()))
		}
		t.Logf("%s: %v, at most %v", c.name, best, c.limit)
		if best > c.limit {
			t.Errorf("%s takes %v, over %v", c.name, best, c.limit)
		}
	}
}

func BenchmarkReadEverything(b *testing.B) {
	data, _ := benchFile(b)
	b.ResetTimer()
	for range b.N {
		p, err := Read(data)
		if err != nil {
			b.Fatal(err)
		}
		if _, err := p.Items(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkReadHeads(b *testing.B) {
	data, _ := benchFile(b)
	b.ResetTimer()
	for range b.N {
		p, err := Read(data)
		if err != nil {
			b.Fatal(err)
		}
		if _, err := p.Heads(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkReadEntries(b *testing.B) {
	data, _ := benchFile(b)
	b.ResetTimer()
	for range b.N {
		p, err := Read(data)
		if err != nil {
			b.Fatal(err)
		}
		_ = p.Entries()
	}
}

func BenchmarkReadOne(b *testing.B) {
	data, items := benchFile(b)
	id := items[len(items)/2].ID
	b.ResetTimer()
	for range b.N {
		p, err := Read(data)
		if err != nil {
			b.Fatal(err)
		}
		if _, ok, err := p.Item(id); !ok || err != nil {
			b.Fatal(ok, err)
		}
	}
}

// changeOne returns items with the head of one item changed, as a change
// of status does.
func changeOne(items []Item, k int) []Item {
	out := append([]Item(nil), items...)
	it := out[k]
	it.Head = append(append([]byte(nil), it.Head...), "status: done\n"...)
	out[k] = it
	return out
}

// BenchmarkWriteOneChange reads the file and writes it with one change,
// as a command does.
func BenchmarkWriteOneChange(b *testing.B) {
	data, items := benchFile(b)
	next := changeOne(items, len(items)/3)
	b.ResetTimer()
	for range b.N {
		prev, err := Read(data)
		if err != nil {
			b.Fatal(err)
		}
		if _, err := Write(prev, next); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkWriteNewBase(b *testing.B) {
	_, items := benchFile(b)
	b.ResetTimer()
	for range b.N {
		if _, err := Write(nil, items); err != nil {
			b.Fatal(err)
		}
	}
}
