package views

import "testing"

// A grid lines its columns up under their heads, marks an empty cell, and leaves no space at the end of a line.
func TestAGridLinesUpItsColumns(t *testing.T) {
	g := Grid{Rows: []string{"must-have", "-"}, Cols: []string{"S", "-"}, Cells: [][][]string{{{"push-back"}, nil}, {nil, {"a", "b"}}}}
	want := "           S          -\n" +
		"---------  ---------  ----\n" +
		"must-have  push-back  ·\n" +
		"-          ·          a, b\n"
	if got := g.Text(); got != want {
		t.Errorf("grid:\n%s\nwant:\n%s", got, want)
	}
}
