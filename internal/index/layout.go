package index

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
)

// The layout gives each item its place in the tree, worked out in Go from the items. An item whose parent names no
// item sits at the root. Items on a parent loop are not reached from the root and get no place. Order sorts in tree
// order: one fixed-width position per level, counted among all siblings. Number counts only the siblings of the
// same kind, and starts again under an item of a scope kind (a module). Module is the scope item an item belongs
// to, and KDepth counts the chain of its own kind that it ends, counting the first as 1.

func byRankAndID(a, b *store.Item) int {
	if c := strings.Compare(a.Rank, b.Rank); c != 0 {
		return c
	}
	return strings.Compare(a.ID, b.ID)
}

// orderWidth is the width of one level of Order.
const orderWidth = 7

func orderPosition(position int) string {
	digits := strconv.Itoa(position)
	return "0000000"[:max(0, orderWidth-len(digits))] + digits
}

// layout walks the tree from the root and fills the place of every item it reaches.
type layout struct {
	p      *preset.Preset
	groups map[string][]*store.Item
	rows   []Row
}

func (l *layout) isScope(kind string) bool {
	k, ok := l.p.Kind(kind)
	return ok && k.Role == preset.RoleModule
}

// place lays out the children of parent, which is laid out as row t, or the root when t is nil.
func (l *layout) place(parent string, t *Row) {
	children := l.groups[parent]
	if len(children) == 0 {
		return
	}
	delete(l.groups, parent)
	slices.SortFunc(children, byRankAndID)
	byKind := map[string]int{}
	for i, it := range children {
		byKind[it.Kind]++
		l.rows = append(l.rows, rowOf(it))
		r := &l.rows[len(l.rows)-1]
		r.EParent = parent
		r.Order = orderPosition(i + 1)
		r.Number = strconv.Itoa(byKind[it.Kind])
		r.Depth, r.KDepth = 1, 1
		if t != nil {
			l.inherit(r, t)
		}
		l.place(it.ID, r)
	}
}

// inherit extends the parent's path and numbering, restarting at a module.
func (l *layout) inherit(r, parent *Row) {
	r.Order, r.Depth = parent.Order+r.Order, parent.Depth+1
	if l.isScope(parent.Kind) {
		r.Module = parent.ID
	} else {
		r.Module, r.Number = parent.Module, parent.Number+"."+r.Number
	}
	if parent.Kind == r.Kind {
		r.KDepth = parent.KDepth + 1
	}
}

// rowOf is the row of an item before it is laid out.
func rowOf(it *store.Item) Row {
	return Row{
		ID: it.ID, Kind: it.Kind, Title: it.Title, Summary: it.Summary, Status: it.Status, From: it.From,
		Proof: it.Proof, Note: it.Note, Priority: it.Priority, Class: it.Class, Effort: it.Effort, Target: it.Target, Value: it.Value,
		Result: it.Result, Parent: it.Parent, Rank: it.Rank, Step: it.Step, Path: it.Path,
		Tags:   rowLabels(it.Tags),
		Scopes: rowLabels(it.Scopes),
		On:     rowLabels(it.On),
		Files:  it.Files, FileRoles: maps.Clone(it.FileRoles),
	}
}

func rowLabels(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	out := slices.Clone(values)
	if len(out) > 1 {
		slices.Sort(out)
	}
	return slices.Compact(out)
}

// layOut gives every item its row, laid out, and the rows in tree order.
func layOut(m *store.Model, p *preset.Preset) []Row {
	l := layout{p: p, groups: make(map[string][]*store.Item), rows: make([]Row, 0, len(m.Items))}
	for _, it := range m.Items {
		parent := it.Parent
		if m.Items[parent] == nil {
			parent = ""
		}
		l.groups[parent] = append(l.groups[parent], it)
	}
	// Visiting sorted siblings already gives tree order. Only items
	// unreachable from the root (parent loops and their descendants) remain.
	l.place("", nil)
	placed := len(l.rows)
	for _, group := range l.groups {
		for _, it := range group {
			l.rows = append(l.rows, rowOf(it))
		}
	}
	slices.SortFunc(l.rows[placed:], CompareTree)
	return l.rows
}
