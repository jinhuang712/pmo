package engine

import "testing"

// A pattern of leave reads as a line of .gitignore does.
func TestLeavePatternsMatchAsGitignore(t *testing.T) {
	cases := []struct {
		pattern string
		match   []string
		miss    []string
	}{
		{"CLAUDE.md", []string{"CLAUDE.md", "a/b/CLAUDE.md"}, []string{"XCLAUDE.md", "claude.md"}},
		{"skills/*/SKILL.md", []string{"skills/ui/SKILL.md"}, []string{"skills/SKILL.md", "skills/a/b/SKILL.md", "x/skills/a/SKILL.md"}},
		{"eval/tasks/**", []string{"eval/tasks/a.md", "eval/tasks/x/files/b.md"}, []string{"eval/a.md", "x/eval/tasks/a.md"}},
		{"eval/tasks/", []string{"eval/tasks/a.md", "eval/tasks/x/b.md"}, []string{"eval/tasks.md"}},
		{"/NOTES.md", []string{"NOTES.md"}, []string{"sub/NOTES.md"}},
		{"**/fixtures/*.md", []string{"fixtures/a.md", "a/b/fixtures/c.md"}, []string{"fixtures/a/b.md"}},
		{"docs/**/draft.md", []string{"docs/draft.md", "docs/a/b/draft.md"}, []string{"draft.md"}},
		{"vendor", []string{"vendor/a.md", "x/vendor/y/b.md"}, []string{"vendors/a.md"}},
		{"notes/", []string{"a/notes/b.md"}, []string{"notes"}},
		{"*.draft.md", []string{"a.draft.md", "x/y.draft.md"}, []string{"draft.md"}},
		{"[!A]*.md", []string{"b.md"}, []string{"AGENTS.md"}},
	}
	for _, c := range cases {
		lp := parseLeave(c.pattern)
		for _, f := range c.match {
			if !lp.matches(f) {
				t.Errorf("%s does not match %s", c.pattern, f)
			}
		}
		for _, f := range c.miss {
			if lp.matches(f) {
				t.Errorf("%s matches %s", c.pattern, f)
			}
		}
	}
}

func TestLeavePatternsThatAreRefused(t *testing.T) {
	for _, p := range []string{"", " a.md", "a.md ", "!a.md", "#a.md", `a\b.md`, "a//b", "./a.md", "a/../b", "/", "[a.md", "a\nb"} {
		if validLeave(p) {
			t.Errorf("%q is taken", p)
		}
	}
	for _, p := range []string{"CLAUDE.md", "/CLAUDE.md", "skills/*/SKILL.md", "eval/tasks/**", "eval/tasks/", "a b/c.md", "[!x]*.md"} {
		if !validLeave(p) {
			t.Errorf("%q is refused", p)
		}
	}
}
