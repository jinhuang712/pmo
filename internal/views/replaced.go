package views

import (
	"slices"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// Replacement says what replaced a decision or a design rule, and which guidance is current now.
type Replacement = index.Replaced

// Replacements finds, for each item that a replaces link names, what replaced it.
func Replacements(p *preset.Preset, links []index.LinkRow) map[string]Replacement {
	by := map[string][]string{}
	for _, l := range links {
		if l.Type == p.ReplaceLink { // an item that replaces itself is a loop of one
			by[l.Dst] = append(by[l.Dst], l.Src)
		}
	}
	out := map[string]Replacement{}
	for id, srcs := range by {
		slices.Sort(srcs)
		w := chainWalk{by: by, state: map[string]int{}}
		w.walk(id)
		slices.Sort(w.current)
		out[id] = Replacement{By: slices.Compact(srcs), Current: nonNil(w.current), Loop: w.loop}
	}
	return out
}

// chainWalk follows the replaces links from an item to the ends of its chains.
type chainWalk struct {
	by      map[string][]string
	state   map[string]int // 1 while an item is on the way, 2 once it is passed
	current []string
	loop    bool
}

func (w *chainWalk) walk(id string) {
	w.state[id] = 1
	for _, next := range w.by[id] {
		switch {
		case w.state[next] == 1:
			w.loop = true
		case w.state[next] == 2:
		case len(w.by[next]) == 0:
			w.state[next] = 2
			w.current = append(w.current, next)
		default:
			w.walk(next)
		}
	}
	w.state[id] = 2
}
