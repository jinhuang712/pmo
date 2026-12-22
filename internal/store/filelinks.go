package store

import (
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/jinhuang712/pmo/internal/order"
)

// linkRe matches the address of a Markdown link or picture, [text](address) and ![text](address), with or without
// angle brackets around it and a title after it.
var linkRe = regexp.MustCompile(`\]\(\s*<?([^)\s<>]+)>?(?:\s+"[^"\n]*")?\s*\)`)

// refDefRe matches the definition of a reference link, [label]: address, at the start of a line, in a quote or a list
// item as well, with the address on that line or the next, with or without angle brackets around it and a title after
// it. A label may hold an escaped bracket. A label that starts with ^ defines a footnote, which is no link.
var refDefRe = regexp.MustCompile(`(?m)^(?:[ \t]*>)*[ \t]*((?:[-*+]|\d{1,9}[.)])[ \t]+)?\[((?:[^\]\\\n^]|\\.)(?:[^\]\\\n]|\\.)*)\]:[ \t]*(?:\n(?:[ \t]*>)*[ \t]*)?<?([^\s<>]+)>?(?:[ \t]+(?:"[^"\n]*"|'[^'\n]*'|\([^)\n]*\)))?[ \t]*$`)

// paragraphLineRe matches a line of text that goes on a paragraph: not blank, no heading, no fence, no rule.
var paragraphLineRe = regexp.MustCompile(`^(?:[ \t]*>)*[ \t]*[^\s#>` + "`" + `~*_=-]`)

// mdTextLinkRe matches a Markdown link [text](address) with optional angle brackets and title.
var mdTextLinkRe = regexp.MustCompile(`\[([^\]\n]+)\]\(\s*<?([^)\s<>]+)>?(?:\s+"[^"\n]*")?\s*\)`)

var (
	inlineLinkLabelRe = regexp.MustCompile(`\[([^\]]+)\]\([^)]+\)`)
	htmlAnchorRe      = regexp.MustCompile(`<a\s+[^>]*(?:id|name)\s*=\s*"([^"]+)"`)
	atxHeadingRe      = regexp.MustCompile(`^ {0,3}(#{1,6})[ \t]+(.+?)\s*$`)
	atxCloseHashesRe  = regexp.MustCompile(`[ \t]+#+$`)
)

// schemeRe matches an address that says how to reach it, such as https: or mailto:, which is no file next to a doc.
var schemeRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)

// LinkTarget is a local file path and/or #fragment target parsed from a Markdown link.
type LinkTarget struct {
	Path     string
	Fragment string
}

// FileLinks lists the files that a body links to or shows, as the body writes their paths: every Markdown link and
// picture outside code whose address is a path from the doc, in order, each once. It leaves out an address on the
// web, a place in the same doc and a path from the root of a disk, and it cuts off what follows a # or a ?.
func FileLinks(body string) []string {
	var out []string
	seen := map[string]bool{}
	for _, t := range FileLinkTargets(body) {
		if t.Path != "" && !seen[t.Path] {
			seen[t.Path] = true
			out = append(out, t.Path)
		}
	}
	return out
}

