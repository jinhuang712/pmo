package store

import (
	"bytes"
	"slices"
	"testing"
)

func TestPackedBodyReadsActiveEntries(t *testing.T) {
	updated, m := packedBodyFixture(t)
	lazy, err := parseHeads(updated)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"base-ref", "kept-ref", "removed", "lost-ref", "new-ref", "added", "target"} {
		got, err := lazy.Body(id)
		var want string
		if it := m.Items[id]; it != nil {
			want = it.Body
		}
		if err != nil || got != want {
			t.Errorf("Body(%q) = %q, %v; want %q", id, got, err, want)
		}
	}
	checkPackedReferrers(t, lazy)
	if !lazy.lazy || lazy.Items["base-ref"].Body != "" {
		t.Error("a targeted read hydrated the model")
	}
	if err := lazy.Hydrate(); err != nil {
		t.Fatal(err)
	}
	checkPackedReferrers(t, lazy)
	if lazy.Items["base-ref"].Body != m.Items["base-ref"].Body {
		t.Error("hydration did not restore the body")
	}
}

func packedBodyFixture(t *testing.T) ([]byte, *Model) {
	t.Helper()
	base := New()
	for id, body := range map[string]string{
		"target":   "",
		"base-ref": "A reference to [[target]].",
		"kept-ref": "An unchanged body pointing to [[target]].",
		"removed":  "The deleted item points to [[target]].",
		"lost-ref": "The old body points to [[target]].",
		"new-ref":  "The old body has no reference.",
		"code":     "`[[target]]`\n\n~~~\n[[former-name]]\n~~~",
	} {
		base.Put(&Item{ID: id, Kind: "feature", Body: body})
	}
	base.Items["target"].Was = []string{"former-name"}
	base.Pack()
	original, err := base.File()
	if err != nil {
		t.Fatal(err)
	}
	m, err := Parse(original)
	if err != nil {
		t.Fatal(err)
	}
	delete(m.Items, "removed")
	m.Items["kept-ref"].Title = "Only the head changed"
	m.Items["lost-ref"].Body = "The new body has no reference."
	m.Items["new-ref"].Body = "The new body points to [[former-name]]."
	m.Put(&Item{ID: "added", Kind: "feature", Body: "See [[target]]."})
	updated, err := m.File()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(updated[17:], original[17:]) {
		t.Fatal("fixture must preserve the original pack base beneath the changes")
	}

	return updated, m
}

func checkPackedReferrers(t *testing.T, m *Model) {
	t.Helper()
	got, err := m.ReferredBy("target", "former-name")
	slices.Sort(got)
	want := []string{"added", "base-ref", "kept-ref", "new-ref"}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("ReferredBy = %v, %v; want %v", got, err, want)
	}
}
