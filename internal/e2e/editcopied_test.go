package e2e

import (
	"strings"
	"testing"
)

// copiedFixture is a doc whose section refers to a design, which the doc writes as a link, and to a feature of the
// plan, which it writes as a title in italics. Both titles hold commas of their own.
func copiedFixture(t *testing.T) (*project, string) {
	p := newProject(t)
	p.add("design", "Keep it calm, and quiet", "--id", "calm")
	p.add("feature", "Push back, with reasons", "--id", "push")
	p.write("GUIDE.md", "# Guide\n\n## One\nSee [[calm]] and [[push]] for why.\nThen [[calm]] again, later.\n")
	p.pmoOK("import", "GUIDE.md")
	return p, p.read("GUIDE.md")
}

func TestEditTakesOldTextCopiedFromTheWrittenDoc(t *testing.T) {
	t.Parallel()
	p, doc := copiedFixture(t)
	line := "See [Keep it calm, and quiet](DESIGNS.md#calm) and *Push back, with reasons* for why."
	if !strings.Contains(doc, line) {
		t.Fatalf("the doc writes the line otherwise:\n%s", doc)
	}
	before := p.storeText()
	p.pmoOK("edit", "guide-one", "--old", line, "--new", strings.Replace(line, "for why", "for the reasons", 1))
	removed, added := changedLines(before, p.storeText())
	if len(removed) != 1 || removed[0] != "See [[calm]] and [[push]] for why." || len(added) != 1 || added[0] != "See [[calm]] and [[push]] for the reasons." {
		t.Errorf("the edit must change the words and keep the references: removed %q added %q", removed, added)
	}
	p.pmoOK("render", "--check")
}

func TestEditTurnsAPastedLinkToAnItemBackIntoAReference(t *testing.T) {
	t.Parallel()
	p, _ := copiedFixture(t)
	p.pmoOK("edit", "guide-one", "--old", "for why.", "--new", "for why; see [Keep it calm, and quiet](../DESIGNS.md#calm) and [a page](https://example.com/#calm).")
	if stored := p.storeText(); !strings.Contains(stored, "for why; see [[calm]] and [a page](https://example.com/#calm).") {
		t.Errorf("a link to an item is a reference, and any other link stays:\n%s", stored)
	}
}

func TestEditSaysWhereCopiedTextLeavesTheBody(t *testing.T) {
	t.Parallel()
	p, _ := copiedFixture(t)
	stored := p.storeText()
	for _, c := range []struct{ old, want string }{
		// the written form of a link stands in two places
		{"[Keep it calm, and quiet](DESIGNS.md#calm)", "2 times, as a doc writes it"},
		// a link is matched whole, never cut
		{"See [Keep it calm, and", "then the body has \"[[calm]] and"},
		{"See [Keep it calm, and quiet](DESIGNS.md#calm) and *Push back* for why.", `calm, and quiet](DESIGNS.md#calm) and ", and then the body has "[[push]] for why.`},
	} {
		r := p.pmo("edit", "guide-one", "--old", c.old, "--new", "x")
		if r.code != 1 || !strings.Contains(r.err, c.want) || p.storeText() != stored {
			t.Errorf("--old %q: exit %d %q", c.old, r.code, r.err)
		}
	}
}
