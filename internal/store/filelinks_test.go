package store

import (
	"slices"
	"testing"
)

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
	out := MapMarkdownLinks(in, func(label, addr string) (string, bool) {
		if addr == "smells.md#code-lines" {
			return "[[spec-code-lines]]", true
		}
		return "", false
	})
	if out != "See [[spec-code-lines]], ![pic](a.png#x), and `[ignored](#foo)`.\n" {
		t.Errorf("MapMarkdownLinks = %q", out)
	}
}
