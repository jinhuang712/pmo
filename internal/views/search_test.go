package views

import (
	"slices"
	"strings"
	"testing"

	"github.com/jinhuang712/pmo/internal/index"
)

func TestParseQueryIsPlainWords(t *testing.T) {
	for text, want := range map[string]query{
		"Merge Docs":         {words: []string{"merge", "docs"}},
		`"a" AND (b* OR -c)`: {words: []string{"a", "and", "b", "or", "c"}},
		"push-back":          {words: []string{"push", "back"}},
		"合并 test":            {words: []string{"test"}, runs: []string{"合并"}},
		"中文内容和english":       {words: []string{"english"}, runs: []string{"中文内容和"}},
		`'"*:^()\`:           {},
		"":                   {},
		"naïve café 42":      {words: []string{"naïve", "café", "42"}},
	} {
		got := parseQuery(text)
		if !slices.Equal(got.words, want.words) || !slices.Equal(got.runs, want.runs) {
			t.Errorf("parseQuery(%q) = %+v, want %+v", text, got, want)
		}
	}
}

func TestSnippetShowsAboutTwelveWordsAroundTheFirstMatch(t *testing.T) {
	text := "one two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen merged sixteen after"
	got, ok := snippetOf(parseQuery("merg"), text)
	if !ok {
		t.Fatal("no match")
	}
	want := "…seven eight nine ten eleven twelve thirteen fourteen fifteen «merged» sixteen after"
	if got != want {
		t.Errorf("snippet = %q, want %q", got, want)
	}
	if n := len(strings.Fields(got)); n > snippetWords+2 {
		t.Errorf("%d words", n)
	}
	// the start of a text, newlines collapsed, a match in the middle of a hyphenated word, and several matches
	got, _ = snippetOf(parseQuery("back docs"), "Push-back\nand the\ndocs here")
	if got != "Push-«back» and the «docs» here" {
		t.Errorf("snippet = %q", got)
	}
	if _, ok := snippetOf(parseQuery("zzz"), text); ok {
		t.Error("no match, no snippet")
	}
	// a long run of Chinese has no spaces, so it is cut around the match by characters
	long := strings.Repeat("前", 80) + "合并" + strings.Repeat("后", 80)
	got, _ = snippetOf(parseQuery("合并"), long)
	if !strings.Contains(got, "«合并»") || len([]rune(got)) > 80 || !strings.HasPrefix(got, "…") || !strings.HasSuffix(got, "…") {
		t.Errorf("snippet = %q", got)
	}
	// the summary is looked at before the note, body, and the title last
	r := index.Row{Title: "merge title", Summary: "merge in the summary", Note: "merge in note"}
	if s := snippet(parseQuery("merge"), r, "merge in the body"); s != "«merge» in the summary" {
		t.Errorf("snippet = %q", s)
	}
	if s := snippet(parseQuery("note"), index.Row{Title: "title", Note: "等待权衡 note handoff"}, "body"); s != "等待权衡 «note» handoff" {
		t.Errorf("note snippet = %q", s)
	}
	if s := snippet(parseQuery("merge"), index.Row{Title: "merge title"}, ""); s != "«merge» title" {
		t.Errorf("snippet = %q", s)
	}
}

func TestSearchMixedCJKAndNotes(t *testing.T) {
	rows := []index.Row{
		{ID: "cjk-api", Title: "中文API接口", Summary: "离线面板缺少目录导航"},
		{ID: "noted-item", Title: "Cross session handoff", Note: "等待人类确认合并merge方案"},
	}
	bodies := map[string]string{
		"cjk-api":    "支持中文与英文混排。",
		"noted-item": "正文只有背景说明。",
	}
	cases := map[string][]string{
		"api":     {"cjk-api"},
		"中文API":   {"cjk-api"},
		"目录":      {"cjk-api"},
		"merge":   {"noted-item"},
		"合并merge": {"noted-item"},
		"等待人类":    {"noted-item"},
	}
	for raw, want := range cases {
		if got := search(rows, bodies, parseQuery(raw)); !slices.Equal(got, want) {
			t.Errorf("search(%q) = %v, want %v", raw, got, want)
		}
	}
}

func TestWrapCell(t *testing.T) {
	if got := wrapCell(nil); !slices.Equal(got, []string{"·"}) {
		t.Errorf("empty cell %q", got)
	}
	if got := wrapCell([]string{"a", "b"}); !slices.Equal(got, []string{"a, b"}) {
		t.Errorf("%q", got)
	}
	ids := []string{"aaaaaaaaaaaa-1", "aaaaaaaaaaaa-2", "aaaaaaaaaaaa-3", "aaaaaaaaaaaa-4", "aaaaaaaaaaaa-5"}
	got := wrapCell(ids)
	if !slices.Equal(got, []string{"aaaaaaaaaaaa-1, aaaaaaaaaaaa-2,", "aaaaaaaaaaaa-3, aaaaaaaaaaaa-4,", "aaaaaaaaaaaa-5"}) {
		t.Errorf("%q", got)
	}
	// one ID wider than the cell stays whole
	if got := wrapCell([]string{strings.Repeat("x", 40), "y"}); len(got) != 2 || len(got[0]) != 41 {
		t.Errorf("%q", got)
	}
}
