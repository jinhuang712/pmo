package engine

import (
	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/views"
)

// SortKey is one key of a sort, as views reads it.
type SortKey = views.SortKey

// parseSort reads the keys of --sort, and refuses a key that no row has as a usage error.
func parseSort(words []string) ([]views.SortKey, error) {
	keys, err := views.ParseSort(words)
	if err != nil {
		return nil, usageErr("%v", err)
	}
	return keys, nil
}

// keyFacts are the derived facts that a sort and a grouping read, which a read derives for them.
func keyFacts(sort []string, by []string) ([]string, error) {
	keys, err := parseSort(sort)
	if err != nil {
		return nil, err
	}
	groups, err := ParseBy(by)
	if err != nil {
		return nil, err
	}
	names := views.SortFacts(keys)
	for _, k := range groups {
		if k.Fact {
			names = append(names, k.Name)
		}
	}
	return names, nil
}

// ParseBy reads the keys of --by, at most two, and refuses a key that no row has as a usage error.
func ParseBy(words []string) ([]views.RowKey, error) {
	keys, err := views.ParseBy(words)
	if err != nil {
		return nil, usageErr("%v", err)
	}
	return keys, nil
}

// sortTree sorts the roots of a tree and the children of every item by the keys, and keeps the order of items that
// are equal on every key, so that the tree keeps its hierarchy.
func (e *Engine) sortTree(keys []views.SortKey, ns []*TreeNode) {
	if len(keys) == 0 {
		return
	}
	sortNodes(e, keys, ns)
}

func sortNodes(e *Engine, keys []views.SortKey, ns []*TreeNode) {
	views.SortBy(e.p, keys, ns, func(n *TreeNode) index.Row { return n.Row })
	for _, n := range ns {
		sortNodes(e, keys, n.Children)
	}
}

// RowKey is a key that rows are sorted and grouped by, Group the rows that have one value of a key, and Grid a table
// of two keys, as views makes them.
type (
	RowKey = views.RowKey
	Group  = views.Group
	Grid   = views.Grid
)

// GroupNone is the value of the group of the rows that have no value of a key.
const GroupNone = views.GroupNone

// GroupRows groups rows by one key or two, and Grouping gives the keys of --by the direction that --sort gives them,
// as views does.
var (
	GroupRows = views.GroupRows
	Grouping  = views.Grouping
	ParseSort = views.ParseSort
)

// SplitCountSort takes the word count out of the words of --sort, and OrderGroupsByCount orders groups by it, as
// views does.
var (
	SplitCountSort     = views.SplitCountSort
	OrderGroupsByCount = views.OrderGroupsByCount
)

// GroupGrid lays groups of two keys out as a grid, as views does.
var GroupGrid = views.GroupGrid
