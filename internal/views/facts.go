package views

import (
	"slices"
	"strconv"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// FactDef defines a fact that pmo derives for an item, once for every read: its name in JSON and, with dashes, as a
// flag, which the vocabulary of the preset says the meaning of; and how it reads its value from the facts of an item,
// as text, with false when it does not apply to the item.
type FactDef struct {
	Name string
	// Type says what values it has: FactCount, FactBool, FactWord or FactIDs.
	Type string
	// Words are the values of a fact of the type FactWord, and the words that a fact of the type FactIDs takes beside
	// IDs, such as proof among the sources of evidence.
	Words []string
	// None says what :none keeps of a count that is never 0, in place of a count of 0.
	None string
	get  func(f *index.Facts) (string, bool)
	set  func(b *factBuilder, f *index.Facts, row index.Row)
}

// The types of the values of a derived fact.
const (
	FactCount = "count"
	FactBool  = "bool"
	FactWord  = "word"
	FactIDs   = "ids"
	FactTime  = "time"
)

// Values says what a filter of the fact takes.
func (d FactDef) Values() string {
	if d.Type == FactIDs && len(d.Words) > 0 {
		return "an ID, " + strings.Join(d.Words, ", ") + ", " + FactNone + " for none or " + FactAny + " for any"
	}
	return factKey(d).Takes(nil)
}

// value gives the value of the fact from the facts of an item, as text, and false when it does not apply.
func (d FactDef) value(f *index.Facts) (string, bool) {
	if f == nil {
		return "", false
	}
	return d.get(f)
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
		Name: "road_depth", Type: FactCount, None: "an item in or behind a cycle of waits or not on the road",
		get: func(f *index.Facts) (string, bool) { return countText(f.RoadDepth) },
		set: func(b *factBuilder, f *index.Facts, row index.Row) { f.RoadDepth = b.roadDepth(row) },
	},
	{
		Name: "wait_cycle", Type: FactBool,
		get: func(f *index.Facts) (string, bool) { return boolText(f.WaitCycle) },
		set: func(b *factBuilder, f *index.Facts, row index.Row) { f.WaitCycle = b.waitCycle(row) },
	},
	{
		Name: "open_blockers", Type: FactCount,
		get: func(f *index.Facts) (string, bool) { return countText(f.OpenBlockers) },
		set: func(b *factBuilder, f *index.Facts, row index.Row) { f.OpenBlockers = b.openBlockers(row) },
	},
	{
		Name: "owner", Type: FactIDs,
		get: func(f *index.Facts) (string, bool) { return listText(f.Owner) },
		set: func(b *factBuilder, f *index.Facts, row index.Row) { f.Owner = b.owner(row) },
	},
	{
		Name: "owner_via", Type: FactIDs,
		get: func(f *index.Facts) (string, bool) { return textOf(f.OwnerVia) },
		set: func(b *factBuilder, f *index.Facts, row index.Row) { f.OwnerVia = b.ownerVia(row) },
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
	{
		Name: "schedulable", Type: FactBool,
		get: func(f *index.Facts) (string, bool) { return boolText(f.Schedulable) },
		set: func(b *factBuilder, f *index.Facts, row index.Row) {
			v := b.r.schedulable(row, b.groups)
			f.Schedulable = &v
		},
	},
	{
		Name: "evidence", Type: FactIDs, Words: []string{EvidenceProof},
		get: func(f *index.Facts) (string, bool) { return listText(f.Evidence) },
		set: func(b *factBuilder, f *index.Facts, row index.Row) { f.Evidence = b.evidenceOf(row) },
	},
	{
		Name: "away", Type: FactBool,
		get: func(f *index.Facts) (string, bool) { return boolText(f.Away) },
		set: func(b *factBuilder, f *index.Facts, row index.Row) {
			v := b.r.p.IsAway(row.Status)
			f.Away = &v
		},
	},
	{
		Name: "changed", Type: FactTime,
		get: func(f *index.Facts) (string, bool) {
			if f.ChangedAtFirst {
				return SinceFirstCommit, true
			}
			return timeText(f.Changed)
		},
		set: func(b *factBuilder, f *index.Facts, row index.Row) { f.Changed, f.ChangedAtFirst = b.changed(row) },
	},
	{
		Name: "stage_since", Type: FactTime,
		get: func(f *index.Facts) (string, bool) {
			if f.StageAtFirst {
				return SinceFirstCommit, true
			}
			return timeText(f.StageSince)
		},
		set: func(b *factBuilder, f *index.Facts, row index.Row) { f.StageSince, f.StageAtFirst = b.stageSince(row) },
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

func boolText(b *bool) (string, bool) {
	if b == nil {
		return "", false
	}
	return strconv.FormatBool(*b), true
}

func listText(l *[]string) (string, bool) {
	if l == nil {
		return "", false
	}
	return strings.Join(*l, ","), true
}

func textOf(s *string) (string, bool) {
	if s == nil {
		return "", false
	}
	return *s, true
}

// SinceFirstCommit is the value of a time that pmo cannot tell, since the item is as the first commit of the store
// left it: since that commit, which is older than every time recorded after it.
const SinceFirstCommit = "first commit"

func timeText(t *int64) (string, bool) {
	if t == nil {
		return "", false
	}
	return strconv.FormatInt(*t, 10), true
}

// FactSource is what facts read beyond the store: the folder of the project, where the files a proof names are, and
// the times of the items, which git is asked for only when a fact needs them.
type FactSource struct {
	At    Folder
	Times Past
}

// Derive gives each row the facts named, read from the whole project.
func Derive(x *index.Index, p *preset.Preset, rows []index.Row, names []string, src FactSource) error {
	if len(names) == 0 {
		return nil
	}
	all, err := x.List(index.Filter{})
	if err != nil {
		return err
	}
	links, err := x.Links()
	if err != nil {
		return err
	}
	r := newRoad(p, all, links)
	b := newFactBuilder(r, all, featureGroups(p, all))
	b.source(all, links, src)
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

// Applies says whether the fact applies to a row whose facts are derived.
func (d FactDef) Applies(r index.Row) bool {
	_, ok := d.value(r.Facts)
	return ok
}
