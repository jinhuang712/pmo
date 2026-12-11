package views

import "unicode/utf8"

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

// item scans the title, the summary, the note and the body of an item: it adds the weight of the column to freq[j]
// for each instance of phrase j, and gives the number of tokens of the item.
func (m *matcher) item(it searchItem, freq []float64) int {
	return m.column(it.title, titleWeight, freq) + m.column(it.summary, summaryWeight, freq) +
		m.column(it.note, bodyWeight, freq) + m.column(it.body, bodyWeight, freq)
}

// column scans one column, and gives its number of tokens. It counts SQLite tokens identically for BM25 lengths
// while matching spaced-word sub-runs inside glued mixed CJK+ASCII tokens (such as "中文API").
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
		m.matchToken(s[start:i], first, pos, weight, freq)
	}
}

func (m *matcher) matchToken(tok string, first byte, pos int, weight float64, freq []float64) {
	if !hasUnspaced(tok) {
		if m.want[first] {
			m.buf = foldToken(m.buf[:0], tok)
			m.match(pos, weight, freq)
		}
		return
	}
	for i := 0; i < len(tok); {
		subStart, subEnd, subFirst, ok := nextWordSubRun(tok, i)
		if !ok {
			return
		}
		i = subEnd
		if m.want[subFirst] {
			m.buf = foldToken(m.buf[:0], tok[subStart:subEnd])
			m.match(pos, weight, freq)
		}
	}
}

func hasUnspaced(s string) bool {
	for i := 0; i < len(s); {
		if s[i] < utf8.RuneSelf {
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if isUnspaced(r) {
			return true
		}
		i += size
	}
	return false
}

func nextWordSubRun(s string, i int) (start, end int, first byte, ok bool) {
	for i < len(s) {
		if c := s[i]; c < utf8.RuneSelf {
			if asciiClass(c) == classToken {
				start, first, ok = i, foldASCII(c), true
				i++
				break
			}
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if classOf(r) == classToken && !isUnspaced(r) {
			var b [utf8.UTFMax]byte
			utf8.EncodeRune(b[:], foldChar(r))
			start, first, ok = i, b[0], true
			i += size
			break
		}
		i += size
	}
	if !ok {
		return 0, 0, 0, false
	}
	return start, wordSubRunEnd(s, i), first, true
}

func wordSubRunEnd(s string, i int) int {
	for i < len(s) {
		if c := s[i]; c < utf8.RuneSelf {
			if asciiClass(c) != classToken {
				return i
			}
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if classOf(r) == classSeparator || isUnspaced(r) {
			return i
		}
		i += size
	}
	return i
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
