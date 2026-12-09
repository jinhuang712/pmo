package store

import (
	"net/url"
	"regexp"
	"strings"
)

// linkRe matches the address of a Markdown link or picture, [text](address) and ![text](address), with or without
// angle brackets around it and a title after it.
var linkRe = regexp.MustCompile(`\]\(\s*<?([^)\s<>]+)>?(?:\s+"[^"\n]*")?\s*\)`)

// schemeRe matches an address that says how to reach it, such as https: or mailto:, which is no file next to a doc.
var schemeRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)

// FileLinks lists the files that a body links to or shows, as the body writes their paths: every Markdown link and
// picture outside code whose address is a path from the doc, in order, each once. It leaves out an address on the
// web, a place in the same doc and a path from the root of a disk, and it cuts off what follows a # or a ?.
func FileLinks(body string) []string {
	if !strings.Contains(body, "](") {
		return nil
	}
	spans := linkRe.FindAllStringSubmatchIndex(body, -1)
	if len(spans) == 0 {
		return nil
	}
	code := codeMask(body)
	var out []string
	seen := map[string]bool{}
	for _, m := range spans {
		if code[m[0]] {
			continue
		}
		if p := filePath(body[m[2]:m[3]]); p != "" && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}

// filePath is the path that an address names next to its doc, or "" when it names none.
func filePath(addr string) string {
	if cut := strings.IndexAny(addr, "#?"); cut >= 0 {
		addr = addr[:cut]
	}
	if addr == "" || strings.HasPrefix(addr, "/") || schemeRe.MatchString(addr) {
		return ""
	}
	if p, err := url.PathUnescape(addr); err == nil {
		return p
	}
	return addr
}
