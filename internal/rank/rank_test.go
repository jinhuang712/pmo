package rank

import (
	"errors"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/jinhuang712/pmo/internal/testutil"
)

func mustBetween(t *testing.T, a, b string) string {
	t.Helper()
	r, err := Between(a, b)
	if err != nil {
		t.Fatalf("Between(%q, %q): %v", a, b, err)
	}
	if a != "" && r <= a {
		t.Fatalf("Between(%q, %q) = %q, not above a", a, b, r)
	}
	if b != "" && r >= b {
		t.Fatalf("Between(%q, %q) = %q, not below b", a, b, r)
	}
	if r == "" || strings.HasSuffix(r, "0") {
		t.Fatalf("Between(%q, %q) = %q: empty or ends in 0", a, b, r)
	}
	for i := range len(r) {
		if digit(r[i]) < 0 {
			t.Fatalf("Between(%q, %q) = %q: byte outside the alphabet", a, b, r)
		}
	}
	return r
}

func TestFirst(t *testing.T) {
	if r := mustBetween(t, "", ""); r == "" {
		t.Fatal("empty")
	}
}

func TestRandomInsertions(t *testing.T) {
	rng := testutil.NewRng(7)
	list := []string{mustBetween(t, "", "")}
	for range 10000 {
		i := rng.Intn(len(list) + 1) // 0 is before everything, len is after everything
		var a, b string
		if i > 0 {
			a = list[i-1]
		}
		if i < len(list) {
			b = list[i]
		}
		list = slices.Insert(list, i, mustBetween(t, a, b))
	}
	if !sort.StringsAreSorted(list) {
		t.Fatal("list not sorted")
	}
	for i := 1; i < len(list); i++ {
		if list[i-1] == list[i] {
			t.Fatalf("duplicate rank %q", list[i])
		}
	}
}

func TestRepeatedInsertionAtOneGap(t *testing.T) {
	// always between the first item and the one just inserted: the same gap shrinks every time
	a := mustBetween(t, "", "")
	b := mustBetween(t, a, "")
	for range 2000 {
		b = mustBetween(t, a, b)
	}
	// and the other side of the gap
	a = mustBetween(t, "", "")
	b = mustBetween(t, a, "")
	for range 2000 {
		a = mustBetween(t, a, b)
	}
}

func TestEnds(t *testing.T) {
	first := mustBetween(t, "", "")
	lo := first
	for range 3000 {
		lo = mustBetween(t, "", lo) // always at the start
	}
	hi := first
	for range 3000 {
		hi = mustBetween(t, hi, "") // always at the end
	}
	// appending grows slowly: a few characters per ten appends at worst
	if len(hi) > 400 {
		t.Fatalf("3000 appends gave a rank of %d characters", len(hi))
	}
}

func TestHandWrittenRanks(t *testing.T) {
	cases := [][2]string{{"a0", "a2"}, {"a0", "a1"}, {"a", "b"}, {"a", "a1"}, {"z", ""}, {"", "1"}, {"zz", ""}, {"a9", "aa"}}
	for _, c := range cases {
		mustBetween(t, c[0], c[1])
	}
}

func TestNoRoom(t *testing.T) {
	for _, c := range [][2]string{{"b", "a"}, {"a", "a"}, {"a", "a0"}, {"a0", "a00"}, {"", "0"}, {"", "00"}, {"", "000"}} {
		if _, err := Between(c[0], c[1]); !errors.Is(err, ErrNoRoom) {
			t.Errorf("Between(%q, %q): want ErrNoRoom, got %v", c[0], c[1], err)
		}
	}
}

func TestSpread(t *testing.T) {
	for _, n := range []int{0, 1, 2, 5, 34, 35, 36, 100, 1000, 5000} {
		got := Spread(n)
		if len(got) != n {
			t.Fatalf("Spread(%d) gave %d", n, len(got))
		}
		if !sort.StringsAreSorted(got) {
			t.Fatalf("Spread(%d) not sorted", n)
		}
		for i, r := range got {
			if r == "" || strings.HasSuffix(r, "0") || (i > 0 && got[i-1] == r) {
				t.Fatalf("Spread(%d)[%d] = %q", n, i, r)
			}
		}
		// there is room before, after and between
		if n > 0 {
			mustBetween(t, "", got[0])
			mustBetween(t, got[n-1], "")
		}
		if n > 1 {
			mustBetween(t, got[0], got[1])
		}
	}
}
