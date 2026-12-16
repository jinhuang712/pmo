package engine

import (
	"slices"

	"github.com/jinhuang712/pmo/internal/rank"
)

// placeSteps ranks the insertion and the work that has to be ordered before it.
func placeSteps(work []workPlace, start, end int, named []string) []string {
	low, high := stepAt(work, start-1), stepAt(work, end)
	if holdsOrder(work[start:end], low, high) {
		return nil
	}
	start, steps := fitSteps(work, start, end)
	var extra []string
	for i, step := range steps {
		p := work[start+i]
		if p.step() == step {
			continue
		}
		p.setStep(step)
		if !slices.Contains(named, p.it.ID) {
			extra = append(extra, p.it.ID)
		}
	}
	return extra
}

func holdsOrder(work []workPlace, low, high string) bool {
	for _, p := range work {
		s := p.step()
		if s <= low || (high != "" && s >= high) {
			return false
		}
		low = s
	}
	return true
}

// fitSteps keeps the surrounding steps. A tie or a gap without a legal rank
// may require moving an adjacent step. Try the closest usable bounds first.
func fitSteps(work []workPlace, start, end int) (int, []string) {
	for extra := 0; ; extra++ {
		left := start - extra
		if steps := stepsBetween(work, left, end); steps != nil {
			return left, steps
		}
		// The right edge always fits at the latest when it reaches the
		// end of work, where there is no upper bound.
		if extra > 0 {
			if steps := stepsBetween(work, start, end+extra); steps != nil {
				return start, steps
			}
		}
	}
}

func stepsBetween(work []workPlace, start, end int) []string {
	if start < 0 {
		return nil
	}
	low, high := stepAt(work, start-1), stepAt(work, end)
	var steps []string
	for range work[start:end] {
		step, err := rank.Between(low, high)
		if err != nil {
			return nil
		}
		steps = append(steps, step)
		low = step
	}
	return steps
}

func stepAt(work []workPlace, i int) string {
	if i < 0 || i == len(work) {
		return ""
	}
	return work[i].step()
}
