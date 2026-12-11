package engine

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/jinhuang712/pmo/internal/store"
)

// mdDoc is a Markdown file read as a doc, or as a page when it has no title heading.
type mdDoc struct {
	page     bool
	title    string
	lead     string // the text before the title, for a doc
	body     string
	sections []mdSection
	// notes say what was changed to fit a doc: a second heading of level 1 becomes a section.
	notes []string
}

// mdSection is a heading and the text under it, up to the next heading.
type mdSection struct {
	level int // 2 to 6
	title string
	body  string
}

// mdLine is a line of the file, and the heading it is when it is one.
type mdLine struct {
	text    string
	heading bool
	level   int
	title   string
}

var (
	headingRe       = regexp.MustCompile(`^ {0,3}(#{1,6})(?:[ \t]+(.*))?$`)
	closingHashesRe = regexp.MustCompile(`[ \t]+#+$`)
)

// untitled is the title of a heading that has no text.
const untitled = "Untitled"

// parseMarkdown reads ATX headings. A heading inside a fenced code block, or inside front matter, is text.
//
//   - A file with a heading of level 1 is a doc with that title. The text before the heading is its lead, and
//     the text after it, up to the next heading, is its body. A second heading of level 1 is a section.
//   - A file with no heading of level 1 is a page named fallback. The text before the first heading is its body,
//     and the shallowest heading level that it has is level 2.
//
// Bodies are kept as they are, apart from the empty lines at both ends.
func parseMarkdown(text, fallback string) mdDoc {
	lines := scanLines(text)
	first := -1
	for i, l := range lines {
		if l.heading && l.level == 1 {
			first = i
			break
		}
	}
	if first < 0 {
		return readPage(lines, fallback)
	}
	doc := mdDoc{title: lines[first].title, lead: joinText(lines[:first])}
	doc.body, doc.sections, doc.notes = collect(lines, first+1, func(l mdLine) int { return max(l.level, 2) })
	return doc
}

func readPage(lines []mdLine, fallback string) mdDoc {
	shallowest := 7
	for _, l := range lines {
		if l.heading {
			shallowest = min(shallowest, l.level)
		}
	}
	doc := mdDoc{page: true, title: fallback}
	doc.body, doc.sections, doc.notes = collect(lines, 0, func(l mdLine) int { return l.level - shallowest + 2 })
	return doc
}

// collect reads the text from a line on: the text before the first heading, and the sections. Level says
// which level a heading gets. A second heading of level 1 in a doc is noted, since it changes level.
func collect(lines []mdLine, from int, level func(mdLine) int) (string, []mdSection, []string) {
	var body []mdLine
	var sections []mdSection
	var texts [][]mdLine
	var notes []string
	for i := from; i < len(lines); i++ {
		l := lines[i]
		switch {
		case !l.heading && len(sections) == 0:
			body = append(body, l)
		case !l.heading:
			texts[len(texts)-1] = append(texts[len(texts)-1], l)
		default:
			sections = append(sections, mdSection{level: level(l), title: l.title})
			texts = append(texts, nil)
			if l.level == 1 && from > 0 {
				notes = append(notes, fmt.Sprintf("line %d: a second heading of level 1, %q, became a section, since a doc has one title", i+1, l.title))
			}
		}
	}
	for i := range sections {
		sections[i].body = joinText(texts[i])
	}
	return joinText(body), sections, notes
}

func joinText(lines []mdLine) string {
	texts := make([]string, len(lines))
	for i, l := range lines {
		texts[i] = l.text
	}
	return store.NormalizeBody(strings.Join(texts, "\n"))
}

// scanLines marks the headings of a text.
func scanLines(text string) []mdLine {
	raw := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	frontEnd := frontMatterEnd(raw)
	var fence store.FenceState
	out := make([]mdLine, len(raw))
	for i, line := range raw {
		out[i] = mdLine{text: line}
		switch {
		case i <= frontEnd:
		case fence.Open:
			fence.Step(line)
		case fence.Begin(line):
		default:
			if m := headingRe.FindStringSubmatch(line); m != nil {
				out[i].heading, out[i].level, out[i].title = true, len(m[1]), headingText(m[2])
			}
		}
	}
	return out
}

// frontMatterEnd is the index of the line that closes the front matter of a file, or -1 when it has none.
func frontMatterEnd(lines []string) int {
	start := 0
	for start < len(lines) && strings.TrimSpace(lines[start]) == "" {
		start++
	}
	if start >= len(lines) || strings.TrimRight(lines[start], " \t") != "---" {
		return -1
	}
	for end := start + 1; end < len(lines); end++ {
		if strings.TrimRight(lines[end], " \t") == "---" {
			return end
		}
	}
	return -1
}

// headingText is the text of a heading without its closing run of hash characters.
func headingText(raw string) string {
	t := strings.TrimRight(raw, " \t")
	if strings.Trim(t, "#") == "" {
		return untitled
	}
	t = strings.TrimSpace(closingHashesRe.ReplaceAllString(t, ""))
	if t == "" {
		return untitled
	}
	return t
}
