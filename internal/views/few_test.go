package views

import "testing"

func TestFewKeepsTheFirstOfEachGroupInItsOrder(t *testing.T) {
	f := &Few{N: 2}
	if n := f.take("open P0/P1", 4); n != 2 {
		t.Fatalf("take: %d", n)
	}
	f.take("incoming", 3)
	f.take("questions", 9)
	if s := f.String(); s != "2 of 4 open P0/P1, 1 of 3 incoming and 7 of 9 questions" {
		t.Errorf("left out: %q", s)
	}
	if all := (&Few{}).take("open P0/P1", 4); all != 4 {
		t.Errorf("no limit keeps all: %d", all)
	}
}
