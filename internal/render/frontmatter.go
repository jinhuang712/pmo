package render

import (
	"bytes"
	"strings"
)

// frontMatter splits a text whose first non-empty line is "---" and that has another such line: the block
// from the first to the second, and what follows it. It reports false when the text has no front matter.
func frontMatter(text string) (block, rest string, ok bool) {
	lines := strings.Split(text, "\n")
	start := 0
	for start < len(lines) && strings.TrimSpace(lines[start]) == "" {
		start++
	}
	if start >= len(lines) || strings.TrimRight(lines[start], " \t") != "---" {
		return "", "", false
	}
	for end := start + 1; end < len(lines); end++ {
		if strings.TrimRight(lines[end], " \t") == "---" {
			return strings.Join(lines[start:end+1], "\n"), strings.Join(lines[end+1:], "\n"), true
		}
	}
	return "", "", false
}

// IsGenerated reports whether the start of a file is the comment of a generated doc: at the very top, or right
// after a block of front matter.
func IsGenerated(head []byte) bool {
	text := string(bytes.TrimLeft(head, " \t\r\n"))
	if strings.HasPrefix(text, BannerStart) {
		return true
	}
	_, rest, ok := frontMatter(text)
	return ok && strings.HasPrefix(strings.TrimLeft(rest, " \t\r\n"), BannerStart)
}

// withBanner puts the comment of a generated doc before the text of a doc, or after its front matter when it has one.
func (g *gen) withBanner(text string) []string {
	if block, rest, ok := frontMatter(text); ok {
		out := []string{block + "\n" + Banner}
		if rest = strings.Trim(rest, "\n"); strings.TrimSpace(rest) != "" {
			out = append(out, g.expandRefs(rest))
		}
		return out
	}
	if text == "" {
		return []string{Banner}
	}
	return []string{Banner, g.expandRefs(text)}
}
