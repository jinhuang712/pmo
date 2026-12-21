package store

import (
	"regexp"
	"strings"
)

// refRe matches a reference to another item in a body.
var refRe = regexp.MustCompile(`\[\[([\p{Ll}\p{Lo}0-9]+(?:-[\p{Ll}\p{Lo}0-9]+)*)\]\]`)

// MapRefs replaces every reference [[id]] in a body with the result of fn(id).
// A reference inside a fenced code block or an inline code span is not a
// reference and stays as it is.
func MapRefs(body string, fn func(id string) string) string {
	return MapRefsFrom(body, 0, fn)
}

// MapRefsFrom replaces every reference [[id]] starting at or after byte offset start in body, preserving
// body[:start] byte-for-byte while respecting Markdown code blocks opened before start.
func MapRefsFrom(body string, start int, fn func(id string) string) string {
	if start < 0 {
		start = 0
	}
	if start >= len(body) || !strings.Contains(body[start:], "[[") {
		return body
	}
	spans := refRe.FindAllStringSubmatchIndex(body, -1)
	if len(spans) == 0 {
		return body
	}
	code := codeMask(body)
	var b strings.Builder
	last := 0
	for _, m := range spans {
		if m[0] < start || code[m[0]] {
			continue
		}
		b.WriteString(body[last:m[0]])
		b.WriteString(fn(body[m[2]:m[3]]))
		last = m[1]
	}
	if last == 0 {
		return body
	}
	b.WriteString(body[last:])
	return b.String()
}

// RefSpan is where a reference [[id]] stands in a body: its first byte, the byte after it and the ID.
type RefSpan struct {
	Start, End int
	ID         string
}

// RefSpans lists the references of a body in order, as MapRefs finds them: none inside code.
func RefSpans(body string) []RefSpan {
	var out []RefSpan
	if !strings.Contains(body, "[[") {
		return nil
	}
	code := codeMask(body)
	for _, m := range refRe.FindAllStringSubmatchIndex(body, -1) {
		if !code[m[0]] {
			out = append(out, RefSpan{Start: m[0], End: m[1], ID: body[m[2]:m[3]]})
		}
	}
	return out
}

// Mentions lists every ID that a body writes as a reference, also inside code, where it is no reference. It is a
// quick look for a reader that would leave a body alone when nothing in it can be a reference it cares about.
func Mentions(body string) []string {
	if !strings.Contains(body, "[[") {
		return nil
	}
	var out []string
	for _, m := range refRe.FindAllStringSubmatch(body, -1) {
		out = append(out, m[1])
	}
	return out
}

// Refs returns the distinct IDs a body refers to, in order of first use.
func Refs(body string) []string {
	var out []string
	seen := map[string]bool{}
	MapRefs(body, func(id string) string {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
		return ""
	})
	return out
}

// codeMask marks each byte of a body that lies in a fenced code block or an inline code span.
func codeMask(body string) []bool {
	mask := make([]bool, len(body))
	var fence FenceState
	paraStart := -1
	flush := func(end int) {
		if paraStart >= 0 {
			markSpans(body, paraStart, end, mask)
			paraStart = -1
		}
	}
	pos := 0
	for pos < len(body) {
		end := strings.IndexByte(body[pos:], '\n')
		next := len(body)
		if end >= 0 {
			end += pos
			next = end + 1
		} else {
			end = len(body)
		}
		line := body[pos:end]
		switch {
		case fence.Open:
			fence.Step(line)
			fill(mask, pos, next)
		case fence.Begin(line):
			flush(pos)
			fill(mask, pos, next)
		case strings.TrimSpace(line) == "":
			flush(pos)
		default:
			if paraStart < 0 {
				paraStart = pos
			}
		}
		pos = next
	}
	flush(len(body))
	return mask
}

func fill(mask []bool, from, to int) {
	for i := from; i < to; i++ {
		mask[i] = true
	}
}

// FenceState tracks a fenced code block: the fence character and its length.
type FenceState struct {
	Open bool
	char byte
	size int
}

// fenceOf reads a line that starts with a run of at least 3 backticks or tildes, indented by at most 3 spaces.
func fenceOf(line string) (char byte, size int, rest string) {
	trimmed := strings.TrimLeft(line, " ")
	if len(line)-len(trimmed) > 3 || trimmed == "" || (trimmed[0] != '`' && trimmed[0] != '~') {
		return 0, 0, ""
	}
	char = trimmed[0]
	for size < len(trimmed) && trimmed[size] == char {
		size++
	}
	if size < 3 {
		return 0, 0, ""
	}
	return char, size, trimmed[size:]
}

// Begin opens a fence when the line is an opening fence.
func (f *FenceState) Begin(line string) bool {
	char, size, rest := fenceOf(line)
	if size == 0 || (char == '`' && strings.Contains(rest, "`")) {
		return false
	}
	*f = FenceState{Open: true, char: char, size: size}
	return true
}

// Step closes the fence when the line is a closing fence.
func (f *FenceState) Step(line string) {
	char, size, rest := fenceOf(line)
	if size >= f.size && char == f.char && strings.TrimSpace(rest) == "" {
		f.Open = false
	}
}

// markSpans marks the inline code spans in body[from:to], one paragraph.
func markSpans(body string, from, to int, mask []bool) {
	for i := from; i < to; {
		switch body[i] {
		case '\\':
			i += 2
		case '`':
			n := runLen(body, i, to)
			closeAt := findRun(body, i+n, to, n)
			if closeAt < 0 {
				i += n
				continue
			}
			fill(mask, i, closeAt+n)
			i = closeAt + n
		default:
			i++
		}
	}
}

// runLen is the length of the run of backticks that starts at i.
func runLen(body string, i, to int) int {
	n := 0
	for i+n < to && body[i+n] == '`' {
		n++
	}
	return n
}

// findRun finds the next run of exactly n backticks at or after from.
func findRun(body string, from, to, n int) int {
	for i := from; i < to; {
		if body[i] != '`' {
			i++
			continue
		}
		m := runLen(body, i, to)
		if m == n {
			return i
		}
		i += m
	}
	return -1
}
