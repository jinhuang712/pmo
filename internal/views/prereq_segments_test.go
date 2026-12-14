package views

import (
	"fmt"
	"testing"
)

// The road is cut after each milestone: a wait within a segment, or from a milestone into the next, is a line, and
// one that reaches across a segment is a mark; each segment is a tree of its stops, tied off by its milestone.
func TestPrereqSegments(t *testing.T) {
	q := &prereqs{gate: map[string]bool{"cfc": true, "ppv": true, "T": true}}
	reduced := map[string][]string{"34": {"33"}, "ppv": {"cfc", "34"}, "36": {"33", "35"}, "37": {"36"}, "38": {"36"}, "T": {"ppv", "37", "38"}}
	c := q.segments("T", []string{"cfc", "33", "34", "ppv", "35", "36", "37", "38", "T"}, reduced)
	if got := fmt.Sprint(c.seg["cfc"], c.seg["34"], c.seg["ppv"], c.seg["35"], c.seg["T"]); got != "0 1 1 2 2" {
		t.Errorf("segments %s", got)
	}
	if fmt.Sprint(c.across) != "map[36:[33]]" || fmt.Sprint(c.lines["ppv"], c.lines["T"]) != "[cfc 34] [ppv 37 38]" {
		t.Errorf("across %v, lines %v", c.across, c.lines)
	}
	var shape func(bs []*Branch) string
	shape = func(bs []*Branch) string {
		s := ""
		for _, b := range bs {
			s += b.ID
			if len(b.Children) > 0 {
				s += "(" + shape(b.Children) + ")"
			}
			s += " "
		}
		return s
	}
	got := ""
	for _, s := range c.blocks("awaited-by") {
		got += "[" + shape(s.Tree) + "> " + s.End + "] "
	}
	if got != "[> cfc] [33(34 ) > ppv] [35(36(37 38 ) ) > T] " {
		t.Errorf("blocks %s", got)
	}
}
