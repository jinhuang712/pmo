package pmo

import (
	"io/fs"
	"strings"
	"testing"
)

func TestTheBinaryCarriesEverySkillOfTheRepository(t *testing.T) {
	var names []string
	entries, err := fs.ReadDir(Skills(), ".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		names = append(names, e.Name())
		b, err := fs.ReadFile(Skills(), e.Name()+"/SKILL.md")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(string(b), "---\nname: "+e.Name()+"\n") {
			t.Errorf("%s/SKILL.md does not open with its name", e.Name())
		}
	}
	if got := strings.Join(names, " "); got != "dashboard pmo uiux" {
		t.Errorf("skills = %q, want dashboard pmo uiux", got)
	}
}

// An agent that opens a browser unasked takes the screen from a person at work elsewhere, so every skill that names
// a command which opens a page says, in the same line, that the person asks for it first.
func TestNoSkillOpensAPageUnasked(t *testing.T) {
	err := fs.WalkDir(Skills(), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(Skills(), path)
		if err != nil {
			return err
		}
		for i, line := range strings.Split(string(b), "\n") {
			opens := strings.Contains(line, "`open ") || strings.Contains(line, "`xdg-open ") || strings.Contains(line, "in a browser")
			if opens && !strings.Contains(line, "asks") {
				t.Errorf("%s:%d opens a page without being asked: %s", path, i+1, line)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// The frontmatter is YAML, where a colon and a space inside a plain value end it, and a strict parser refuses the file.
func TestNoFrontmatterValueHoldsAColonAndASpace(t *testing.T) {
	entries, err := fs.ReadDir(Skills(), ".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		b, err := fs.ReadFile(Skills(), e.Name()+"/SKILL.md")
		if err != nil {
			t.Fatal(err)
		}
		front, _, _ := strings.Cut(strings.TrimPrefix(string(b), "---\n"), "\n---\n")
		for line := range strings.SplitSeq(front, "\n") {
			_, value, _ := strings.Cut(line, ": ")
			if !strings.HasPrefix(value, `"`) && strings.Contains(value, ": ") {
				t.Errorf("%s: a value holds a colon and a space: %s", e.Name(), line)
			}
		}
	}
}
