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
