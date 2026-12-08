package render

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// asText writes a title or a summary into Markdown so that it reads as it was typed: "pmo set <id>" keeps its <id>,
// and "2 * 3 * 4" its stars. A part between backticks stays code, as on the dashboard.
func asText(s string) string { return escape(s, "") }

// asLabel is asText for the name of a link, where a bracket would end the name.
func asLabel(s string) string { return escape(s, "[]") }

// escape puts a backslash before every character that would do something in Markdown, and before those in more.
func escape(s, more string) string {
	var b strings.Builder
	last := rune(' ')
	for s != "" {
		if n := codeSpan(s); n > 0 {
			b.WriteString(s[:n])
			s, last = s[n:], '`'
			continue
		}
		r, n := utf8.DecodeRuneInString(s)
		if strings.ContainsRune(more, r) || isMarkup(last, s) {
			b.WriteByte('\\')
		}
		b.WriteString(s[:n])
		s, last = s[n:], r
	}
	return b.String()
}

// codeSpan is the length of the code span that s starts with, or 0.
func codeSpan(s string) int {
	ticks := len(s) - len(strings.TrimLeft(s, "`"))
	if ticks == 0 {
		return 0
	}
	if end := strings.Index(s[ticks:], s[:ticks]); end > 0 {
		return ticks + end + ticks
	}
	return 0
}

// isMarkup reports whether the first character of s would do something in Markdown. last is the character before it.
func isMarkup(last rune, s string) bool {
	switch s[0] {
	case '\\', '*', '<', '`':
		return true
	case '[':
		return strings.Contains(s, "](")
	case '_':
		// inside a word, such as snake_case, it is a character like any other
		next, _ := utf8.DecodeRuneInString(s[1:])
		return !inWord(last) || !inWord(next)
	case '~':
		return strings.Contains(s[1:], "~") || last == '~'
	case '&':
		return entity(s[1:])
	case '#':
		// at the end of a heading it is taken for a mark that closes it
		return last == ' ' && strings.Trim(s, "#") == ""
	}
	return false
}

func inWord(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

// entity reports whether what follows an ampersand makes it a character reference, such as "amp;".
func entity(s string) bool {
	name, _, ok := strings.Cut(s, ";")
	return ok && name != "" && !strings.ContainsFunc(name, func(r rune) bool { return !inWord(r) && r != '#' })
}

// heading is the heading of an item with its anchor. The anchor stands above it: a page that jumps to an anchor puts it
// at the top, and the bar that GitHub keeps there would hide a heading that stands over its anchor.
func heading(level int, title, id string) string {
	return `<a id="` + id + `"></a>` + "\n" + strings.Repeat("#", level) + " " + title
}
