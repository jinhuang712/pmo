package views

import (
	"cmp"
	"math"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/order"
)

// searchItem is the text of an item that a search looks through.
type searchItem struct{ id, title, summary, note, body string }

// The constants of bm25, as SQLite's FTS5 sets them, and the IDF that a phrase in most items is given instead of
// one of 0 or less.
const (
	bm25K1     = 1.2
	bm25B      = 0.75
	bm25MinIDF = 1e-6
	bm25Half   = 0.5
)

// What a run in the title and a run in the summary add to the score of an item, when the query has no words.
const (
	titleRunScore   = 2
	summaryRunScore = 1
)

// scanBytes is about how much text one goroutine scans, and a store with less is scanned on one. A pass over 700 kB
// takes 1.9 ms on one core and 0.4 ms on twelve, and parts of 64 kB gave `pmo find` its best time, against parts of
// 32 kB and of 256 kB.
const scanBytes = 64 << 10

// search finds the items that hold every word and every run of the query, best first, and gives their IDs. The
// words are ranked by bm25 with the title above the summary above the body, and items of the same rank come in
// the order of their IDs. A query of runs alone ranks an item with a run in its title before one with it in its
// summary, and before one with it in its body.
func search(rows []index.Row, bodies map[string]string, q query) []string {
	items := make([]searchItem, len(rows))
	for i, r := range rows {
		items[i] = searchItem{id: r.ID, title: r.Title, summary: r.Summary, note: r.Note, body: bodies[r.ID]}
	}
	order.By(items, func(a, b searchItem) int { return strings.Compare(a.id, b.id) })
	var nums []int
	if len(q.words) == 0 {
		nums = byRuns(items, q.runs)
	} else {
		nums = slices.DeleteFunc(byWords(items, q.words), func(n int) bool { return !holdsRuns(items[n], q.runs) })
	}
	ids := make([]string, len(nums))
	for i, n := range nums {
		ids[i] = items[n].id
	}
	return ids
}

// phrases cuts each word of the query into its tokens, as SQLite does. A word can make several tokens, or none
// where SQLite parts a letter that Go does not, and a word of no tokens is left out of the query.
func phrases(words []string) [][]string {
	var out [][]string
	for _, w := range words {
		if t := tokens(w); len(t) > 0 {
			out = append(out, t)
		}
	}
	return out
}

// scanned is what a scan of the items found: the tokens of each item, and the weighted instances of each phrase in
// each item, item by item.
type scanned struct {
	size []int
	freq []float64
}

// byWords finds the items that hold every word, best first, as SQLite's FTS5 ranks a match of quoted prefixes by
// bm25 with the weights of the columns: the same steps as fts5Bm25Function. A query whose words make no tokens finds
// nothing.
func byWords(items []searchItem, words []string) []int {
	ps := phrases(words)
	if len(ps) == 0 || len(items) == 0 {
		return nil
	}
	s := scan(items, ps)
	idf, avgdl := s.idf(len(ps)), s.avgdl()
	type ranked struct {
		num  int
		rank float64
	}
	var hits []ranked
	for num := range items {
		if freq := s.freq[num*len(ps) : (num+1)*len(ps)]; !slices.Contains(freq, 0) {
			hits = append(hits, ranked{num, bm25(freq, idf, float64(s.size[num]), avgdl)})
		}
	}
	order.By(hits, func(a, b ranked) int { return cmp.Or(cmp.Compare(a.rank, b.rank), cmp.Compare(a.num, b.num)) })
	nums := make([]int, len(hits))
	for i, h := range hits {
		nums[i] = h.num
	}
	return nums
}

// scan looks for the phrases in every item, on several goroutines when the text is large.
func scan(items []searchItem, ps [][]string) scanned {
	text := 0
	for _, it := range items {
		text += len(it.title) + len(it.summary) + len(it.note) + len(it.body)
	}
	return scanIn(items, ps, min(runtime.GOMAXPROCS(0), 1+text/scanBytes, len(items)))
}

// scanIn looks for the phrases in every item, with the items cut in parts, each scanned on a goroutine of its own.
func scanIn(items []searchItem, ps [][]string, parts int) scanned {
	s := scanned{size: make([]int, len(items)), freq: make([]float64, len(items)*len(ps))}
	var wg sync.WaitGroup
	for p := range parts {
		lo, hi := p*len(items)/parts, (p+1)*len(items)/parts
		wg.Go(func() {
			m := newMatcher(ps)
			for num := lo; num < hi; num++ {
				s.size[num] = m.item(items[num], s.freq[num*len(ps):(num+1)*len(ps)])
			}
		})
	}
	wg.Wait()
	return s
}

// idf gives the inverse document frequency of each phrase, from the number of items that hold it.
func (s scanned) idf(nPhrases int) []float64 {
	rows := len(s.size)
	idf := make([]float64, nPhrases)
	for j := range idf {
		hits := 0
		for num := range rows {
			if s.freq[num*nPhrases+j] > 0 {
				hits++
			}
		}
		idf[j] = math.Log((float64(rows-hits) + bm25Half) / (float64(hits) + bm25Half))
		if idf[j] <= 0 {
			idf[j] = bm25MinIDF
		}
	}
	return idf
}

// avgdl is the average number of tokens of an item.
func (s scanned) avgdl() float64 {
	tokens := 0
	for _, n := range s.size {
		tokens += n
	}
	return float64(tokens) / float64(len(s.size))
}

// bm25 is the rank of an item, the lower the better, in the steps of fts5Bm25Function of SQLite as modernc.org/sqlite
// runs it: each product is rounded before it is added, so that no fused multiply and add makes the rank differ in
// its last bit, and an item of the same words gets the same rank as there.
func bm25(freq, idf []float64, size, avgdl float64) float64 {
	k1, b := bm25K1, bm25B
	score := 0.0
	for j, f := range freq {
		score += float64(idf[j] * (float64(f*(k1+1)) / (f + float64(k1*(1-b+float64(b*size)/avgdl)))))
	}
	return float64(-1 * score)
}

// byRuns finds the items that hold every run, when the query has no words: an item scores 2 for each run in its
// title and 1 for each in its summary, the higher the better.
func byRuns(items []searchItem, runs []string) []int {
	type scored struct{ num, score int }
	var hits []scored
	for num, it := range items {
		if holdsRuns(it, runs) {
			hits = append(hits, scored{num, runScore(it, runs)})
		}
	}
	slices.SortStableFunc(hits, func(a, b scored) int { return cmp.Compare(b.score, a.score) })
	nums := make([]int, len(hits))
	for i, h := range hits {
		nums[i] = h.num
	}
	return nums
}

// holdsRuns reports whether an item holds every run in one of its columns. A run is of characters that have no
// case, so that the text needs no lowering to be compared.
func holdsRuns(it searchItem, runs []string) bool {
	for _, run := range runs {
		if !strings.Contains(it.title, run) && !strings.Contains(it.summary, run) &&
			!strings.Contains(it.note, run) && !strings.Contains(it.body, run) {
			return false
		}
	}
	return true
}

// runScore is what the runs in the title and in the summary of an item add up to.
func runScore(it searchItem, runs []string) int {
	score := 0
	for _, run := range runs {
		if strings.Contains(it.title, run) {
			score += titleRunScore
		}
		if strings.Contains(it.summary, run) {
			score += summaryRunScore
		}
	}
	return score
}
