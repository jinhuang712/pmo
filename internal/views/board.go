// Package views makes the views of a project that answer a question at a glance: the board, the summary, the
// matrix, a search, and the page that holds them. Each view is data first, so the text and the page show the same.
package views

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// BoardOpts says what the board shows.
type BoardOpts struct {
	Kinds []string // the kinds to show; none means the kinds the preset puts on the board
	In    string   // keeps the descendants of this item (a full ID)
	By    string   // splits each block by priority, class, effort, kind or module
	All   bool     // also shows the statuses that an item is done with
}

// ByFields are the fields that a block may be split by.
var ByFields = []string{"priority", "class", "effort", "kind", "module"}

// BoardItem is a line of the board.
type BoardItem struct {
	ID       string `json:"id"`
	Priority string `json:"priority,omitempty"`
	Title    string `json:"title"`
}

// BoardGroup is the part of a block that has one value of the field it is split by.
type BoardGroup struct {
	Value string      `json:"value"` // "-" for none
	Items []BoardItem `json:"items"`
}

// BoardBlock is the items at one status.
type BoardBlock struct {
	Status string       `json:"status"`
	Mark   string       `json:"mark"`
	Count  int          `json:"count"`
	Items  []BoardItem  `json:"items,omitempty"`
	Groups []BoardGroup `json:"groups,omitempty"`
}

// Board is the items by stage.
type Board struct {
	By     string       `json:"by,omitempty"`
	Blocks []BoardBlock `json:"blocks"`
	// Hidden counts the items at a status that an item is done with, which are left out unless All is set.
	Hidden int `json:"hidden"`
	// Closed names those statuses.
	Closed []string `json:"closed_statuses"`
	All    bool     `json:"all"`
}

// noModule is the heading of the items under no module.
const noModule = "(no module)"

// MakeBoard collects the board.
func MakeBoard(x *index.Index, p *preset.Preset, o BoardOpts) (*Board, error) {
	kinds := o.Kinds
	if len(kinds) == 0 {
		kinds = p.BoardKinds()
	}
	rows, err := x.List(index.Filter{Kinds: kinds, In: o.In})
	if err != nil {
		return nil, err
	}
	keyer, err := newKeyer(x, p, o.By)
	if err != nil {
		return nil, err
	}
	b := &Board{By: o.By, All: o.All}
	for _, s := range p.Statuses {
		if s.Closed {
			b.Closed = append(b.Closed, s.Name)
		}
		in := atStatus(rows, s.Name)
		switch {
		case len(in) == 0:
		case s.Closed && !o.All:
			b.Hidden += len(in)
		default:
			b.Blocks = append(b.Blocks, makeBlock(p, s, in, keyer))
		}
	}
	return b, nil
}

// atStatus picks the rows that are at a status.
func atStatus(rows []index.Row, status string) []index.Row {
	var in []index.Row
	for _, r := range rows {
		if r.Status == status {
			in = append(in, r)
		}
	}
	return in
}

func makeBlock(p *preset.Preset, s preset.Status, rows []index.Row, k *keyer) BoardBlock {
	sortRows(p, rows)
	blk := BoardBlock{Status: s.Name, Mark: s.Mark, Count: len(rows)}
	if k == nil {
		blk.Items = boardItems(rows)
		return blk
	}
	groups := map[string][]index.Row{}
	for _, r := range rows {
		key := k.key(r)
		groups[key] = append(groups[key], r)
	}
	for _, key := range k.order {
		if in := groups[key]; len(in) > 0 {
			blk.Groups = append(blk.Groups, BoardGroup{Value: k.label(key), Items: boardItems(in)})
		}
	}
	return blk
}

func boardItems(rows []index.Row) []BoardItem {
	out := make([]BoardItem, len(rows))
	for i, r := range rows {
		out[i] = BoardItem{ID: r.ID, Priority: r.Priority, Title: r.Title}
	}
	return out
}

// sortRows orders items by priority, the items with none last, and then in tree order.
func sortRows(p *preset.Preset, rows []index.Row) {
	rank := func(r index.Row) int {
		if i := slices.Index(p.Priorities, r.Priority); i >= 0 {
			return i
		}
		return len(p.Priorities)
	}
	slices.SortStableFunc(rows, func(a, b index.Row) int {
		if c := cmp.Compare(rank(a), rank(b)); c != 0 {
			return c
		}
		return orderOf(a, b)
	})
}

// orderOf compares two items in tree order, the items that are not in the tree last.
func orderOf(a, b index.Row) int {
	switch {
	case a.Placed() != b.Placed():
		if a.Placed() {
			return -1
		}
		return 1
	case a.Order != b.Order:
		return strings.Compare(a.Order, b.Order)
	}
	return strings.Compare(a.ID, b.ID)
}

// keyer says which group of a block an item is in, and the order of the groups.
type keyer struct {
	field  string
	titles map[string]string // the titles of the modules
	order  []string          // the keys in order, with "" for none last
}

func newKeyer(x *index.Index, p *preset.Preset, field string) (*keyer, error) {
	if field == "" {
		return nil, nil
	}
	k := &keyer{field: field}
	switch field {
	case "priority":
		k.order = p.Priorities
	case "class":
		k.order = p.AllClasses()
	case "effort":
		k.order = p.Efforts
	case "kind":
		k.order = p.KindNames()
	case "module":
		if err := k.loadModules(x, p); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("--by %q is not one of: %s", field, strings.Join(ByFields, ", "))
	}
	k.order = append(slices.Clone(k.order), "")
	return k, nil
}

func (k *keyer) loadModules(x *index.Index, p *preset.Preset) error {
	rows, err := x.List(index.Filter{Kinds: []string{p.KindOfRole(preset.RoleModule)}})
	if err != nil {
		return err
	}
	k.titles = map[string]string{}
	for _, r := range rows {
		k.titles[r.ID] = r.Title
		k.order = append(k.order, r.ID)
	}
	return nil
}

func (k *keyer) key(r index.Row) string {
	switch k.field {
	case "priority":
		return r.Priority
	case "class":
		return r.Class
	case "effort":
		return r.Effort
	case "kind":
		return r.Kind
	}
	return r.Module
}

func (k *keyer) label(key string) string {
	switch {
	case key == "" && k.field == "module":
		return noModule
	case key == "":
		return "-"
	case k.field == "module":
		return k.titles[key]
	}
	return key
}

// Text writes the board as plain text.
func (b *Board) Text() string {
	var out strings.Builder
	for _, blk := range b.Blocks {
		fmt.Fprintf(&out, "%s %s (%d)\n", blk.Mark, blk.Status, blk.Count)
		if len(blk.Groups) == 0 {
			writeItems(&out, blk.Items, "  ")
			continue
		}
		for _, g := range blk.Groups {
			fmt.Fprintf(&out, "  %s (%d)\n", g.Value, len(g.Items))
			writeItems(&out, g.Items, "    ")
		}
	}
	if !b.All {
		fmt.Fprintf(&out, "%d items at %s are not shown; --all shows them\n", b.Hidden, orList(b.Closed))
	}
	return out.String()
}

func writeItems(out *strings.Builder, items []BoardItem, indent string) {
	for _, it := range items {
		pr := it.Priority
		if pr == "" {
			pr = "-"
		}
		fmt.Fprintf(out, "%s%s  %s  %s\n", indent, it.ID, pr, it.Title)
	}
}

// orList joins names as a sentence does: "a, b or c".
func orList(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	last := len(names) - 1
	return strings.Join(names[:last], ", ") + " or " + names[last]
}
