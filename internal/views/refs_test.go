package views

import "testing"

// Refs counts the references it gives, gives none when they are hidden, and a nil one gives all and counts none.
func TestRefsCountWhatTheyShow(t *testing.T) {
	t.Parallel()
	var shown Refs
	if shown.ID("a") != "a" || shown.Bracket("b") != " [b]" || !shown.Shown() {
		t.Error("a Refs that shows")
	}
	hidden := Refs{Hidden: true}
	if hidden.ID("a") != "" || hidden.Bracket("b") != "" || hidden.Shown() {
		t.Error("a Refs that hides")
	}
	hidden.Mark()
	if hidden.Shown() {
		t.Error("a hidden Refs counted a mark")
	}
	var none *Refs
	if none.ID("a") != "a" || none.Shown() || none.Hides() {
		t.Error("a nil Refs")
	}
	if got := Cols("a", "", "b"); got != "a  b" {
		t.Errorf("Cols: %q", got)
	}
}
