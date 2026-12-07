package cli

import (
	"regexp"
	"strings"

	"github.com/jinhuang712/pmo/internal/store"
)

// mdDoc is a Markdown file read as a doc: a title, a body and sections.
type mdDoc struct {
	title    string
	body     string
	sections []mdSection
}

// mdSection is a heading and the text under it, up to the next heading.
type mdSection struct {
	level int // 2 to 6; a level 1 heading after the title counts as 2
	title string
	body  string
}

var headingRe = regexp.MustCompile(`^ {0,3}(#{1,6})(?:[ \t]+(.*))?$`)
var closingHashesRe = regexp.MustCompile(`[ \t]+#+$`)

// untitled is the title of a heading that has no text.
const untitled = "Untitled"

// parseMarkdown reads ATX headings, and leaves a heading inside a fenced code block as text. The first
// heading of level 1 is the title of the doc; without one, the title is fallback. The text before the first
// section is the body of the doc. Bodies are kept as they are, apart from the empty lines at both ends.
func parseMarkdown(text, fallback string) mdDoc {
	doc := mdDoc{title: fallback}
	var fence store.FenceState
	var bodies [][]string // bodies[0] is the doc's, and bodies[i] the i-th section's
	bodies = append(bodies, nil)
	titled := false
	for line := range strings.SplitSeq(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if fence.Open {
			fence.Step(line)
			bodies[len(bodies)-1] = append(bodies[len(bodies)-1], line)
			continue
		}
		if fence.Begin(line) {
			bodies[len(bodies)-1] = append(bodies[len(bodies)-1], line)
			continue
		}
		m := headingRe.FindStringSubmatch(line)
		if m == nil {
			bodies[len(bodies)-1] = append(bodies[len(bodies)-1], line)
			continue
		}
		level, title := len(m[1]), headingText(m[2])
		if level == 1 && !titled {
			titled, doc.title = true, title
			continue
		}
		doc.sections = append(doc.sections, mdSection{level: max(level, 2), title: title})
		bodies = append(bodies, nil)
	}
	doc.body = store.NormalizeBody(strings.Join(bodies[0], "\n"))
	for i := range doc.sections {
		doc.sections[i].body = store.NormalizeBody(strings.Join(bodies[i+1], "\n"))
	}
	return doc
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
