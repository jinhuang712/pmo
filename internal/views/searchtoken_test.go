package views

import (
	"slices"
	"strings"
	"testing"
)

// The tokens are SQLite's: letters and digits of any script, folded to lowercase and without diacritics, combining
// marks dropped inside a token and starting none, some letters of a newer Unicode parting words while a code point
// unassigned in SQLite's Unicode makes a token, and a token cut at 32768 bytes. Each case was asked of SQLite's FTS5
// when it was still in the program.
func TestTokensAreTheOnesOfSQLite(t *testing.T) {
	for text, want := range map[string][]string{
		"Merge the DOCS":      {"merge", "the", "docs"},
		"snake_case it's a.b": {"snake", "case", "it", "s", "a", "b"},
		"Café NAÏVE Ñandú":    {"cafe", "naive", "nandu"},
		"naïve ́x":           {"naive", "x"},
		"Straße ﬁle ｆｕｌｌ":     {"straße", "ﬁle", "ｆｕｌｌ"},
		"ΣΊΣΥΦΟΣ ı İ":         {"σίσυφοσ", "ı", "i"},
		"x² ½ 合并merge 🙂":      {"x²", "½", "合并merge", "🙂"},
		"xxᦰyy pqᳲr":          {"xx", "yy", "pq", "r"},
		"₺5":                  {"₺5"},
		"":                    nil,
	} {
		if got := tokens(text); !slices.Equal(got, want) {
			t.Errorf("tokens(%q) = %q, want %q", text, got, want)
		}
	}
	long := tokens(strings.Repeat("a", maxTokenBytes+10) + "b")
	if len(long) != 1 || len(long[0]) != maxTokenBytes {
		t.Errorf("a long token is cut to %d bytes", maxTokenBytes)
	}
}
