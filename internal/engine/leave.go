package engine

import (
	"path"
	"slices"
	"strings"
	"unicode"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/store"
)

// Why a line of docs is a pattern of the files that pmo leaves alone.
const (
	WhyLeave   = "leave"    // a pattern that the project holds: docs --unmanaged does not list the files it matches
	WhyNoLeave = "no-leave" // a pattern that --no-leave took out: the files it matched are listed again
)

// leavePattern is a pattern of the setting leave, read as .gitignore reads a line: a pattern with no slash but at its
// end matches a name at any depth, and one with a slash elsewhere matches from the folder of the store. A slash at
// the end matches a folder only, and a pattern that matches a folder matches every file under it. "*" and "?" never
// match a slash, and a part "**" matches any number of folders.
type leavePattern struct {
	parts    []string
	anchored bool
	dirOnly  bool
}

func parseLeave(p string) leavePattern {
	dirOnly := strings.HasSuffix(p, "/")
	p = strings.TrimSuffix(p, "/")
	anchored := strings.Contains(p, "/")
	parts := strings.Split(strings.TrimPrefix(p, "/"), "/")
	for i, s := range parts {
		parts[i] = strings.ReplaceAll(s, "[!", "[^") // .gitignore negates a class with "!", and path.Match with "^"
	}
	return leavePattern{parts: parts, anchored: anchored, dirOnly: dirOnly}
}

// matches says whether the pattern matches a file, given by its path from the folder of the store, or a folder above it.
func (lp leavePattern) matches(file string) bool {
	parts := strings.Split(file, "/")
	for k := 1; k <= len(parts); k++ {
		if lp.dirOnly && k == len(parts) {
			continue
		}
		if lp.matchPath(parts[:k]) {
			return true
		}
	}
	return false
}

func (lp leavePattern) matchPath(parts []string) bool {
	if !lp.anchored {
		ok, _ := path.Match(lp.parts[0], parts[len(parts)-1])
		return ok
	}
	return matchParts(lp.parts, parts)
}

func matchParts(pat, parts []string) bool {
	if len(pat) == 0 {
		return len(parts) == 0
	}
	if pat[0] == "**" {
		return matchAnyDepth(pat[1:], parts)
	}
	if len(parts) == 0 {
		return false
	}
	ok, _ := path.Match(pat[0], parts[0])
	return ok && matchParts(pat[1:], parts[1:])
}

// matchAnyDepth matches the rest of a pattern after a part "**", which takes any number of folders.
func matchAnyDepth(rest, parts []string) bool {
	for i := 0; i <= len(parts); i++ {
		if matchParts(rest, parts[i:]) {
			return true
		}
	}
	return false
}

// leaveRules says what a pattern of the setting leave may be.
const leaveRules = "a pattern is a path from the folder of the store as .gitignore writes it, such as CLAUDE.md, " +
	"skills/*/SKILL.md, eval/tasks/** or /NOTES.md, with no space at either end, no \"!\" or \"#\" at its start, " +
	"no \"\\\", and no part that is empty, \".\" or \"..\""

// validLeave says whether a pattern can be held in the setting leave and read as one. A "!" that takes a file back is
// refused, since the settings are sorted and so have no order for it to follow.
func validLeave(p string) bool {
	if !plainLeave(p) {
		return false
	}
	body := strings.TrimSuffix(strings.TrimPrefix(p, "/"), "/")
	for part := range strings.SplitSeq(body, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
		if _, err := path.Match(strings.ReplaceAll(part, "[!", "[^"), ""); err != nil {
			return false
		}
	}
	return true
}

// plainLeave says whether a pattern has none of the characters that a pattern of leave may not have.
func plainLeave(p string) bool {
	switch {
	case p == "" || p != strings.TrimSpace(p):
		return false
	case strings.ContainsFunc(p, unicode.IsControl) || strings.ContainsRune(p, '\\'):
		return false
	}
	return !strings.HasPrefix(p, "!") && !strings.HasPrefix(p, "#")
}

// leftAlone splits files into those that no pattern matches and the count of those that one does.
func leftAlone(files, patterns []string) (kept []string, left int) {
	rules := make([]leavePattern, 0, len(patterns))
	for _, p := range patterns {
		if validLeave(p) {
			rules = append(rules, parseLeave(p))
		}
	}
	for _, f := range files {
		if slices.ContainsFunc(rules, func(r leavePattern) bool { return r.matches(f) }) {
			left++
			continue
		}
		kept = append(kept, f)
	}
	return kept, left
}

// Leave adds patterns of Markdown files that pmo leaves alone, so that docs --unmanaged lists them no more. A pattern
// held already changes nothing and is no failure. Only a store of version 2 has settings.
func (e *Engine) Leave(patterns []string) ([]DocInfo, error) {
	patterns = splitCommaList(patterns)
	for _, p := range patterns {
		if !validLeave(p) {
			return nil, usageErr("pattern %q: %s", p, leaveRules)
		}
	}
	return e.mutateLeaves(patterns, WhyLeave, func(m *store.Model, p string) error {
		m.AddSetting(store.LeaveSetting, p)
		return nil
	})
}

// NoLeave takes patterns out of those that pmo leaves alone, so that docs --unmanaged lists their files again. A
// pattern that the store does not hold is refused, since it is most likely written otherwise than the one meant.
func (e *Engine) NoLeave(patterns []string) ([]DocInfo, error) {
	patterns = splitCommaList(patterns)
	return e.mutateLeaves(patterns, WhyNoLeave, func(m *store.Model, p string) error {
		if !m.RemoveSetting(store.LeaveSetting, p) {
			held := m.Setting(store.LeaveSetting)
			if len(held) == 0 {
				return usageErr("%s is no pattern that pmo leaves alone; there are none", p)
			}
			return usageErr("%s is no pattern that pmo leaves alone; these are: %s", p, strings.Join(held, ", "))
		}
		return nil
	})
}

func (e *Engine) mutateLeaves(patterns []string, why string, change func(*store.Model, string) error) ([]DocInfo, error) {
	if len(patterns) == 0 {
		return nil, nil
	}
	s := &session{e: e}
	after, err := s.mutate(mutation{guard: guarded, fn: func(m *store.Model, _ *index.Index) error {
		if m.Version < 2 {
			return fail("a store of version 1 has no settings; `pmo upgrade` changes it to version 2, which every clone then needs a pmo for")
		}
		for _, p := range patterns {
			if err := change(m, p); err != nil {
				return err
			}
		}
		return nil
	}})
	if err != nil {
		return nil, err
	}
	after.Close()
	out := make([]DocInfo, len(patterns))
	for i, p := range patterns {
		out[i] = DocInfo{File: p, Why: why}
	}
	return out, nil
}
