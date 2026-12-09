package views

// matcher looks for the phrases of a query in the columns of items, the way SQLite's FTS5 finds a quoted prefix:
// a phrase is the tokens of a word of the query, each one exact but the last, which is a prefix, at positions that
// follow each other in one column. It counts the tokens of each column on the way, since the rank needs them.
type matcher struct {
	phrases [][]string
	// want holds the first bytes of the tokens of the phrases: a token of the text that starts with another byte
	// matches none of them and is counted without being folded.
	want [256]bool
	// ends[j][k] is the last position at which the first k+1 tokens of phrase j were found in a row.
	ends [][]int
	buf  []byte
}

// noPos is no position, nor the one before the first.
const noPos = -2

func newMatcher(phrases [][]string) *matcher {
	m := &matcher{phrases: phrases, ends: make([][]int, len(phrases))}
	for j, p := range phrases {
		m.ends[j] = make([]int, len(p))
		for _, t := range p {
			m.want[t[0]] = true
		}
	}
	return m
}

// item scans the title, the summary and the body of an item: it adds the weight of the column to freq[j] for each
// instance of phrase j, and gives the number of tokens of the item.
func (m *matcher) item(it searchItem, freq []float64) int {
	return m.column(it.title, titleWeight, freq) + m.column(it.summary, summaryWeight, freq) +
		m.column(it.body, bodyWeight, freq)
}

// column scans one column, and gives its number of tokens.
func (m *matcher) column(s string, weight float64, freq []float64) int {
	for _, e := range m.ends {
		for k := range e {
			e[k] = noPos
		}
	}
	pos := 0
	for i := 0; ; pos++ {
		start, first, ok := tokenStart(s, i)
		if !ok {
			return pos
		}
		i = tokenEnd(s, start)
		if m.want[first] {
			m.buf = foldToken(m.buf[:0], s[start:i])
			m.match(pos, weight, freq)
		}
	}
}

// match takes the token in buf, at position pos, for each token of each phrase. The tokens of a phrase are looked
// at from its last, so that ends holds the positions before pos when it is read.
func (m *matcher) match(pos int, weight float64, freq []float64) {
	for j, p := range m.phrases {
		e, last := m.ends[j], len(p)-1
		for k := last; k >= 0; k-- {
			if k > 0 && e[k-1] != pos-1 || !m.matches(p[k], last-k) {
				continue
			}
			e[k] = pos
			if k == last {
				freq[j] += weight
			}
		}
	}
}

// matches reports whether the token in buf is the token t of a phrase, which has after tokens after t: the last
// token of a phrase is a prefix, and the ones before it are whole.
func (m *matcher) matches(t string, after int) bool {
	if after == 0 {
		return len(m.buf) >= len(t) && string(m.buf[:len(t)]) == t
	}
	return string(m.buf) == t
}
