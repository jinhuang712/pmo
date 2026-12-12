package views

import "testing"

func TestFewKeepsTheFirstOfEachGroupInItsOrder(t *testing.T) {
	items := []InboxItem{{ID: "a", ChangedAt: 1}, {ID: "b", ChangedAt: 5}, {ID: "c", ChangedAt: 3}, {ID: "d", ChangedAt: 4}}
	f := &Few{N: 2}
	got := leading(f, "building", items) // building lists the work stuck longest first, so that is what stays
	if len(got) != 2 || got[0].ID != "a" || got[1].ID != "b" {
		t.Fatalf("leading: %+v", got)
	}
	f.take("recent", 3)
	f.take("noted", 9)
	if s := f.String(); s != "2 of 4 building, 1 of 3 recent and 7 of 9 noted" {
		t.Errorf("left out: %q", s)
	}
	if all := leading(&Few{}, "building", items); len(all) != 4 {
		t.Errorf("no limit keeps all: %+v", all)
	}
}
