package views

import "testing"

func TestFewKeepsTheNewestInTheirOrder(t *testing.T) {
	items := []InboxItem{{ID: "a", ChangedAt: 1}, {ID: "b", ChangedAt: 5}, {ID: "c", ChangedAt: 3}, {ID: "d", ChangedAt: 4}}
	f := &Few{N: 2}
	got := newest(f, "building", items)
	if len(got) != 2 || got[0].ID != "b" || got[1].ID != "d" {
		t.Fatalf("newest: %+v", got)
	}
	f.take("recent", 3)
	f.take("noted", 9)
	if s := f.String(); s != "2 of 4 building, 1 of 3 recent and 7 of 9 noted" {
		t.Errorf("left out: %q", s)
	}
	if all := newest(&Few{}, "building", items); len(all) != 4 {
		t.Errorf("no limit keeps all: %+v", all)
	}
}
