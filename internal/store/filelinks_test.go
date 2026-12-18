package store

import (
	"slices"
	"strings"
	"testing"
)

func TestAddressEditsKeepTheirPositionOutsideCode(t *testing.T) {
	t.Parallel()
	const before = "See [one](a.md) and [two](b.md).\n\n[three]: a.md\n"
	const after = "See [one](b.md) and [two](b.md).\n\n[three]: longer.md\n"
	if edits := EditedLinkAddrs(before, after); len(edits) != 2 || !edits[0] || !edits[2] {
		t.Fatal(edits)
	}
	for _, changed := range []string{"New " + after, after + "Tail", after + "\n[more](c.md)"} {
		if edits := EditedLinkAddrs(before, changed); len(edits) != 0 {
			t.Fatalf("guessed a position despite a change outside the addresses: %v", edits)
		}
	}
}

func TestFileLinksAreThePathsABodyLinksTo(t *testing.T) {
	t.Parallel()
	body := "See [the format](specs/FORMAT.md#format-ids) and ![a flow](images/flow.png \"How it flows\").\n" +
		"Again [the format](specs/FORMAT.md), [a name with a space](<my%20notes.md>) and [up](../README.md?plain=1).\n\n" +
		"Not files: [web](https://example.com/a.png), [mail](mailto:a@example.com), [here](#top), [root](/etc/hosts), [[an-item]].\n\n" +
		"In code `[x](code/inline.md)` it is text.\n\n```\n![y](code/fenced.png)\n```\n\nLast: [![badge](badge.svg)](docs/)\n"
	want := []string{"specs/FORMAT.md", "images/flow.png", "my notes.md", "../README.md", "badge.svg", "docs/"}
	if got := FileLinks(body); !slices.Equal(got, want) {
		t.Errorf("FileLinks gave %q, want %q", got, want)
	}
	for _, none := range []string{"", "plain text", "a [link] with (parens) apart", "[only web](https://example.com)"} {
		if got := FileLinks(none); len(got) != 0 {
			t.Errorf("FileLinks(%q) gave %q", none, got)
		}
	}
}

func TestAnchorHelpersAndLinkMapping(t *testing.T) {
	t.Parallel()
	if got := GitHubAnchor("When a `fix` counts (v2)"); got != "when-a-fix-counts-v2" {
		t.Errorf("GitHubAnchor = %q", got)
	}
	md := "# Title\n\n<a id=\"custom\"></a>\n\n## Repeat\n\n## Repeat\n\n```\n## Fenced\n```\n"
	anchors := ExtractAnchors(md)
	for _, want := range []string{"title", "custom", "repeat", "repeat-1"} {
		if !anchors[want] {
			t.Errorf("missing anchor %q in %v", want, anchors)
		}
	}
	if anchors["fenced"] {
		t.Errorf("fenced heading leaked into anchors: %v", anchors)
	}
	in := "See [Code lines](smells.md#code-lines), ![pic](a.png#x), and `[ignored](#foo)`.\n"
	out := MapMarkdownLinks(in, func(_, addr string) (string, bool) {
		if addr == "smells.md#code-lines" {
			return "[[spec-code-lines]]", true
		}
		return "", false
	})
	if out != "See [[spec-code-lines]], ![pic](a.png#x), and `[ignored](#foo)`.\n" {
		t.Errorf("MapMarkdownLinks = %q", out)
	}
}

func TestMapLinkAddrsChangesOnlyTheAddressesOutsideCode(t *testing.T) {
	body := "See ![a](a.png \"A\") and [b](<b.md#x>), [web](https://e.com/a.png).\n\n" +
		"In code: `[c](a.png)`\n\n```\n[d](a.png)\n```\n"
	got := MapLinkAddrs(body, func(addr string) (string, bool) {
		if addr == "a.png" || addr == "b.md#x" {
			return "../" + addr, true
		}
		return "", false
	})
	want := "See ![a](../a.png \"A\") and [b](<../b.md#x>), [web](https://e.com/a.png).\n\n" +
		"In code: `[c](a.png)`\n\n```\n[d](a.png)\n```\n"
	if got != want {
		t.Errorf("MapLinkAddrs:\n%s\nwant:\n%s", got, want)
	}
	if same := MapLinkAddrs(body, func(string) (string, bool) { return "", false }); same != body {
		t.Errorf("a body with no change is the same:\n%s", same)
	}
}

// The definition of a reference link is a link like any other: it is listed and its address is rewritten, with its
// title kept. A footnote, whose label starts with ^, and a definition in code are no links.
func TestAReferenceDefinitionIsALink(t *testing.T) {
	body := "See [the notes][r] and [gone][g].[^1]\n\n[r]: notes.md\n   [g]: <docs/gone.md#top> \"a title\"\n[^1]: Note.md\n\n```\n[c]: code.md\n```\n"
	if got := FileLinks(body); !slices.Equal(got, []string{"notes.md", "docs/gone.md"}) {
		t.Errorf("FileLinks = %v", got)
	}
	got := MapLinkAddrs(body, func(addr string) (string, bool) { return "../old/" + addr, true })
	for _, want := range []string{"[r]: ../old/notes.md\n", "[g]: <../old/docs/gone.md#top> \"a title\"\n", "[^1]: Note.md\n", "[c]: code.md\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("MapLinkAddrs lacks %q:\n%s", want, got)
		}
	}
}

// A heading that repeats is numbered across the pieces of a doc, as GitHub numbers it in the whole doc.
func TestPieceAnchorsCountOnAcrossADoc(t *testing.T) {
	counts := map[string]int{}
	if a := NumberedAnchor("Added", counts); a != "added" {
		t.Errorf("first: %q", a)
	}
	html, headings, lead := PieceAnchors("before\n<a id=\"here\"></a>\n## Added\nONE\n```\n## Added\n```\n### Fixed\nTWO\n", counts)
	want := []Heading{{Anchor: "added-1", Text: "Added", Under: "ONE\n```\n## Added\n```"}, {Anchor: "fixed", Text: "Fixed", Under: "TWO"}}
	if !slices.Equal(html, []string{"here"}) || !slices.Equal(headings, want) || lead != "before\n<a id=\"here\"></a>\n" {
		t.Errorf("html %v, headings %q, lead %q", html, headings, lead)
	}
}

// A definition is read in a quote and in a list item, with an escaped bracket in its label, and with its address on
// the next line, as CommonMark reads it.
func TestAReferenceDefinitionIsReadInEveryForm(t *testing.T) {
	body := "[a b\\]c]: one.md\n[multi]:\n  two.md\n\n> [bq]: three.md\n\n- item\n\n    [li]: four.md\n- [lm]: five.md\n"
	if got := FileLinks(body); !slices.Equal(got, []string{"one.md", "two.md", "three.md", "four.md", "five.md"}) {
		t.Errorf("FileLinks = %v", got)
	}
}

// A line that looks like a definition is none when it goes on a paragraph, which a definition cannot interrupt, or
// when its label is only space, as CommonMark reads it; a list item may start with one.
func TestALineOfProseIsNoDefinition(t *testing.T) {
	body := "A paragraph line\n[y]: done\ngoes on.\n\n- [ ]: todo\n- [x]: real.md\n"
	if got := FileLinks(body); !slices.Equal(got, []string{"real.md"}) {
		t.Errorf("FileLinks = %v", got)
	}
}
