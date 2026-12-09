package pack

import (
	"os"
	"testing"
)

// benchVersions is the history the benchmarks run on: PMO_BENCH_REPO when
// it is set, and this repository's own otherwise.
func benchVersions(b *testing.B) []version {
	if os.Getenv("PMO_BENCH_REPO") != "" {
		return history(b, benchRepo(b))
	}
	return history(b, ownRepo(b))
}

// benchFile is the last file of the replayed history and its items.
func benchFile(b *testing.B) ([]byte, []Item) {
	versions := benchVersions(b)
	files := replay(b, versions)
	return files[len(files)-1], versions[len(versions)-1].items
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
