package store

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// linkRe matches the address of a Markdown link or picture, [text](address) and ![text](address), with or without
// angle brackets around it and a title after it.
var linkRe = regexp.MustCompile(`\]\(\s*<?([^)\s<>]+)>?(?:\s+"[^"\n]*")?\s*\)`)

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
	if !strings.Contains(body, "](") {
		return nil
	}
	spans := linkRe.FindAllStringSubmatchIndex(body, -1)
	if len(spans) == 0 {
		return nil
	}
	code := codeMask(body)
	var out []LinkTarget
	seen := map[LinkTarget]bool{}
	for _, m := range spans {
		if code[m[0]] {
			continue
		}
		if t, ok := ParseLinkTarget(body[m[2]:m[3]]); ok && !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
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

// MapLinkAddrs gives the body with the address of each Markdown link and picture outside code put through fn, which
// says whether it changes the address. Nothing else of the body changes.
func MapLinkAddrs(body string, fn func(addr string) (string, bool)) string {
	if !strings.Contains(body, "](") {
		return body
	}
	code := codeMask(body)
	var b strings.Builder
	last := 0
	for _, m := range linkRe.FindAllStringSubmatchIndex(body, -1) {
		if code[m[0]] {
			continue
		}
		addr, changed := fn(body[m[2]:m[3]])
		if !changed {
			continue
		}
		b.WriteString(body[last:m[2]])
		b.WriteString(addr)
		last = m[3]
	}
	if last == 0 {
		return body
	}
	b.WriteString(body[last:])
	return b.String()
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
		base := GitHubAnchor(h)
		if base == "" {
			continue
		}
		n := counts[base]
		counts[base] = n + 1
		if n > 0 {
			out[i] = base + "-" + strconv.Itoa(n)
			continue
		}
		out[i] = base
	}
	return out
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
