package e2e

import (
	"strings"
	"testing"
)

// A long list of decisions is read by its tags. Each decision keeps its number, and stands under its first tag.
func TestDecisionsStandByTagInTheirDoc(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add design "Round"
add design "Square"
add design "Fast"
add design "Bare"
tag round shapes
tag square shapes
tag fast speed
`, "batch")
	want := `Designs
├── #shapes
│   ├── 1 Round  [round]
│   └── 2 Square  [square]
├── #speed
│   └── 3 Fast  [fast]
└── no tag
    └── 4 Bare  [bare]
`
	if doc := p.read("DESIGNS.md"); !strings.Contains(doc, want) {
		t.Errorf("the summary is not by tag:\n%s", doc)
	}
}

// A title and a summary are text: what looks like Markdown in them is shown as it was typed.
func TestATitleReadsInTheDocsAsItWasTyped(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoOK("add", "design", "Set <id> and 2 * 3 * 4", "--id", "odd", "--summary", "takes __all__ of `<b>`")
	p.pmoOK("add", "feature", "Set <id> and 2 * 3 * 4", "--id", "odd-feature")
	p.pmoInOK("A design [[odd]] and a feature [[odd-feature]].", "add", "doc", "Notes", "--path", "NOTES.md", "--body", "-")
	wantLines(t, p.read("DESIGNS.md"), `## 1 Set \<id> and 2 \* 3 \* 4`, "takes \\_\\_all\\_\\_ of `<b>`")
	if got := p.read("NOTES.md"); !strings.Contains(got, `A design [Set \<id> and 2 \* 3 \* 4](DESIGNS.md#odd) and a feature Set \<id> and 2 \* 3 \* 4 (`+"`odd-feature`"+`).`) {
		t.Errorf("NOTES.md:\n%s", got)
	}
}

// A word of the form field=value after the title of add sets the field, as set does, and never joins the title.
func TestAddTakesFieldWordsAfterTheTitle(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoOK("add", "issue", "Two", "word title", "summary=Why it matters", "priority=P2", "a=b")
	got := p.pmoOK("--quiet", "show", "two-word-title-a-b")
	wantLines(t, got, "title:    Two word title a=b", "summary:  Why it matters", "priority: P2")
	// a flag and a word for the same field contradict each other, and the kind and the title are not fields to set here
	for _, args := range [][]string{
		{"add", "issue", "X", "summary=a", "--summary", "b"},
		{"add", "issue", "X", "kind=feature"},
		{"add", "issue", "X", "title=Y"},
	} {
		if r := p.pmo(args...); r.code != 2 {
			t.Errorf("pmo %v: exit %d, want 2\n%s", args, r.code, r.err)
		}
	}
}
