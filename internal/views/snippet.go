package views

import (
	"slices"
	"strings"
	"unicode"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/order"
	"github.com/jinhuang712/pmo/internal/store"
)

// The size of a snippet, in words, and how many of them come before the first match; and the longest word that is
// shown whole, and how much of a longer one is shown around the match.
const (
	snippetWords   = 12
	wordsBefore    = 4
	longWord       = 60
	runesBefore    = 20
	runesAfter     = 40
	openMatch      = "«"
	closeMatch     = "»"
	snippetElision = "…"
)

// snippet shows where the words stand in an item: about 12 words around the first match, with the matches in «».
// The summary is looked at first, then the note, the body, and last the title, which the line above it already shows.
func snippet(q query, r index.Row, body string) string {
	for _, text := range []string{r.Summary, r.Note, body, r.Title} {
		if s, ok := snippetOf(q, text); ok {
			return s
		}
	}
	return ""
}

// snippetOf cuts the snippet out of a text, and reports whether the text holds a match.
func snippetOf(q query, text string) (string, bool) {
	tokens := strings.Fields(text)
	marks := make([][]span, len(tokens))
	first := -1
	for i, t := range tokens {
		marks[i] = matches(q, []rune(t))
		if first < 0 && len(marks[i]) > 0 {
			first = i
		}
	}
	if first < 0 {
		return "", false
	}
	start := max(0, first-wordsBefore)
	end := min(len(tokens), start+snippetWords)
	start = max(0, end-snippetWords)
	parts := make([]string, 0, end-start)
	for i := start; i < end; i++ {
		parts = append(parts, q.snippetToken(tokens[i], marks[i]))
	}
	out := strings.Join(parts, " ")
	if start > 0 {
		out = snippetElision + out
	}
	if end < len(tokens) {
		out += snippetElision
	}
	return out, true
}

// Resolve a reference before highlighting or shortening can split its ID.
// Search and ranking still use the original text, even for an ID-only hit.
func (q query) snippetToken(token string, marks []span) string {
	if q.names == nil || !strings.Contains(token, "[[") {
		return wrapToken([]rune(token), marks)
	}
	var b strings.Builder
	at := 0
	write := func(s string) {
		runes := []rune(s)
		b.WriteString(wrapToken(runes, matches(q, runes)))
	}
	for _, ref := range store.RefSpans(token) {
		write(token[at:ref.Start])
		title := "a missing item"
		if item, found, _ := q.names.Get(ref.ID); found {
			title = item.Title
		}
		if len(matches(q, []rune(ref.ID))) > 0 {
			title = openMatch + title + closeMatch
		}
		b.WriteString(title)
		at = ref.End
	}
	write(token[at:])
	return b.String()
}

// span is a stretch of a word, from the rune at from to the one before to.
type span struct{ from, to int }

// matches finds the stretches of a word that the query is: a piece of letters and digits that starts with
// one of the words, and every place where one of the runs stands.
func matches(q query, word []rune) []span {
	lower := make([]rune, len(word))
	for i, r := range word {
		lower[i] = unicode.ToLower(r)
	}
	var out []span
	for from := 0; from < len(lower); {
		if !isPiece(lower[from]) {
			from++
			continue
		}
		to := from
		for to < len(lower) && isPiece(lower[to]) {
			to++
		}
		if slices.ContainsFunc(q.words, func(w string) bool { return strings.HasPrefix(string(lower[from:to]), w) }) {
			out = append(out, span{from, to})
		}
		from = to
	}
	for _, run := range q.runs {
		out = append(out, occurrences(lower, []rune(run))...)
	}
	return mergeSpans(out)
}

// isPiece reports whether a character belongs to a piece of letters and digits that a space or a mark ends.
func isPiece(r rune) bool { return (unicode.IsLetter(r) || unicode.IsDigit(r)) && !isUnspaced(r) }

func occurrences(text, run []rune) []span {
	var out []span
	for i := 0; i+len(run) <= len(text); i++ {
		if slices.Equal(text[i:i+len(run)], run) {
			out = append(out, span{i, i + len(run)})
		}
	}
	return out
}

func mergeSpans(in []span) []span {
	order.By(in, func(a, b span) int { return a.from - b.from })
	var out []span
	for _, s := range in {
		if n := len(out); n > 0 && s.from <= out[n-1].to {
			out[n-1].to = max(out[n-1].to, s.to)
			continue
		}
		out = append(out, s)
	}
	return out
}

// wrapToken writes a word with its matches in «». A word that is very long is cut around its first match.
func wrapToken(word []rune, marks []span) string {
	from, to := 0, len(word)
	if len(word) > longWord && len(marks) > 0 {
		from, to = max(0, marks[0].from-runesBefore), min(len(word), marks[0].from+runesAfter)
	}
	var b strings.Builder
	if from > 0 {
		b.WriteString(snippetElision)
	}
	at := from
	for _, m := range marks {
		if m.to <= from || m.from >= to {
			continue
		}
		b.WriteString(string(word[at:max(at, m.from)]))
		b.WriteString(openMatch + string(word[max(m.from, at):min(m.to, to)]) + closeMatch)
		at = min(m.to, to)
	}
	b.WriteString(string(word[at:to]))
	if to < len(word) {
		b.WriteString(snippetElision)
	}
	return b.String()
}
