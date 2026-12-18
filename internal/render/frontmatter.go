package render

import (
	"bufio"
	"bytes"
	"io"
	"strings"

	"github.com/jinhuang712/pmo/internal/store"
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
	return IsGeneratedReader(bytes.NewReader(head))
}

// IsGeneratedReader stops at the first content line. Front matter can span
// many lines or contain a single line longer than Scanner's default buffer.
func IsGeneratedReader(r io.Reader) bool {
	lines := bufio.NewScanner(io.LimitReader(r, store.MaxFileBytes))
	lines.Buffer(nil, store.MaxFileBytes)
	nextContent := func() string {
		for lines.Scan() {
			if line := strings.TrimLeft(lines.Text(), " \t"); line != "" {
				return line
			}
		}
		return ""
	}
	first := nextContent()
	if strings.TrimRight(first, " \t") != "---" {
		return strings.HasPrefix(first, BannerStart)
	}
	for lines.Scan() {
		if strings.TrimRight(lines.Text(), " \t") == "---" {
			return strings.HasPrefix(nextContent(), BannerStart)
		}
	}
	return false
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
