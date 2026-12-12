package cli

import (
	"testing"

	"github.com/jinhuang712/pmo/internal/engine"
)

// The links, plans and tags that one commit put in, or took out, of one kind are said on one line.
func TestHistoryFoldsTheLinksOfOneCommit(t *testing.T) {
	line := func(commit, field, from, to, change string) engine.HistoryLine {
		return engine.HistoryLine{Date: "2026-12-13", Commit: commit, Field: field, From: from, To: to, Change: change}
	}
	got := foldHistory([]engine.HistoryLine{
		line("a", engine.FieldItem, "", "x", "added"),
		line("a", engine.FieldLink, "", "relates b", "link + relates b"),
		line("a", engine.FieldLink, "", "relates c", "link + relates c"),
		line("a", engine.FieldLink, "", "blocks d", "link + blocks d"),
		line("a", engine.FieldPlan, "", "cp", "planned in cp"),
		line("a", engine.FieldPlan, "", "cq", "planned in cq"),
		line("b", engine.FieldTag, "t", "", "tag − t"),
		line("b", engine.FieldTag, "", "u", "tag + u"),
		line("c", engine.FieldTag, "", "v", "tag + v"),
	})
	want := []string{"added", "link + relates b, c", "link + blocks d", "planned in cp, cq", "tag − t", "tag + u", "tag + v"}
	if len(got) != len(want) {
		t.Fatalf("got %d lines: %+v", len(got), got)
	}
	for i, w := range want {
		if got[i].Change != w {
			t.Errorf("line %d: %q; want %q", i, got[i].Change, w)
		}
	}
}
