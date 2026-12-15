package views

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// GroupNone is the value of the group of the items that have no value of the key, which comes last.
const GroupNone = "-"

// GroupFirstCommit is the group of the times since the first commit of the store, which comes after the oldest age
// bucket and before GroupNone.
const GroupFirstCommit = "since the first commit"

// SortCount is the word of --sort that orders the groups of --by by their number of items, from the most down with
// a - before it. It is no key of a row, so a read without groups refuses it.
const SortCount = "count"

// maxBy is the most keys a grouping takes: one gives groups, two a grid.
const maxBy = 2

// Group is the items that have one value of a key: the places of their rows in the list that was grouped, or, when
// a second key splits it, the groups of that key.
type Group struct {
	Value  string
	Rows   []int
	Groups []Group
}

// ParseBy reads the keys of --by: one or two.
func ParseBy(words []string) ([]RowKey, error) {
	if len(words) > maxBy {
		return nil, fmt.Errorf("--by takes one key or two, not %d", len(words))
	}
	out := make([]RowKey, 0, len(words))
	for _, w := range words {
		k, err := keyNamed("--by", w)
		if err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, nil
}

// Grouping gives the keys of --by with the direction that --sort gives each: a key that --sort names with a - before
// it, the first time it names it, has its groups from the highest value down.
func Grouping(keys []RowKey, sorts []SortKey) []SortKey {
	out := make([]SortKey, len(keys))
	for i, k := range keys {
		out[i] = SortKey{Key: k}
		if at := slices.IndexFunc(sorts, func(s SortKey) bool { return s.Key.Name == k.Name }); at >= 0 {
			out[i].Desc = sorts[at].Desc
		}
	}
	return out
}

// GroupRows puts the rows under each value of the first key, and splits each group by the second key when there is
// one. A row goes under each of its values, and under GroupNone when it has none. The groups are in the order of
// their values, from the highest down for a key that sorts so, GroupNone last, and the rows of a group keep the
// order of the list.
func GroupRows(p *preset.Preset, keys []SortKey, rows []index.Row) []Group {
	all := make([]int, len(rows))
	for i := range rows {
		all[i] = i
	}
	return groupAt(p, keys, rows, all)
}

func groupAt(p *preset.Preset, keys []SortKey, rows []index.Row, at []int) []Group {
	if len(keys) == 0 {
		return nil
	}
	k, now := keys[0].Key, time.Now()
	byValue := map[string][]int{}
	var values []string
	for _, i := range at {
		vals := k.Counts(p, rows[i])
		for _, v := range uniq(k.groupsOf(vals, now)) {
			if _, ok := byValue[v]; !ok {
				values = append(values, v)
			}
			byValue[v] = append(byValue[v], i)
		}
	}
	slices.SortStableFunc(values, func(a, b string) int { return keys[0].compareGroups(p, a, b) })
	out := make([]Group, len(values))
	for j, v := range values {
		out[j] = Group{Value: v, Rows: byValue[v], Groups: groupAt(p, keys[1:], rows, byValue[v])}
	}
	return out
}

// compareGroups orders the values of groups as a sort does, with GroupNone last whichever way the key sorts. The
// groups of a time key stay from the newest, since the newest is the highest.
func (k SortKey) compareGroups(p *preset.Preset, a, b string) int {
	if c := noneLast(a, b); c != 0 {
		return c
	}
	if k.Key.typ == keyTime {
		return cmp.Compare(timeGroupAt(a), timeGroupAt(b))
	}
	c := k.Key.compareValue(p, a, b)
	if k.Desc {
		return -c
	}
	return c
}

// timeGroupAt gives the place of a group of a time: an age bucket from the newest, then GroupFirstCommit.
func timeGroupAt(g string) int {
	if g == GroupFirstCommit {
		return len(AgeLabels)
	}
	return slices.Index(AgeLabels, g)
}

// groupsOf gives the groups that values of the key fall in at the moment now, GroupNone for none.
func (k RowKey) groupsOf(vals []string, now time.Time) []string {
	if len(vals) == 0 {
		return []string{GroupNone}
	}
	out := make([]string, len(vals))
	for i, v := range vals {
		out[i] = k.groupOf(v, now)
	}
	return out
}

// uniq gives each value once, in the order first given.
func uniq(vals []string) []string {
	var out []string
	for _, v := range vals {
		if !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}

// SplitCountSort takes the word count, with or without its -, out of the words of --sort, and gives the other words
// and the word taken, or "" when there is none. It fails when count is given twice.
func SplitCountSort(words []string) ([]string, string, error) {
	var rest []string
	order := ""
	for _, w := range words {
		if strings.TrimPrefix(w, "-") != SortCount {
			rest = append(rest, w)
			continue
		}
		if order != "" {
			return nil, "", fmt.Errorf("--sort: give %s once, with or without its -", SortCount)
		}
		order = w
	}
	return rest, order, nil
}

// OrderGroupsByCount orders groups by their number of items, the fewest first, or the most first when the word is
// -count. Groups of one number keep the order of their values, and GroupNone stays last. With two keys it orders the
// groups of the first key, which are the rows of a grid, by their totals.
func OrderGroupsByCount(groups []Group, word string) {
	slices.SortStableFunc(groups, func(a, b Group) int {
		if c := noneLast(a.Value, b.Value); c != 0 {
			return c
		}
		c := cmp.Compare(len(a.Rows), len(b.Rows))
		if strings.HasPrefix(word, "-") {
			return -c
		}
		return c
	})
}

// noneLast orders two values of groups so that GroupNone comes last, and gives 0 when neither or both are it.
func noneLast(a, b string) int {
	switch {
	case (a == GroupNone) == (b == GroupNone):
		return 0
	case a == GroupNone:
		return 1
	}
	return -1
}

// GroupGrid lays out groups of two keys as a grid: rows by the values of the first key, columns by the values of the
// second that any row has, in their order, and in each cell what cell gives for the rows of the list that are there.
func GroupGrid(p *preset.Preset, second SortKey, groups []Group, cell func(rows []int) []string) Grid {
	cols := innerValues(groups)
	slices.SortStableFunc(cols, func(a, b string) int { return second.compareGroups(p, a, b) })
	gr := Grid{Cols: cols, Cells: make([][][]string, len(groups))}
	for i, g := range groups {
		gr.Rows = append(gr.Rows, g.Value)
		gr.Cells[i] = make([][]string, len(cols))
		for j, c := range cols {
			gr.Cells[i][j] = cell(g.rowsOf(c))
		}
	}
	return gr
}

// innerValues are the values of the groups inside the groups, each once.
func innerValues(groups []Group) []string {
	var out []string
	for _, g := range groups {
		for _, in := range g.Groups {
			if !slices.Contains(out, in.Value) {
				out = append(out, in.Value)
			}
		}
	}
	return out
}

// rowsOf gives the rows of the group inside g that has the value, and none when it has no such group.
func (g Group) rowsOf(value string) []int {
	if at := slices.IndexFunc(g.Groups, func(in Group) bool { return in.Value == value }); at >= 0 {
		return g.Groups[at].Rows
	}
	return nil
}
