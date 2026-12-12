package engine

import (
	"slices"
	"testing"
)

func TestAPreviewNamesTheStoreFirstAndEachFileOnce(t *testing.T) {
	t.Parallel()
	p := &Preview{store: "project.pmo"}
	got := p.settled([]DocResult{
		{File: "A.md", Action: "out-of-date"}, {File: "B.md", Action: "current"}, {File: "C.md", Action: "missing"}, {File: "D.md", Action: "stale"}, {File: "A.md", Action: "out-of-date"},
	})
	want := []DocResult{{File: "A.md", Action: "wrote"}, {File: "B.md", Action: "unchanged"}, {File: "C.md", Action: "wrote"}, {File: "D.md", Action: "removed"}, {File: "A.md", Action: "wrote"}}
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
	in := []DocResult{{File: "A.md", Action: "out-of-date"}}
	if got := p.settled(in); !slices.Equal(got, in) {
		t.Errorf("settled: %v", got)
	}
}
