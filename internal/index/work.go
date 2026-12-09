package index

import (
	"cmp"
	"slices"
	"strings"
)

// CompareTree compares two items in tree order, with those that are not in the tree last.
func CompareTree(a, b Row) int {
	if a.Placed() != b.Placed() {
		if a.Placed() {
			return -1
		}
		return 1
	}
	return cmp.Or(strings.Compare(a.Order, b.Order), strings.Compare(a.ID, b.ID))
}

// CompareWork compares two items in the order in which their checkpoint takes them: by step, and those that have
// none after them, in tree order.
func CompareWork(a, b Row) int {
	if (a.Step == "") != (b.Step == "") {
		if b.Step == "" {
			return -1
		}
		return 1
	}
	return cmp.Or(strings.Compare(a.Step, b.Step), CompareTree(a, b))
}

// sortWork puts what a checkpoint delivers in its order, and leaves the links of other types where they are.
func (x *Index) sortWork(edges []Edge) {
	isWork := func(e Edge) bool { return e.Type == x.p.DeliveryLink && !e.Missing() }
	from := slices.IndexFunc(edges, isWork)
	if from < 0 {
		return
	}
	to := from
	for to < len(edges) && isWork(edges[to]) {
		to++
	}
	slices.SortStableFunc(edges[from:to], func(a, b Edge) int { return CompareWork(a.Other, b.Other) })
}
