package index

import (
	"fmt"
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

// position is where an item stands among its siblings: its parent as laid out, its place among all of them, and
// its place among those of its own kind.
type position struct {
	parent string // "" for the root, and for a parent that names no item
	ord    int
	kn     int
}

// siblingPositions orders the children of each item by rank and then by ID, and counts them, as the tree shows them.
// It also gives the children of each item, as laid out, in that order.
func siblingPositions(m *store.Model) (map[string]position, map[string][]*store.Item) {
	groups := map[string][]*store.Item{}
	for _, it := range m.Items {
		key := ""
		if _, ok := m.Items[it.Parent]; ok {
			key = it.Parent
		}
		groups[key] = append(groups[key], it)
	}
	out := make(map[string]position, len(m.Items))
	for parent, sibs := range groups {
		slices.SortFunc(sibs, byRankAndID)
		byKind := map[string]int{}
		for i, it := range sibs {
			byKind[it.Kind]++
			out[it.ID] = position{parent: parent, ord: i + 1, kn: byKind[it.Kind]}
		}
	}
	return out, groups
}

func byRankAndID(a, b *store.Item) int {
	if c := strings.Compare(a.Rank, b.Rank); c != 0 {
		return c
	}
	return strings.Compare(a.ID, b.ID)
}

// orderWidth is the width of one level of Order.
const orderWidth = 7

// layout walks the tree from the root and fills the place of every item it reaches.
type layout struct {
	p      *preset.Preset
	pos    map[string]position
	groups map[string][]*store.Item
	rows   map[string]*Row
}

func (l *layout) isScope(kind string) bool {
	k, ok := l.p.Kind(kind)
	return ok && k.Role == preset.RoleModule
}

// place lays out the children of parent, which is laid out as row t, or the root when t is nil.
func (l *layout) place(parent string, t *Row) {
	for _, it := range l.groups[parent] {
		r, pos := l.rows[it.ID], l.pos[it.ID]
		ord := fmt.Sprintf("%0*d", orderWidth, pos.ord)
		r.EParent = pos.parent
		if t == nil {
			r.Number, r.Order, r.Depth, r.Module, r.KDepth = strconv.Itoa(pos.kn), ord, 1, "", 1
		} else {
			r.Number, r.Module = t.Number+"."+strconv.Itoa(pos.kn), t.Module
			if l.isScope(t.Kind) {
				r.Number, r.Module = strconv.Itoa(pos.kn), t.ID
			}
			r.Order, r.Depth, r.KDepth = t.Order+ord, t.Depth+1, 1
			if t.Kind == r.Kind {
				r.KDepth = t.KDepth + 1
			}
		}
		l.place(it.ID, r)
	}
}

// rowOf is the row of an item before it is laid out.
func rowOf(it *store.Item) Row {
	return Row{
		ID: it.ID, Kind: it.Kind, Title: it.Title, Summary: it.Summary, Status: it.Status, From: it.From,
		Proof: it.Proof, Note: it.Note, Priority: it.Priority, Class: it.Class, Effort: it.Effort, Target: it.Target, Value: it.Value,
		Result: it.Result, Parent: it.Parent, Rank: it.Rank, Step: it.Step, Path: it.Path,
		Tags:   slices.Compact(slices.Sorted(slices.Values(it.Tags))),
		Scopes: slices.Compact(slices.Sorted(slices.Values(it.Scopes))),
		On:     slices.Compact(slices.Sorted(slices.Values(it.On))),
		Files:  it.Files, FileRoles: maps.Clone(it.FileRoles),
	}
}

// layOut gives every item its row, laid out, and the rows in tree order.
func layOut(m *store.Model, p *preset.Preset) []Row {
	pos, groups := siblingPositions(m)
	l := &layout{p: p, pos: pos, groups: groups, rows: make(map[string]*Row, len(m.Items))}
	all := make([]Row, 0, len(m.Items))
	for _, it := range m.Items {
		all = append(all, rowOf(it))
	}
	for i := range all {
		l.rows[all[i].ID] = &all[i]
	}
	l.place("", nil)
	for i := range all {
		if all[i].Order == "" {
			all[i].EParent = ""
		}
	}
	slices.SortFunc(all, CompareTree)
	return all
}
