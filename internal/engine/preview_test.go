package engine

import (
	"slices"
	"testing"
)

func TestAPreviewNamesTheStoreFirstAndEachFileOnce(t *testing.T) {
	t.Parallel()
	p := &Preview{store: "project.pmo"}
	got := p.settled([]DocResult{
		{"A.md", "out-of-date"}, {"B.md", "current"}, {"C.md", "missing"}, {"D.md", "stale"}, {"A.md", "out-of-date"},
	})
	want := []DocResult{{"A.md", "wrote"}, {"B.md", "unchanged"}, {"C.md", "wrote"}, {"D.md", "removed"}, {"A.md", "wrote"}}
	if !slices.Equal(got, want) {
		t.Errorf("settled: %v, want %v", got, want)
	}
	if files := p.Files(); !slices.Equal(files, []string{"project.pmo", "A.md", "C.md", "D.md"}) {
		t.Errorf("files: %v", files)
	}
}

func TestNoPreviewLeavesTheResultsAlone(t *testing.T) {
	t.Parallel()
	var p *Preview
	in := []DocResult{{"A.md", "out-of-date"}}
	if got := p.settled(in); !slices.Equal(got, in) {
		t.Errorf("settled: %v", got)
	}
}
