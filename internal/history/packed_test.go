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
	m1, p1, err := parse(first, nil, nil)
	if err != nil || p1.Len() != 2 {
		t.Fatal(err, p1)
	}
	m2, p2, err := parse(second, m1, p1)
	if err != nil {
		t.Fatal(err)
	}
	if m2.Items["ant"] != m1.Items["ant"] {
		t.Error("an item with the same fingerprint was opened again")
	}
	if m2.Items["bee"] == m1.Items["bee"] || m2.Items["bee"].Title != "Bee two" {
		t.Errorf("a changed item: %+v", m2.Items["bee"])
	}
	for id, same := range map[string]bool{"ant": true, "bee": false} {
		was, _ := p1.Sum(id)
		if now, ok := p2.Sum(id); !ok || (now == was) != same {
			t.Errorf("the fingerprint of %s: %x, then %x", id, was, now)
		}
	}
	if _, file, err := parse([]byte("pmo 1\n"), m2, p2); err != nil || file != nil {
		t.Errorf("a text version has no packed file: %v %v", file, err)
	}
}
