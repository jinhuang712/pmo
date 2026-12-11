package views

import (
	"encoding/json"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/jinhuang712/pmo/internal/index"
)

// goldenDir holds the golden sets.
var goldenDir = os.DirFS("testdata")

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

// The search gives the items that SQLite gave, in the same order, for every query of the golden sets,
// except the 6 glued CJK+ASCII run-4 queries in hand where matching spaced sub-runs intentionally improves on SQLite FTS5.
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
			got := search(rows, bodies, parseQuery(q.Text))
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

// A search finds words by prefix and runs of a language without spaces, and gives items of the same rank in the
// order of their IDs.
func TestSearch(t *testing.T) {
	rows := []index.Row{
		{ID: "cat", Title: "Merge the docs"},
		{ID: "ant", Title: "Other", Summary: "merge here"},
		{ID: "bee", Title: "合并 docs"},
		{ID: "dog", Title: "Nothing"},
		{ID: "eel", Title: "Merge the docs"},
	}
	bodies := map[string]string{"dog": "a merge in the body", "bee": "合并 merge", "fox": strings.Repeat("a", 40000)}
	rows = append(rows, index.Row{ID: "fox"})
	for text, want := range map[string][]string{
		"merge":                          {"cat", "eel", "ant", "bee", "dog"},
		"mer docs":                       {"cat", "eel", "bee"},
		"合并":                             {"bee"},
		"merge 合并":                       {"bee"},
		"nothing else":                   nil,
		"ᦰ":                              nil,
		strings.Repeat("a", 33000):       {"fox"},
		strings.Repeat("a", 32768):       {"fox"},
		strings.Repeat("a", 32767) + "b": nil,
	} {
		if got := search(rows, bodies, parseQuery(text)); !slices.Equal(got, want) {
			t.Errorf("%.20q: %v, want %v", text, got, want)
		}
	}
}

// A scan in parts finds what a scan in one finds, item by item.
func TestScanInPartsIsTheScanInOne(t *testing.T) {
	set := readGolden(t, "search_mixed.json")
	rows, bodies := set.items()
	items := make([]searchItem, len(rows))
	for i, r := range rows {
		items[i] = searchItem{id: r.ID, title: r.Title, summary: r.Summary, body: bodies[r.ID]}
	}
	ps := phrases([]string{"alpha", "be", "x86", "naïve"})
	one := scanIn(items, ps, 1)
	for _, parts := range []int{2, 7, len(items)} {
		got := scanIn(items, ps, parts)
		if !slices.Equal(got.size, one.size) || !slices.Equal(got.freq, one.freq) {
			t.Errorf("%d parts differ from one", parts)
		}
	}
}
