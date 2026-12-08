package store

import (
	"regexp"
	"strings"
)

// ID length limits.
const (
	MinIDLen = 2
	MaxIDLen = 40
)

// IDRules says in words what an ID may be.
const IDRules = "an ID is 2 to 40 characters: lowercase letters, digits and single hyphens, starting with a letter and not ending with a hyphen"

var idRe = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)

// ValidID reports whether s is a well-formed ID.
func ValidID(s string) bool {
	return len(s) >= MinIDLen && len(s) <= MaxIDLen && idRe.MatchString(s)
}

// Slug makes an ID from a title: lowercase, accents dropped, every run of characters
// that are then outside a-z and 0-9 becomes one hyphen, hyphens are trimmed at both ends, and a long
// result is cut at a word to at most MaxIDLen characters. It reports false when
// the result is not a valid ID, for example when the title has no Latin letters
// or starts with a digit.
func Slug(title string) (string, bool) {
	s := CutAtWord(Words(title), MaxIDLen)
	return s, ValidID(s)
}

// Words makes the words of a title lowercase and drops their accents, and joins them with single hyphens: every run of
// characters that are then outside a-z and 0-9 is one hyphen, and none stands at either end.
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
	if len(s) <= limit {
		return s
	}
	if s[limit] == '-' {
		return s[:limit]
	}
	if i := strings.LastIndexByte(s[:limit], '-'); i > 0 {
		return s[:i]
	}
	return s[:limit]
}
