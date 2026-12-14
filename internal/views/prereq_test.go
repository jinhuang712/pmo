package views

import (
	"fmt"
	"testing"
)

// The milestone of the drawings, with the checkpoints before it by its place: three stops that wait for nothing, a
// fork at 33, a shared 36, and a join at the target. The waits that another path gives are left out, one stop stands
// in each column in the order of the road, the longest chain runs straight on row 0 with its lines, and the others
// sit where the lines into them come from.
func TestPrereqLayout(t *testing.T) {
	before := map[string][]string{
		"T": {"ppv", "36", "37", "38", "33", "34", "35"}, "ppv": {"cfc", "33", "34"}, "34": {"33"}, "36": {"33", "35"},
		"37": {"33", "36"}, "38": {"33", "36"}, "cfc": {}, "33": {}, "35": {},
	}
	reduced := reduce(before)
	if got := fmt.Sprint(reduced["T"], reduced["ppv"], reduced["37"], reduced["36"]); got != "[ppv 37 38] [cfc 34] [36] [33 35]" {
		t.Errorf("reduced: %s", got)
	}
	l := newLayout("T", []string{"cfc", "33", "34", "ppv", "35", "36", "37", "38", "T"}, reduced)
	nodes, edges := l.place()
	got := map[string][2]int{}
	for _, n := range nodes {
		got[n.ID] = [2]int{n.Col, n.Row}
	}
	want := map[string][2]int{"cfc": {0, -1}, "33": {1, 0}, "34": {2, 0}, "ppv": {3, 0}, "35": {4, 2}, "36": {5, 1}, "37": {6, 1}, "38": {7, 2}, "T": {8, 0}}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("places:\n got %v\nwant %v", got, want)
	}
	runs := map[string]string{}
	for _, e := range edges {
		runs[nodes[e.From].ID+">"+nodes[e.To].ID] = fmt.Sprint(e.Rows)
	}
	if runs["ppv>T"] != "[0 0 0 0 0 0]" || runs["33>36"] != "[0 1 1 1 1]" || runs["36>38"] != "[1 2 2]" {
		t.Errorf("the lines run on %v", runs)
	}
	if len(edges) != 10 {
		t.Errorf("%d edges, want the 10 that no other path gives", len(edges))
	}
}

// The order of the road gives way to a wait: a stop never stands before one it waits for.
func TestRoadOrderKeepsTheWaits(t *testing.T) {
	got := roadOrder([]string{"a", "b", "c"}, map[string][]string{"a": {"c"}})
	if fmt.Sprint(got) != "[b c a]" {
		t.Errorf("order %v, want [b c a]", got)
	}
}
