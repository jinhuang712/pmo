package store

import (
	"strings"
	"unicode/utf8"
)

// weakWords are the English words that carry no meaning of their own at the end of an ID: articles, determiners,
// pronouns, prepositions, conjunctions and helping verbs. An ID that a cut leaves ending on one reads as a phrase
// broken off, such as harness-changelog-sessions-and-the.
var weakWords = setOf(`a an the this that these those its it his her their our your my some any every each no all both
either neither of in on at to for from with by into onto over under as than about after before between through
without within upon off out up via per against during and or but nor so yet if when while because until unless
whether where which who whom whose what how is are was were be been being has have had do does did can cannot
could will would shall should may might must not only just also very i we you he she they them us me him`)

// openers are the weak words that open a noun phrase. One of them followed by a single word, where the title goes
// on, leaves the phrase open, as jump-to-latest-shows-while-the-whole does.
var openers = setOf(`a an the this these those its his her their our your my some any every each no`)

func setOf(words string) map[string]bool {
	out := map[string]bool{}
	for w := range strings.FieldsSeq(words) {
		out[w] = true
	}
	return out
}

// weak reports whether a word of an ID carries no meaning at its end: a function word, or a lone Latin letter
// such as the s that an apostrophe leaves.
func weak(w string) bool {
	return weakWords[w] || (len(w) == 1 && w[0] >= 'a' && w[0] <= 'z')
}

// CutAtWord cuts an ID-like string to at most limit characters, at a hyphen when it can. A cut ID ends on a word
// that carries meaning: the words a cut leaves dangling, a function word or a lone letter at the end and a noun
// phrase opened by an article whose noun was cut off, are dropped, as long as at least half of the limit is left.
// A string within the limit is never changed, so a title that fits keeps all of its words.
func CutAtWord(s string, limit int) string {
	if limit <= 0 {
		return ""
	}
	if utf8.RuneCountInString(s) <= limit {
		return s
	}
	words := strings.Split(s, "-")
	n, size := 0, -1
	for n < len(words) && size+1+utf8.RuneCountInString(words[n]) <= limit {
		size += 1 + utf8.RuneCountInString(words[n])
		n++
	}
	if n == 0 {
		return string([]rune(s)[:limit])
	}
	return strings.Join(endOnMeaning(words, n, limit/2), "-")
}

// endOnMeaning gives the first n words of an ID that was cut after them, less the words the cut leaves dangling.
// It drops less, and in the end nothing, when dropping would leave fewer than floor characters.
func endOnMeaning(words []string, n, floor int) []string {
	kept := words[:n]
	tries := [][]string{trimWeak(kept), kept}
	if n >= 3 && openers[kept[n-2]] && !weak(words[n]) {
		tries = append([][]string{trimWeak(kept[:n-2])}, tries...)
	}
	for _, t := range tries[:len(tries)-1] {
		if utf8.RuneCountInString(strings.Join(t, "-")) >= floor {
			return t
		}
	}
	return kept
}

// trimWeak drops the weak words at the end of an ID, keeping at least one word.
func trimWeak(words []string) []string {
	for len(words) > 1 && weak(words[len(words)-1]) {
		words = words[:len(words)-1]
	}
	return words
}
