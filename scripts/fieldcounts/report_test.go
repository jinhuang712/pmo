package main

import (
	"slices"
	"strings"
	"testing"
)

func TestFormatReport(t *testing.T) {
	got := tallySyntheticSession(t)
	reportLines := strings.Split(formatReport(got, 1, 1), "\n")
	if reportLines[0] != "sessions 0, with pmo 1; shell calls with pmo 4; calls of pmo 6" {
		t.Errorf("header = %q", reportLines[0])
	}
	for _, want := range []string{
		"       2   33%  show",
		"failed: 1 lines in 1 of 4 shell calls",
		"       1   50%  cut",
		"hint lines 2, with the cue 2, the cue alone 1; note lines with the cue 0",
		"of 6 calls: stderr thrown away in 1, --no-ids in 1",
		"replies to a person 2; with an ID of 1 looked for: 1; with a pmo command: 1",
	} {
		if !slices.Contains(reportLines, want) {
			t.Errorf("report missing line %q\n%s", want, strings.Join(reportLines, "\n"))
		}
	}
	if rows := topSessionReads(got.readOf, 0); len(rows) != 0 {
		t.Errorf("topSessionReads limit=0 returned %d rows, want 0", len(rows))
	}
}
