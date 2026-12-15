package views

import (
	"fmt"
	"strings"
)

// Few says how many items of each group a text shows: N, or all of them when N is 0. A text that agents read to see
// where a project stands has to be read in one go, and a host of agents cuts a long output. Left gathers what was left
// out, so that one line can say it.
type Few struct {
	N    int
	Left []LeftOut
}

// LeftOut is a group of a text that shows only some of its items.
type LeftOut struct {
	Group        string
	Shown, Total int
}

// take is how many of the total items of a group to show, and keeps what it leaves out.
func (f *Few) take(group string, total int) int {
	if f == nil || f.N == 0 || total <= f.N {
		return total
	}
	f.Left = append(f.Left, LeftOut{Group: group, Shown: f.N, Total: total})
	return f.N
}

// String says what was left out, such as "24 of 29 open P0/P1 and 3 of 8 incoming".
func (f *Few) String() string {
	if f == nil {
		return ""
	}
	parts := make([]string, len(f.Left))
	for i, l := range f.Left {
		parts[i] = fmt.Sprintf("%d of %d %s", l.Total-l.Shown, l.Total, l.Group)
	}
	if len(parts) < 2 {
		return strings.Join(parts, "")
	}
	return strings.Join(parts[:len(parts)-1], ", ") + " and " + parts[len(parts)-1]
}
