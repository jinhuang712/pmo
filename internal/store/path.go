package store

import (
	"path"
	"strings"
)

// PathRules says in words what a path may be.
const PathRules = "a path is relative to the store, uses /, is not empty, and holds no empty part, no . or .. part and no backslash"

// ValidPath reports whether s is a well-formed path of an item.
func ValidPath(s string) bool {
	if s == "" || strings.HasPrefix(s, "/") || strings.Contains(s, `\`) || strings.ContainsAny(s, "\r\n") {
		return false
	}
	for part := range strings.SplitSeq(s, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}

// CleanPath tidies a path a person typed, such as ./docs//app/, and reports
// whether the result is a valid path. A path that is absolute or climbs out is not valid.
func CleanPath(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if s == "" || strings.HasPrefix(s, "/") || strings.Contains(s, `\`) {
		return "", false
	}
	c := path.Clean(s)
	return c, ValidPath(c)
}
