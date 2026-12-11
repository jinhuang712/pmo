package store

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// ID length limits.
const (
	MinIDLen = 2
	MaxIDLen = 40
)

// IDRules says in words what an ID may be.
const IDRules = "an ID is 2 to 40 characters: lowercase letters (or caseless scripts such as CJK), digits and single hyphens, starting with a letter and not ending with a hyphen"

// isIDLetter reports whether r may appear as a letter in an ID: ASCII lowercase a-z or a non-Latin lowercase/caseless letter.
func isIDLetter(r rune) bool {
	if r >= 'a' && r <= 'z' {
		return true
	}
	return unicode.IsLetter(r) && !unicode.Is(unicode.Latin, r) && r == unicode.ToLower(r)
}

// ValidID reports whether s is a well-formed ID.
func ValidID(s string) bool {
	n := utf8.RuneCountInString(s)
	if n < MinIDLen || n > MaxIDLen {
		return false
	}
	prevHyphen := false
	for i, r := range s {
		switch {
		case i == 0:
			if !isIDLetter(r) {
				return false
			}
		case isIDLetter(r) || (r >= '0' && r <= '9'):
			prevHyphen = false
		case r == '-' && !prevHyphen && i < len(s)-1:
			prevHyphen = true
		default:
			return false
		}
	}
	return true
}

// Slug makes an ID from a title: lowercase, accents dropped, every run of characters
// that are not valid ID letters or digits becomes one hyphen, hyphens are trimmed at both ends, and a long
// result is cut at a word to at most MaxIDLen characters. It reports false when
// the result is not a valid ID, for example when the title has no letters
// or starts with a digit.
func Slug(title string) (string, bool) {
	s := CutAtWord(Words(title), MaxIDLen)
	return s, ValidID(s)
}

// Words makes the words of a title lowercase and drops their accents, and joins them with single hyphens: every run of
// characters outside ID letters and 0-9 is one hyphen, and none stands at either end.
func Words(title string) string {
	var b strings.Builder
	pendingHyphen := false
	for _, r := range strings.ToLower(title) {
		s, ok := plainLetter(r)
		if !ok {
			pendingHyphen = true
			continue
		}
		if s == "" {
			continue
		}
		if pendingHyphen && b.Len() > 0 {
			b.WriteByte('-')
		}
		pendingHyphen = false
		b.WriteString(s)
	}
	return b.String()
}

// CutAtWord cuts an ID-like string to at most limit characters, at a hyphen when it can.
func CutAtWord(s string, limit int) string {
	if limit <= 0 {
		return ""
	}
	rs := []rune(s)
	if len(rs) <= limit {
		return s
	}
	if rs[limit] == '-' {
		return string(rs[:limit])
	}
	for i := limit - 1; i > 0; i-- {
		if rs[i] == '-' {
			return string(rs[:i])
		}
	}
	return string(rs[:limit])
}
