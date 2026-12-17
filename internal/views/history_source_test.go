package views

import "testing"

func TestMemoHistoryCachesAncestorPerPair(t *testing.T) {
	nilMemo := MemoHistory(HistorySource{})
	if nilMemo.Ancestor != nil {
		t.Fatal("MemoHistory(nil Ancestor) should preserve nil")
	}
	calls := 0
	memo := MemoHistory(HistorySource{
		Ancestor: func(earlier, later string) (bool, bool) {
			calls++
			return earlier == "c1" && later == "c2", true
		},
	})
	for range 3 {
		inc, known := memo.Ancestor("c1", "c2")
		if !inc || !known {
			t.Fatalf("c1->c2 = (%v, %v), want (true, true)", inc, known)
		}
	}
	inc, known := memo.Ancestor("c2", "c1")
	if inc || !known {
		t.Fatalf("c2->c1 = (%v, %v), want (false, true)", inc, known)
	}
	if calls != 2 {
		t.Fatalf("Ancestor called %d times, want 2", calls)
	}
}
