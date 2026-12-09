package views

import (
	"encoding/json"
	"io/fs"
	"os"
	"slices"
	"testing"

	"github.com/jinhuang712/pmo/internal/index"
)

// goldenSet is a set of items and the hits of each query in them, best first, as SQLite's FTS5 ranked them.
//
// The search ran on SQLite until 2026-12-10, and these files keep its order. They were written by a test, since
// removed, that gave each query to that search: "synth" holds 300 items of synth.Store (3 modules, 20 docs, bodies of
// about 300 bytes) in an order that is not the one of their IDs, with every word of its vocabulary, prefixes of one
// to three letters, and pairs and triples of words; "hand" holds items made for the edges: a word in each column,
// prefixes, marks precomposed and combining, case, digits, words joined by marks, runs of languages without spaces
// alone and with words, items of the same rank, empty columns, a long and a short item, and letters that SQLite
// parts and Go does not; "mixed" holds 400 items of random length drawn from a vocabulary of plain words, words with
// diacritics and digits, and runs, with queries of one to three words and runs.
// goldenDir holds the golden sets.
var goldenDir = os.DirFS("testdata")

type goldenSet struct {
	Name    string        `json:"name"`
	Rows    []goldenRow   `json:"rows"`
	Queries []goldenQuery `json:"queries"`
}

type goldenRow struct {
	ID      string `json:"id"`
	Title   string `json:"title,omitempty"`
	Summary string `json:"summary,omitempty"`
	Body    string `json:"body,omitempty"`
}

type goldenQuery struct {
	Text string `json:"text"`
	Hits []int  `json:"hits"` // the places of the hits in the rows, best first
}

// The search gives the items that SQLite gave, in the same order, for every query of the golden sets.
func TestSearchKeepsTheOrderOfSQLite(t *testing.T) {
	files, err := fs.Glob(goldenDir, "search_*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("no golden sets: %v", err)
	}
	queries, ranked := 0, 0
	for _, file := range files {
		set := readGolden(t, file)
		rows, bodies := set.items()
		for _, q := range set.Queries {
			want := make([]string, len(q.Hits))
			for i, n := range q.Hits {
				want[i] = rows[n].ID
			}
			got, err := search(rows, bodies, parseQuery(q.Text), nil)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, want) {
				t.Errorf("%s %q:\n got %v\nwant %v", set.Name, q.Text, got, want)
			}
			queries++
			if len(want) > 1 {
				ranked++
			}
		}
	}
	t.Logf("%d queries, %d of them with more than one hit", queries, ranked)
}

func readGolden(t *testing.T, file string) goldenSet {
	t.Helper()
	data, err := fs.ReadFile(goldenDir, file)
	if err != nil {
		t.Fatal(err)
	}
	var set goldenSet
	if err := json.Unmarshal(data, &set); err != nil {
		t.Fatal(err)
	}
	return set
}

// items gives the rows of the set and their bodies.
func (s goldenSet) items() ([]index.Row, map[string]string) {
	rows := make([]index.Row, len(s.Rows))
	bodies := map[string]string{}
	for i, r := range s.Rows {
		rows[i] = index.Row{ID: r.ID, Title: r.Title, Summary: r.Summary}
		if r.Body != "" {
			bodies[r.ID] = r.Body
		}
	}
	return rows, bodies
}
