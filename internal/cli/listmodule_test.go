package cli

import "testing"

// The module of an item from another module stands before its number in one column, and alone when numbers are hidden.
func TestModuleBeforeNumber(t *testing.T) {
	t.Parallel()
	if got := moduleBeforeNumber("runtime", "4.2"); got != "runtime 4.2" {
		t.Errorf("got %q", got)
	}
	if got := moduleBeforeNumber("Gotato Runtime", ""); got != "Gotato Runtime" {
		t.Errorf("got %q", got)
	}
}
