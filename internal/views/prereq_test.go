package views

import (
	"fmt"
	"testing"
)

// The milestone of the drawings: three stops that can start, a fork at 33, a shared 36, and a join at the target.
// The waits that another path gives are left out, the longest chain runs straight on row 0, the others sit above and
// below where their neighbours pull them, and the line from ppv to the target keeps a row of its own past 38.
func TestPrereqLayout(t *testing.T) {
	before := map[string][]string{
		"T": {"ppv", "36", "37", "38"}, "ppv": {"cfc", "33"}, "36": {"33", "35"}, "37": {"33", "36"}, "38": {"33", "36"},
		"cfc": {}, "33": {}, "35": {},
	}
	reduced := reduce(before)
	if got := fmt.Sprint(reduced["T"], reduced["37"], reduced["38"], reduced["36"]); got != "[ppv 37 38] [36] [36] [33 35]" {
		t.Errorf("reduced: %s", got)
	}
	l := newLayout("T", []string{"cfc", "33", "ppv", "35", "36", "37", "38", "T"}, reduced)
	nodes, edges := l.place()
	got := map[string][2]int{}
	for _, n := range nodes {
		got[n.ID] = [2]int{n.Col, n.Row}
	}
	want := map[string][2]int{"cfc": {0, -1}, "33": {0, 0}, "35": {0, 1}, "ppv": {1, -1}, "36": {1, 0}, "37": {2, 0}, "38": {2, 1}, "T": {3, 0}}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("places:\n got %v\nwant %v", got, want)
	}
	for _, e := range edges {
		if nodes[e.From].ID == "ppv" && fmt.Sprint(e.Rows) != "[-1 -1 0]" {
			t.Errorf("the line from ppv to the target runs on %v", e.Rows)
		}
	}
	if len(edges) != 9 {
		t.Errorf("%d edges, want the 9 that no other path gives", len(edges))
	}
}