// FileLinkTargets lists distinct local file and/or #fragment targets referenced outside code spans and blocks.
func FileLinkTargets(body string) []LinkTarget {
	var out []LinkTarget
	seen := map[LinkTarget]bool{}
	for _, a := range addrSpans(body) {
		if t, ok := ParseLinkTarget(body[a[0]:a[1]]); ok && !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	return out
}

// isDefinition reports whether a match of refDefRe is a definition as CommonMark reads it: its label holds more than
// space, and it does not go on a paragraph, which a definition cannot interrupt, unless a list item starts with it.
func isDefinition(body string, m []int) bool {
	if strings.TrimSpace(body[m[4]:m[5]]) == "" {
		return false
	}
	if m[2] >= 0 || m[0] == 0 {
		return true
	}
	prev := body[:m[0]-1]
	prev = prev[strings.LastIndexByte(prev, '\n')+1:]
	return !paragraphLineRe.MatchString(prev) || refDefRe.MatchString(prev)
}

// groupSpans are the places of one group of each match.
func groupSpans(matches [][]int, group int) [][2]int {
	out := make([][2]int, 0, len(matches))
	for _, m := range matches {
		out = append(out, [2]int{m[2*group], m[2*group+1]})
	}
	return out
}

// definitionAddrs are the places of the addresses of the definitions of reference links, as CommonMark reads them.
func definitionAddrs(body string) [][2]int {
	var out [][2]int
	for _, m := range refDefRe.FindAllStringSubmatchIndex(body, -1) {
		if isDefinition(body, m) {
			out = append(out, [2]int{m[6], m[7]})
		}
	}
	return out
}

// addrSpans are the places of the addresses of the links and pictures of a body outside code, in order: those written
// inline, [text](address), and those of the definitions of reference links, [label]: address.
func addrSpans(body string) [][2]int {
	inline := strings.Contains(body, "](")
	if !inline && !strings.Contains(body, "]:") {
		return nil
	}
	var found [][2]int
	if inline {
		found = groupSpans(linkRe.FindAllStringSubmatchIndex(body, -1), 1)
	}
	found = append(found, definitionAddrs(body)...)
	if len(found) == 0 {
		return nil
	}
	code := codeMask(body)
	var out [][2]int
	for _, a := range found {
		if !code[a[0]] {
			out = append(out, a)
		}
	}
	order.By(out, func(a, b [2]int) int { return a[0] - b[0] })
	return out
}

// ParseLinkTarget reads the address of a link as a local file and a #fragment. It is false for an address on the web,
// a path from the root of a disk and an empty one.
func ParseLinkTarget(addr string) (LinkTarget, bool) {
	if strings.HasPrefix(addr, "/") || schemeRe.MatchString(addr) {
		return LinkTarget{}, false
	}
	pathPart, frag := splitAddr(addr)
	if pathPart == "" && frag == "" {
		return LinkTarget{}, false
	}
	return LinkTarget{Path: unescape(pathPart), Fragment: unescape(frag)}, true
}

func splitAddr(addr string) (pathPart, frag string) {
	if cut, after, ok := strings.Cut(addr, "#"); ok {
		pathPart, frag = cut, after
	} else {
		pathPart = addr
	}
	if q := strings.IndexByte(pathPart, '?'); q >= 0 {
		pathPart = pathPart[:q]
	}
	return pathPart, frag
}

func unescape(s string) string {
	if u, err := url.PathUnescape(s); err == nil {
		return u
	}
	return s
}

// MapLinkAddrs gives the body with the address of each Markdown link, picture and reference definition outside code put through fn, which
// says whether it changes the address. Nothing else of the body changes.
func MapLinkAddrs(body string, fn func(addr string) (string, bool)) string {
	var b strings.Builder
	last := 0
	for _, a := range addrSpans(body) {
		addr, changed := fn(body[a[0]:a[1]])
		if !changed {
			continue
		}
		b.WriteString(body[last:a[0]])
		b.WriteString(addr)
		last = a[1]
	}
	if last == 0 {
		return body
	}
	b.WriteString(body[last:])
	return b.String()
}

// EditedLinkAddrs identifies explicit destination edits by position when
// everything outside the link addresses is unchanged. Other edits can move
// links, so the caller must then match them by their previous addresses.
func EditedLinkAddrs(before, after string) map[int]bool {
	if before == after || before == "" {
		return nil
	}
	old, now := addrSpans(before), addrSpans(after)
	if len(old) != len(now) {
		return nil
	}
	edits := map[int]bool{}
	a, b := 0, 0
	for i, span := range now {
		prev := old[i]
		if before[a:prev[0]] != after[b:span[0]] {
			return nil
		}
		if before[prev[0]:prev[1]] != after[span[0]:span[1]] {
			edits[i] = true
		}
		a, b = prev[1], span[1]
	}
	if before[a:] != after[b:] {
		return nil
	}
	return edits
}

// MapMarkdownLinks transforms non-image Markdown links outside code blocks and inline code spans.
func MapMarkdownLinks(body string, fn func(label, addr string) (string, bool)) string {
	if !strings.Contains(body, "](") {
		return body
	}
	spans := mdTextLinkRe.FindAllStringSubmatchIndex(body, -1)
	if len(spans) == 0 {
		return body
	}
	code := codeMask(body)
	var b strings.Builder
	last := 0
	for _, m := range spans {
		if code[m[0]] || (m[0] > 0 && body[m[0]-1] == '!') {
			continue
		}
		rep, changed := fn(body[m[2]:m[3]], body[m[4]:m[5]])
		if !changed {
			continue
		}
		b.WriteString(body[last:m[0]])
		b.WriteString(rep)
		last = m[1]
	}
	if last == 0 {
		return body
	}
	b.WriteString(body[last:])
	return b.String()
}

// GitHubAnchor converts a Markdown heading into the fragment anchor GitHub generates for it.
func GitHubAnchor(heading string) string {
	clean := inlineLinkLabelRe.ReplaceAllString(strings.TrimSpace(heading), "$1")
	var b strings.Builder
	for _, r := range strings.ToLower(clean) {
		switch {
		case unicode.IsLetter(r) || unicode.IsNumber(r) || r == '-' || r == '_':
			b.WriteRune(r)
		case r == ' ':
			b.WriteByte('-')
		}
	}
	return b.String()
}

// UniqueGitHubAnchors computes GitHub-style unique fragment anchors for an ordered sequence of heading titles.
func UniqueGitHubAnchors(headings []string) []string {
	counts := map[string]int{}
	out := make([]string, len(headings))
	for i, h := range headings {
		out[i] = NumberedAnchor(h, counts)
	}
	return out
}

// NumberedAnchor is the anchor GitHub gives a heading: its slug, with -1, -2 and so on after it when the same slug came
// before in the doc. counts holds how often each slug came before, and it is updated. A heading with no slug has "".
func NumberedAnchor(heading string, counts map[string]int) string {
	base := GitHubAnchor(heading)
	if base == "" {
		return ""
	}
	n := counts[base]
	counts[base] = n + 1
	if n > 0 {
		return base + "-" + strconv.Itoa(n)
	}
	return base
}

// Heading is a heading of a piece of a doc: its anchor, numbered in the doc, its text, and what stands under it up to
// the next heading, trimmed, which tells it from an equal heading.
type Heading struct{ Anchor, Text, Under string }

// PieceAnchors are the anchors that one piece of a doc gives it, in order: the anchors written as HTML, and the
// headings, numbered counting on from counts, which holds the slugs of the headings before the piece in the doc. lead
// is what stands before the first heading.
func PieceAnchors(markdown string, counts map[string]int) (html []string, headings []Heading, lead string) {
	seen := map[string]bool{}
	var titles, unders []string
	var fence FenceState
	var under strings.Builder
	for line := range strings.SplitSeq(strings.ReplaceAll(markdown, "\r\n", "\n"), "\n") {
		n := len(titles)
		scanAnchorLine(line, &fence, seen, &titles)
		if len(titles) == n {
			under.WriteString(line + "\n")
			continue
		}
		unders = append(unders, under.String())
		under.Reset()
	}
	unders = append(unders, under.String())
	for a := range seen {
		html = append(html, a)
	}
	slices.Sort(html)
	for i, t := range titles {
		if a := NumberedAnchor(t, counts); a != "" {
			headings = append(headings, Heading{Anchor: a, Text: t, Under: strings.TrimSpace(unders[i+1])})
		}
	}
	return html, headings, unders[0]
}

// ExtractAnchors collects explicit HTML anchor IDs/names and GitHub heading slugs from Markdown outside code fences.
func ExtractAnchors(markdown string) map[string]bool {
	anchors := map[string]bool{}
	var headings []string
	var fence FenceState
	for line := range strings.SplitSeq(strings.ReplaceAll(markdown, "\r\n", "\n"), "\n") {
		scanAnchorLine(line, &fence, anchors, &headings)
	}
	for _, a := range UniqueGitHubAnchors(headings) {
		if a != "" {
			anchors[a] = true
		}
	}
	return anchors
}

func scanAnchorLine(line string, fence *FenceState, anchors map[string]bool, headings *[]string) {
	if fence.Open {
		fence.Step(line)
		return
	}
	if fence.Begin(line) {
		return
	}
	for _, m := range htmlAnchorRe.FindAllStringSubmatch(line, -1) {
		anchors[m[1]] = true
	}
	if hm := atxHeadingRe.FindStringSubmatch(line); hm != nil {
		*headings = append(*headings, strings.TrimSpace(atxCloseHashesRe.ReplaceAllString(hm[2], "")))
	}
}
