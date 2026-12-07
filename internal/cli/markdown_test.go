package cli

import (
	"strings"
	"testing"
)

// markdownSample has every case of a heading that the parser must tell apart.
var markdownSample = strings.Join([]string{
	"Preface line.",
	"# The Title #",
	"",
	"Intro under the title.",
	"```",
	"# not a heading",
	"```",
	"## First ##",
	"first body",
	"~~~",
	"## also not",
	"~~~",
	"#### Skipped level",
	"deep body",
	"# Second level one",
	"### Back to three  ###  ",
	"---",
	"after the rule",
	"## ",
	"##",
	"## C#",
	"    # indented is not a heading",
	"#hashtag is not a heading",
}, "\n")

func TestParseMarkdown(t *testing.T) {
	text := markdownSample
	d := parseMarkdown(text, "fallback")
	if d.title != "The Title" {
		t.Errorf("title %q", d.title)
	}
	if want := "Preface line.\n\nIntro under the title.\n```\n# not a heading\n```"; d.body != want {
		t.Errorf("body %q", d.body)
	}
	type sec struct {
		level int
		title string
	}
	var got []sec
	for _, s := range d.sections {
		got = append(got, sec{s.level, s.title})
	}
	want := []sec{{2, "First"}, {4, "Skipped level"}, {2, "Second level one"}, {3, "Back to three"}, {2, untitled}, {2, untitled}, {2, "C#"}}
	if len(got) != len(want) {
		t.Fatalf("sections %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("section %d: %v, want %v", i, got[i], want[i])
		}
	}
	if d.sections[0].body != "first body\n~~~\n## also not\n~~~" {
		t.Errorf("first body %q", d.sections[0].body)
	}
	if d.sections[3].body != "---\nafter the rule" {
		t.Errorf("a rule stays in the body: %q", d.sections[3].body)
	}
	if d.sections[6].body != "    # indented is not a heading\n#hashtag is not a heading" {
		t.Errorf("last body %q", d.sections[6].body)
	}
}

func TestParseMarkdownWithoutATitle(t *testing.T) {
	d := parseMarkdown("text\n## A\nbody\n", "notes")
	if d.title != "notes" || d.body != "text" || len(d.sections) != 1 {
		t.Fatalf("%+v", d)
	}
}
