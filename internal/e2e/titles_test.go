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
