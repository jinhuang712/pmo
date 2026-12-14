package views

import (
	"slices"
	"strconv"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// The words a filter of a derived fact takes besides a value: that the fact has no value, or has one.
const (
	FactNone = ":none"
	FactAny  = ":any"
)

// FactDef defines a fact that pmo derives for an item, once for every read: its name in JSON and, with dashes, as a
// flag, which the vocabulary of the preset says the meaning of; and how it reads its value from the facts of an item,
// as text, with false when it does not apply to the item.
type FactDef struct {
	Name string
	// Type says what values it has: FactCount, FactBool, FactWord or FactIDs.
	Type string
	// Words are the values of a fact of the type FactWord.
	Words []string
	get   func(f *index.Facts) (string, bool)
	set   func(b *factBuilder, f *index.Facts, row index.Row)
}

// The types of the values of a derived fact.
const (
	FactCount = "count"
	FactBool  = "bool"
	FactWord  = "word"
	FactIDs   = "ids"
)

// Values says what a filter of the fact takes.
func (d FactDef) Values() string {
	switch d.Type {
	case FactCount:
		return "a count, " + FactNone + " for 0 or " + FactAny + " for more than 0"
	case FactBool:
		return "true or false"
	case FactWord:
		return "one of " + strings.Join(d.Words, ", ")
	}
	return "an ID, " + FactNone + " for none or " + FactAny + " for any"
}

// Fits says whether a filter of the fact can take a value.
func (d FactDef) Fits(w string) bool {
	switch {
	case w == FactNone || w == FactAny:
		return d.Type == FactCount || d.Type == FactIDs
	case d.Type == FactCount:
		n, err := strconv.Atoi(w)
		return err == nil && n >= 0
	case d.Type == FactBool:
		return w == "true" || w == "false"
	case d.Type == FactWord:
		return slices.Contains(d.Words, w)
	}
	return w != ""
}

// Flag is the name of the fact as a flag.
func (d FactDef) Flag() string { return strings.ReplaceAll(d.Name, "_", "-") }

// FactDefs are the facts that pmo derives, in the order that help lists them.
var FactDefs = []FactDef{
	{
		Name: "open_waits", Type: FactCount,
		get: func(f *index.Facts) (string, bool) { return countText(f.OpenWaits) },
		set: func(b *factBuilder, f *index.Facts, row index.Row) { f.OpenWaits = b.openWaits(row) },
	},
	{
		Name: "road_depth", Type: FactCount,
		get: func(f *index.Facts) (string, bool) { return countText(f.RoadDepth) },
		set: func(b *factBuilder, f *index.Facts, row index.Row) { f.RoadDepth = b.roadDepth(row) },
	},
	{
		Name: "wait_cycle", Type: FactBool,
		get: func(f *index.Facts) (string, bool) {
			if f.WaitCycle == nil {
				return "", false
			}
			return strconv.FormatBool(*f.WaitCycle), true
		},
		set: func(b *factBuilder, f *index.Facts, row index.Row) { f.WaitCycle = b.waitCycle(row) },
	},
	{
		Name: "open_blockers", Type: FactCount,
		get: func(f *index.Facts) (string, bool) { return countText(f.OpenBlockers) },
		set: func(b *factBuilder, f *index.Facts, row index.Row) { f.OpenBlockers = b.openBlockers(row) },
	},
	{
		Name: "owner", Type: FactIDs,
		get: func(f *index.Facts) (string, bool) {
			if f.Owner == nil {
				return "", false
			}
			return strings.Join(*f.Owner, ","), true
		},
		set: func(b *factBuilder, f *index.Facts, row index.Row) { f.Owner = b.owner(row) },
	},
	{
		Name: "phase", Type: FactWord, Words: Phases,
		get: func(f *index.Facts) (string, bool) { return f.Phase, f.Phase != "" },
		set: func(b *factBuilder, f *index.Facts, row index.Row) {
			if row.Kind == b.r.p.CheckpointKind() {
				f.Phase = b.r.phase(row)
			}
		},
	},
}

// FactDefOf finds a fact by its name, with dashes or underscores.
func FactDefOf(name string) (FactDef, bool) {
	name = strings.ReplaceAll(name, "-", "_")
	i := slices.IndexFunc(FactDefs, func(d FactDef) bool { return d.Name == name })
	if i < 0 {
		return FactDef{}, false
	}
	return FactDefs[i], true
}

func countText(n *int) (string, bool) {
	if n == nil {
		return "", false
	}
	return strconv.Itoa(*n), true
}

// FactFilter keeps the items whose fact has a value: a count or a word that equals Want; for FactAny a count above 0
// or an ID; for FactNone a count of 0, no ID, or a fact that does not apply to the item. Several wants keep an item
// that meets any of them.
type FactFilter struct {
	Name string
	Want []string
}

// Keeps reports whether the facts of an item pass the filter.
func (ff FactFilter) Keeps(f *index.Facts) bool {
	d, _ := FactDefOf(ff.Name)
	got, ok := "", false
	if f != nil {
		got, ok = d.get(f)
	}
	return slices.ContainsFunc(ff.Want, func(w string) bool {
		empty := !ok || got == "" || (d.Type == FactCount && got == "0")
		switch w {
		case FactNone:
			return empty
		case FactAny:
			return !empty
		}
		return ok && (got == w || slices.Contains(strings.Split(got, ","), w))
	})
}

// FactText gives the value of a fact of an item as text, and "-" when it does not apply.
func FactText(name string, f *index.Facts) string {
	d, ok := FactDefOf(name)
	if !ok || f == nil {
		return "-"
	}
	if v, ok := d.get(f); ok {
		return v
	}
	return "-"
}

// Derive gives each row the facts named, read from the whole project.
func Derive(x *index.Index, p *preset.Preset, rows []index.Row, names []string) error {
	if len(names) == 0 {
		return nil
	}
	r, all, groups, err := readRoad(x, p)
	if err != nil {
		return err
	}
	b := newFactBuilder(r, all, groups)
	for i := range rows {
		f := &index.Facts{}
		for _, name := range names {
			if d, ok := FactDefOf(name); ok {
				d.set(b, f, rows[i])
			}
		}
		rows[i].Facts = f
	}
	return nil
}
