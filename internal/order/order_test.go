package order

import (
	"cmp"
	"slices"
	"testing"

	"github.com/jinhuang712/pmo/internal/testutil"
)

// Equal elements come out in the order that the sort of the library leaves them in, so a call can move from one to the
// other and no output changes.
func TestBySortsAsTheLibraryDoes(t *testing.T) {
	t.Parallel()
	type pair struct{ key, at int }
	rng := testutil.NewRng(7)
	byKey := func(a, b pair) int { return cmp.Compare(a.key, b.key) }
	for n := range 200 {
		list := make([]pair, n)
		for i := range list {
			list[i] = pair{key: rng.Intn(1 + n/3), at: i}
		}
		want := slices.Clone(list)
		slices.SortFunc(want, byKey)
		By(list, byKey)
		if !slices.Equal(list, want) {
			t.Fatalf("%d elements: %v, want %v", n, list, want)
		}
	}
}
