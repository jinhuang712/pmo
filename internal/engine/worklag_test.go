package engine

import (
	"testing"

	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
)

func TestWorkItemsDiffer(t *testing.T) {
	t.Parallel()
	checkWorkDiffModel(t, store.TextForm)
	checkWorkDiffModel(t, store.PackedForm)
}

func checkWorkDiffModel(t *testing.T, form store.Form) {
	t.Helper()
	base := &store.Model{Version: store.FormatVersion, Form: store.TextForm, Items: map[string]*store.Item{
		"feat-a": {ID: "feat-a", Kind: "feature", Title: "Feat A", Status: "agreed", Rank: "a"},
		"rule-a": {ID: "rule-a", Kind: "design", Title: "Rule A", Body: "original"},
		"docs":   {ID: "docs", Kind: "doc", Title: "Guide", Path: "GUIDE.md", Body: "v1"},
	}}
	nonWork := cloneStoreModel(base)
	nonWork.Items["rule-a"].Body = "updated"
	nonWork.Items["docs"].Body = "v2"
	nonWork.Items["rule-b"] = &store.Item{ID: "rule-b", Kind: "design", Title: "Rule B"}
	nonWork.Items["feat-a"].Rank = "m"

	withIssue := cloneStoreModel(nonWork)
	withIssue.Items["gap"] = &store.Item{ID: "gap", Kind: "issue", Title: "Gap", Status: "idea"}

	withStatusMove := cloneStoreModel(nonWork)
	withStatusMove.Items["feat-a"].Status = "building"

	baseBytes := encodeModelBytes(t, base, form)
	nonWorkBytes := encodeModelBytes(t, nonWork, form)
	withIssueBytes := encodeModelBytes(t, withIssue, form)
	withMoveBytes := encodeModelBytes(t, withStatusMove, form)

	if trackedItemsDiffer(baseBytes, nonWorkBytes, preset.V1) {
		t.Errorf("form=%v: design/doc/rank-only change flagged as tracked work", form)
	}
	if !trackedItemsDiffer(baseBytes, withIssueBytes, preset.V1) {
		t.Errorf("form=%v: added issue not detected as tracked work", form)
	}
	if !trackedItemsDiffer(baseBytes, withMoveBytes, preset.V1) {
		t.Errorf("form=%v: feature status change not detected as tracked work", form)
	}
	if !trackedItemsDiffer(nil, baseBytes, preset.V1) {
		t.Errorf("form=%v: initial tracked store should differ from nil", form)
	}
}

func cloneStoreModel(src *store.Model) *store.Model {
	m := &store.Model{Version: store.FormatVersion, Form: store.TextForm, Items: map[string]*store.Item{}}
	for id, it := range src.Items {
		cp := *it
		m.Items[id] = &cp
	}
	return m
}

func encodeModelBytes(t *testing.T, m *store.Model, form store.Form) []byte {
	t.Helper()
	cp := cloneStoreModel(m)
	if form == store.PackedForm {
		cp.Pack()
	}
	out, err := cp.File()
	if err != nil {
		t.Fatalf("m.File: %v", err)
	}
	return out
}
