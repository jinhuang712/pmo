package store

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode"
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

// FoldPath gives paths compared with strings.EqualFold the same map key.
// Lowercasing alone splits σ from ς and conflates İ with i.
func FoldPath(name string) string {
	return strings.Map(func(r rune) rune {
		// SimpleFold cycles through equivalent runes in increasing order.
		for {
			next := unicode.SimpleFold(r)
			if next <= r {
				return next
			}
			r = next
		}
	}, name)
}

// Reserved says why pmo never writes at a path of the store, or "" when it may. A path is reserved when one of its
// parts is .git, since git keeps its own files there and a file in .git/hooks runs as a program, and when it is the store
// or its lock, which the docs must not be written over. The parts are compared without regard to case, for a file
// system that does not tell them apart.
func Reserved(rel string) string {
	parts := strings.Split(rel, "/")
	for _, part := range parts {
		if strings.EqualFold(part, ".git") {
			return "is inside .git, where git keeps its own files"
		}
	}
	if base := parts[len(parts)-1]; strings.EqualFold(base, FileName) || strings.EqualFold(base, LockName) {
		return "is the store or its lock"
	}
	return ""
}

// Contained says why a path of the store cannot be written under dir, or reads nil when it can. The path must be well formed,
// must not be reserved, and must not leave dir through a link: each part that exists is looked at, and one that is a
// symbolic link is followed, and where it leads must lie in dir. Parts that do not exist yet are made under the last
// one that does. dir is the folder of the store, which is the root of every path in it.
func Contained(dir, rel string) error {
	if !ValidPath(rel) {
		return fmt.Errorf("path %q: %s", rel, PathRules)
	}
	if why := Reserved(rel); why != "" {
		return fmt.Errorf("path %s %s", rel, why)
	}
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return err
	}
	at, parts := root, strings.Split(rel, "/")
	for i, part := range parts {
		next, more, err := step(root, at, part, rel, strings.Join(parts[:i+1], "/"))
		if err != nil || !more {
			return err
		}
		at = next
	}
	return nil
}

// step goes one part down a path of the store from at, which lies in root: a part that is a link is followed, and one
// that is not there ends the walk, since what is made under it lies in root. A part before the last must be a folder.
// link is the path as far as this part.
func step(root, at, part, rel, link string) (next string, more bool, err error) {
	next = filepath.Join(at, part)
	st, err := os.Lstat(next)
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	if err == nil && st.Mode()&fs.ModeSymlink != 0 {
		if next, err = followedInside(root, next, rel, link); err == nil {
			st, err = os.Stat(next)
		}
	}
	if err == nil && link != rel && !st.IsDir() {
		err = &NotFolderError{Path: rel, File: link}
	}
	return next, err == nil, err
}

// NotFolderError is the failure of a path that goes through a file, File, as if it were a folder.
type NotFolderError struct{ Path, File string }

func (e *NotFolderError) Error() string {
	return fmt.Sprintf("path %s needs %s to be a folder, and it is a file", e.Path, e.File)
}

// LinkError is the failure of a path that goes through a link that leads out of the folder of the store, or nowhere.
type LinkError struct{ msg string }

func (e *LinkError) Error() string { return e.msg }

// followedInside resolves the link at path, which is the part of rel that ends in link, and fails when it leads out of root or nowhere.
func followedInside(root, path, rel, link string) (string, error) {
	target, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", &LinkError{fmt.Sprintf("path %s goes through the link %s, which leads nowhere", rel, link)}
	}
	if target != root && !strings.HasPrefix(target, root+string(filepath.Separator)) {
		return "", &LinkError{fmt.Sprintf("path %s leaves the repository through the link %s", rel, link)}
	}
	return target, nil
}
