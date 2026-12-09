package engine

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
	if d.lead != "Preface line." {
		t.Errorf("lead %q", d.lead)
	}
	if want := "Intro under the title.\n```\n# not a heading\n```"; d.body != want {
		t.Errorf("body %q", d.body)
	}
	if len(d.notes) != 1 || !strings.Contains(d.notes[0], "second heading of level 1") || !strings.Contains(d.notes[0], "Second level one") {
		t.Errorf("notes %v", d.notes)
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

func TestParseMarkdownWithoutATitleIsAPage(t *testing.T) {
	d := parseMarkdown("<p>banner</p>\n\n### Install\ntext\n#### Deeper\nmore\n### Use\nuse\n", "readme")
	if !d.page || d.title != "readme" || d.body != "<p>banner</p>" || d.lead != "" || len(d.sections) != 3 {
		t.Fatalf("%+v", d)
	}
	// the shallowest level is level 2, and deeper ones nest below it
	if d.sections[0].level != 2 || d.sections[1].level != 3 || d.sections[2].level != 2 {
		t.Errorf("levels: %+v", d.sections)
	}
	one := parseMarkdown("@AGENTS.md\n", "claude")
	if !one.page || one.body != "@AGENTS.md" || len(one.sections) != 0 {
		t.Errorf("a loader: %+v", one)
	}
}

func TestParseMarkdownFrontMatter(t *testing.T) {
	text := "---\ntitle: x\n# a comment of the yaml\n---\n\n# Real title\nbody\n"
	d := parseMarkdown(text, "f")
	if d.page || d.title != "Real title" || d.lead != "---\ntitle: x\n# a comment of the yaml\n---" || d.body != "body" || len(d.sections) != 0 {
		t.Errorf("%+v", d)
	}
	// front matter on a file with no title makes a page whose body starts with it
	p := parseMarkdown("---\na: b\n---\n## Part\ntext\n", "f")
	if !p.page || p.body != "---\na: b\n---" || len(p.sections) != 1 {
		t.Errorf("%+v", p)
	}
	// a line --- that does not close is a rule
	r := parseMarkdown("---\n# Title\n", "f")
	if r.lead != "---" || r.title != "Title" {
		t.Errorf("%+v", r)
	}
}
