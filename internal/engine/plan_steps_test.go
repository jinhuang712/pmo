package engine

import (
	"slices"
	"testing"

	"github.com/jinhuang712/pmo/internal/store"
)

func TestPlaceStepsKeepsExistingRanksOutsideTheInsertion(t *testing.T) {
	for _, tc := range []struct {
		name       string
		before     []string
		start, end int
		named      []string
		extra      []string
	}{
		{"tie outside the insertion", []string{"a", "a", "", "z"}, 2, 3, []string{"c"}, nil},
		{"insertion breaks a tie", []string{"a", "", "a", "z"}, 1, 2, []string{"b"}, []string{"a"}},
		{"no room before a legacy rank", []string{"", "0", "z"}, 0, 1, []string{"a"}, []string{"b"}},
		{"unordered prefix", []string{"a", "", "", "", ""}, 1, 4, []string{"d"}, []string{"b", "c"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := store.New()
			var work []workPlace
			for i, step := range tc.before {
				work = append(work, workPlace{m: m, it: &store.Item{ID: string(rune('a' + i)), Step: step}})
			}
			if got := placeSteps(work, tc.start, tc.end, tc.named); !slices.Equal(got, tc.extra) {
				t.Fatalf("extra = %v, want %v", got, tc.extra)
			}
			for i, w := range work {
				changed := w.step() != tc.before[i]
				if want := slices.Contains(tc.named, w.it.ID) || slices.Contains(tc.extra, w.it.ID); changed != want {
					t.Errorf("%s step = %q, initial = %q, want change = %t", w.it.ID, w.step(), tc.before[i], want)
				}
			}
		})
	}
}
