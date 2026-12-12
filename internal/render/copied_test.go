package render

import (
	"testing"
)

func titles(id string) (string, bool) {
	t, ok := map[string]string{"a": "Push back, now", "b": "Set <id> [x]", "app": "App"}[id]
	return t, ok
}

func TestCopiedTextIsFoundInEveryFormADocWritesAReference(t *testing.T) {
	body := "See [[a]] and [[b]] here.\nAnd `[[a]]` in code."
	for _, old := range []string{
		"See [Push back, now](FEATURES.md#a) and [Set \\<id> \\[x\\]](../DESIGNS.md#b) here.",
		"See *Push back, now* and *Set \\<id> \\[x\\]* here.",
		// an older pmo wrote a title with no link as plain words
		"See Push back, now and Set \\<id> \\[x\\] here.",
		"See Push back, now (`a`) and Set \\<id> \\[x\\] (`b`) here.",
		"and [Set <id> [x]](#b)",
	} {
		found, _ := FindCopied(body, old, titles)
		if len(found) != 1 {
			t.Errorf("%q: found %d places", old, len(found))
		}
	}
	found, _ := FindCopied(body, "See Push back, now and Set \\<id> \\[x\\] here.", titles)
	if len(found) == 1 && (found[0].Start != 0 || found[0].End != len("See [[a]] and [[b]] here.")) {
		t.Errorf("place %d..%d", found[0].Start, found[0].End)
	}
}

func TestCopiedTextNeverCutsAReferenceAndCodeIsText(t *testing.T) {
	body := "See [[a]] and [[b]] here.\nAnd `[[a]]` in code."
	for old, at := range map[string]string{
		"See [Push back":                     "[[a]] and [[b]] here.\nAnd `[[a]]` in code.",
		"See Push back, now and Set":         "[[b]] here.\nAnd `[[a]]` in code.",
		"And `Push back, now` in code.":      "[[a]]` in code.",
		"See [Push back, now](#a) and *App*": "[[b]] here.\nAnd `[[a]]` in code.",
	} {
		found, miss := FindCopied(body, old, titles)
		if len(found) != 0 || body[miss.At:] != at {
			t.Errorf("%q: found %d, the body goes on with %q", old, len(found), body[miss.At:])
		}
	}
}

func TestCopiedTextThatStandsInTwoPlacesIsFoundTwice(t *testing.T) {
	found, _ := FindCopied("[[app]] one, and [[app]] two", "*App*", titles)
	if len(found) != 2 {
		t.Errorf("found %d places", len(found))
	}
}

func TestAMissThatEndsInsideACharacterBacksUpToItsStart(t *testing.T) {
	// 中 and 丫 share their first byte
	_, miss := FindCopied("前中后", "前丫", titles)
	if miss.Matched != len("前") || miss.At != len("前") {
		t.Errorf("miss %+v", miss)
	}
}

func TestUnwriteTurnsWrittenReferencesBackAndLeavesOtherText(t *testing.T) {
	refs := map[string]string{"[Push back, now](FEATURES.md#a)": "[[a]]", "*App*": "[[app]]", "App": "[[app]]"}
	for in, want := range map[string]string{
		// a link or an italic form goes back wherever it stands
		"See [Push back, now](FEATURES.md#a), *App* and [Set \\<id> \\[x\\]](DESIGNS.md#b).": "See [[a]], [[app]] and [[b]].",
		// a link with another label, or to no item, stays
		"[other words](DESIGNS.md#b) and [x](https://e.com/#zz)": "[other words](DESIGNS.md#b) and [x](https://e.com/#zz)",
		// a title in plain words goes back only when the text keeps it as often as the old text had it
		"The App here.":          "The [[app]] here.",
		"The App and App again.": "The App and App again.",
	} {
		if got := Unwrite(in, "The App.", refs, titles); got != want {
			t.Errorf("Unwrite(%q) = %q; want %q", in, got, want)
		}
	}
}
