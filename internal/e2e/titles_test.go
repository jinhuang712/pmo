package e2e

import (
	"strings"
	"testing"
)

// A long list of decisions is read by its tags. Each decision keeps its number, and stands under its first tag.
func TestDecisionsStandByTagInTheirDoc(t *testing.T) {
	p := newProject(t)
	p.pmoInOK(`
add decision "Round"
add decision "Square"
add decision "Fast"
add decision "Bare"
tag round shapes
tag square shapes
tag fast speed
`, "batch")
	want := `Decisions
├── #shapes
│   ├── 1 Round  [round]
│   └── 2 Square  [square]
├── #speed
│   └── 3 Fast  [fast]
└── no tag
    └── 4 Bare  [bare]
`
	if doc := p.read("DECISIONS.md"); !strings.Contains(doc, want) {
		t.Errorf("the summary is not by tag:\n%s", doc)
	}
}

// A title and a summary are text: what looks like Markdown in them is shown as it was typed.
func TestATitleReadsInTheDocsAsItWasTyped(t *testing.T) {
	p := newProject(t)
	p.pmoOK("add", "feature", "Set <id> and 2 * 3 * 4", "--id", "odd", "--summary", "takes __all__ of `<b>`")
	p.pmoOK("add", "checkpoint", "First", "--id", "first")
	p.pmoOK("link", "first", "delivers", "odd")
	wantLines(t, p.read("FEATURES.md"), `## 1 Set \<id> and 2 \* 3 \* 4`, "takes \\_\\_all\\_\\_ of `<b>`")
	wantLines(t, p.read("ROADMAP.md"), `- 💭 [1 Set \<id> and 2 \* 3 \* 4](FEATURES.md#odd)`)
}
