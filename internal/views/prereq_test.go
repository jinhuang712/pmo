package views

import (
	"fmt"
	"testing"
)

// The order of the road gives way to a wait: a stop never stands before one it waits for.
func TestRoadOrderKeepsTheWaits(t *testing.T) {
	got := roadOrder([]string{"a", "b", "c"}, map[string][]string{"a": {"c"}})
	if fmt.Sprint(got) != "[b c a]" {
		t.Errorf("order %v, want [b c a]", got)
	}
}
