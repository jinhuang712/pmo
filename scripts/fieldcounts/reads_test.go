package main

import (
	"maps"
	"strings"
	"testing"
)

func TestReadAgainCountsOnlyWhatNoWriteExplains(t *testing.T) {
	filler := make([]shellCall, nextCallsWindow)
	for i := range filler {
		filler[i].input = "pmo summary"
	}
	far := append(append([]shellCall{{input: "pmo show an-item"}}, filler...), shellCall{input: "pmo show an-item"})
	cases := []struct {
		name  string
		calls []shellCall
		want  map[string]int
	}{
		{"in the same call", []shellCall{{input: "pmo show an-item | head -3; pmo show an-item --whole"}}, map[string]int{"default, cut": 1}},
		{"in a later call", []shellCall{{input: "pmo show an-item"}, {input: "ls; pmo show other-item an-item"}}, map[string]int{"default, as printed": 1}},
		{"after a write of it", []shellCall{{input: "pmo show an-item"}, {input: `pmo set an-item note="x"`}, {input: "pmo show an-item"}}, map[string]int{}},
		{"after a write of another", []shellCall{{input: "pmo show an-item"}, {input: "pmo link one-item blocks two-item"}, {input: "pmo show an-item"}}, map[string]int{"default, as printed": 1}},
		{"another item", []shellCall{{input: "pmo show an-item"}, {input: "pmo show other-item"}}, map[string]int{}},
		{"past the window", far, map[string]int{}},
	}
	for _, tc := range cases {
		got := newTally()
		countSession(got, "s", tc.calls, nil, nil)
		if !maps.Equal(got.again, tc.want) {
			t.Errorf("%s: again = %v, want %v", tc.name, got.again, tc.want)
		}
	}
}

func TestReportSaysTheShareReadAgainOfEachWay(t *testing.T) {
	got := newTally()
	// The read in the loop names no item, so nobody can tell whether it is read again, and the share leaves it out.
	calls := []shellCall{{input: "pmo show an-item | head -3"}, {input: "pmo show an-item | head -9"}, {input: "for i in $all; do pmo show $i | head -9; done"}}
	countSession(got, "s", calls, nil, nil)
	want := "\nof those that name their item, read again within the next 10 shell calls with no write of it between\n       1 of      2   50%  default, cut\n"
	if report := formatReport(got, 0, 1); !strings.Contains(report, want) {
		t.Errorf("report missing %q:\n%s", want, report)
	}
}
