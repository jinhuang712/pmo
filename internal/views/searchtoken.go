package views

import (
	"sort"
	"unicode/utf8"
)

// The classes of a code point in a text, as SQLite's tokenizer unicode61 sees it: a separator parts tokens, a token
// character starts or goes on with a token, and a mark goes on with a token but is dropped from it and starts none.
const (
	classSeparator charClass = iota
	classToken
	classMark
)

// charClass is the class of a code point.
type charClass uint8

// charRun is a run of code points of one class: see charRuns.
type charRun struct {
	start rune
	class charClass
}

// maxTokenBytes is the longest token that SQLite keeps, in bytes, in the text and in the query alike: a longer one
// is cut, even in the middle of a character.
const maxTokenBytes = 32768

// asciiLower is what an uppercase ASCII letter adds to become lowercase.
const asciiLower = 'a' - 'A'

// foldRun is a run of code points that fold to another: see foldRuns.
type foldRun struct {
	lo, hi rune
	stride rune
	to     rune
	shift  bool
}

// classOf gives the class of a code point.
func classOf(r rune) charClass {
	if r < utf8.RuneSelf {
		return asciiClass(r)
	}
	i := sort.Search(len(charRuns), func(i int) bool { return charRuns[i].start > r }) - 1
	return charRuns[i].class
}

// asciiClass gives the class of an ASCII character: only letters and digits make tokens.
func asciiClass[C byte | rune](c C) charClass {
	if c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' {
		return classToken
	}
	return classSeparator
}

// foldASCII folds an ASCII character to lowercase.
func foldASCII(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + asciiLower
	}
	return c
}

// foldChar folds a token character: to lowercase, and without its diacritics.
func foldChar(r rune) rune {
	if r >= 'A' && r <= 'Z' {
		return r + asciiLower
	}
	if r < utf8.RuneSelf {
		return r
	}
	i := sort.Search(len(foldRuns), func(i int) bool { return foldRuns[i].hi >= r })
	if i == len(foldRuns) || foldRuns[i].lo > r || (r-foldRuns[i].lo)%foldRuns[i].stride != 0 {
		return r
	}
	if foldRuns[i].shift {
		return r + foldRuns[i].to
	}
	return foldRuns[i].to
}

// tokenStart finds the next token of s from i. It gives the start of the token, the first byte of its folded form,
// and false when s holds no more tokens.
func tokenStart(s string, i int) (int, byte, bool) {
	for i < len(s) {
		if c := s[i]; c < utf8.RuneSelf {
			if asciiClass(c) == classToken {
				return i, foldASCII(c), true
			}
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if classOf(r) == classToken {
			var first [utf8.UTFMax]byte
			utf8.EncodeRune(first[:], foldChar(r))
			return i, first[0], true
		}
		i += size
	}
	return i, 0, false
}

// tokenEnd finds the end of the token that starts at i.
func tokenEnd(s string, i int) int {
	for i < len(s) {
		if c := s[i]; c < utf8.RuneSelf {
			if asciiClass(c) != classToken {
				return i
			}
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if classOf(r) == classSeparator {
			return i
		}
		i += size
	}
	return i
}

// foldToken appends the folded form of the token s, which runs to its end, to buf, cut to maxTokenBytes.
func foldToken(buf []byte, s string) []byte {
	for i := 0; i < len(s); {
		if c := s[i]; c < utf8.RuneSelf {
			buf = append(buf, foldASCII(c))
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if classOf(r) == classToken {
			buf = utf8.AppendRune(buf, foldChar(r))
		}
		i += size
	}
	return buf[:min(len(buf), maxTokenBytes)]
}

// tokens cuts a text into its folded tokens, as SQLite cuts a text or a word of a query.
func tokens(s string) []string {
	var out []string
	var buf []byte
	for i := 0; ; {
		start, _, ok := tokenStart(s, i)
		if !ok {
			return out
		}
		i = tokenEnd(s, start)
		buf = foldToken(buf[:0], s[start:i])
		out = append(out, string(buf))
	}
}
