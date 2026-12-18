package store

import (
	"slices"
	"testing"
)

func TestNormalizedHeadsCopiesOnlyChangedItems(t *testing.T) {
	m := New()
	target := &Item{ID: "target", Was: []string{"former"}}
	old := Link{Type: "delivers", Target: "former"}
	cur := Link{Type: old.Type, Target: "target"}
	source := &Item{
		ID: "source", Parent: "former", Links: []Link{old}, Body: "See [[former]].",
		LinkValues: map[Link][]KV{old: {{Key: StepKey, Value: "a1"}}},
	}
	m.Put(target)
	m.Put(source)

	n, rewrite := m.NormalizedHeads()
	got := n.Items["source"]
	if n.Items["target"] != target || got == source {
		t.Fatal("normalization should copy only the changed item")
	}
	if got.Parent != "target" || !slices.Equal(got.Links, []Link{cur}) ||
		got.LinkValue(cur, StepKey) != "a1" || got.Body != source.Body || rewrite("former") != "target" {
		t.Errorf("normalized source: %+v", got)
	}
	if source.Parent != "former" || !slices.Equal(source.Links, []Link{old}) ||
		source.LinkValue(old, StepKey) != "a1" || source.LinkValue(cur, StepKey) != "" {
		t.Errorf("original source changed: %+v", source)
	}
}
