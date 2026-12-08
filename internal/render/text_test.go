package render

import "testing"

func TestAsText(t *testing.T) {
	for in, want := range map[string]string{
		"Plain words, 100% & more!":  "Plain words, 100% & more!",
		"pmo set <id>":               `pmo set \<id>`,
		"`pmo set <id> *x*` in code": "`pmo set <id> *x*` in code",
		"``a ` b`` and *x*":          "``a ` b`` and \\*x\\*",
		"one ` tick":                 "one \\` tick",
		"2 * 3":                      `2 \* 3`,
		"a[0] and [x](y)":            `a\[0] and \[x](y)`,
		"snake_case_name":            "snake_case_name",
		"_private_ and __init__":     `\_private\_ and \_\_init\_\_`,
		"about ~100 ms":              "about ~100 ms",
		"~~gone~~":                   `\~\~gone\~\~`,
		"R&D; AT&T &amp; &#42; &":    `R\&D; AT&T \&amp; \&#42; &`,
		`C:\dir`:                     `C:\\dir`,
		"Written in C #":             `Written in C \#`,
		"C# and #4":                  "C# and #4",
		"中文_标题_和 <b>":                "中文_标题_和 \\<b>",
	} {
		if got := asText(in); got != want {
			t.Errorf("asText(%q) = %q; want %q", in, got, want)
		}
	}
	if got, want := asLabel("a [beta] `x[0]` <b>"), "a \\[beta\\] `x[0]` \\<b>"; got != want {
		t.Errorf("asLabel: %q; want %q", got, want)
	}
}
