package views

import (
	"slices"
	"testing"

	"github.com/jinhuang712/pmo/internal/store"
)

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

func TestMemoHistoryReadsTheStoreOfACommitOnce(t *testing.T) {
	if MemoHistory(HistorySource{}).Stores != nil {
		t.Fatal("MemoHistory(nil Stores) should preserve nil")
	}
	var asked [][]string
	fail := true
	memo := MemoHistory(HistorySource{
		Stores: func(commits []string) map[string]*store.Model {
			asked = append(asked, slices.Clone(commits))
			if fail {
				return nil
			}
			out := map[string]*store.Model{}
			for _, c := range commits {
				if c != "gone" {
					out[c] = store.New()
				}
			}
			return out
		},
	})
	if got := memo.Stores([]string{"c1"}); got != nil {
		t.Fatalf("a read that git failed = %v, want nil", got)
	}
	fail = false
	first := memo.Stores([]string{"c1", "gone"})
	if len(first) != 1 || first["c1"] == nil {
		t.Fatalf("stores = %v, want the one of c1 alone", first)
	}
	again := memo.Stores([]string{"gone", "c2", "c1"})
	if len(again) != 2 || again["c1"] != first["c1"] || again["c2"] == nil {
		t.Fatalf("stores = %v, want c1 as it was read before, and c2", again)
	}
	want := [][]string{{"c1"}, {"c1", "gone"}, {"c2"}}
	if !slices.EqualFunc(asked, want, slices.Equal) {
		t.Errorf("asked git for %v, want %v", asked, want)
	}
}
