package history

import (
	"testing"

	"github.com/jinhuang712/pmo/internal/store"
)

func packedOf(t *testing.T, text string) []byte {
	t.Helper()
	m, err := store.Parse([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	m.Pack()
	data, err := m.File()
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// A packed version opens only the items whose fingerprint differs from the version before, and takes the others as
// they were.
func TestPackedVersionOpensOnlyWhatChanged(t *testing.T) {
	first := packedOf(t, "pmo 2\n\n== ant\nkind: feature\n\ntitle: Ant\n\n== bee\nkind: feature\n\ntitle: Bee\n")
	second := packedOf(t, "pmo 2\n\n== ant\nkind: feature\n\ntitle: Ant\n\n== bee\nkind: feature\n\ntitle: Bee two\n")
	m1, s1, err := parse(first, nil, nil)
	if err != nil || len(s1) != 2 {
		t.Fatal(err, s1)
	}
	m2, s2, err := parse(second, m1, s1)
	if err != nil {
		t.Fatal(err)
	}
	if m2.Items["ant"] != m1.Items["ant"] {
		t.Error("an item with the same fingerprint was opened again")
	}
	if m2.Items["bee"] == m1.Items["bee"] || m2.Items["bee"].Title != "Bee two" {
		t.Errorf("a changed item: %+v", m2.Items["bee"])
	}
	if s2["ant"] != s1["ant"] || s2["bee"] == s1["bee"] {
		t.Error("the fingerprints are wrong")
	}
	if _, sums, err := parse([]byte("pmo 1\n"), nil, nil); err != nil || sums != nil {
		t.Errorf("a text version has no fingerprints: %v %v", sums, err)
	}
}
