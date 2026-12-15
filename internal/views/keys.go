package views

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// The types of the value of a key, which say how two values compare and how a grouping orders its groups.
const (
	keyText   = iota // text and IDs, by bytes
	keyEnum          // a word of the preset, in the preset's order, and a word it lacks after them, by bytes
	keyCount         // a whole number, by value
	keyNumber        // a measure that starts with a number, by that number, and one that does not after them, by bytes
	keyDotted        // a number in the tree, such as 2.10, by each of its parts as a number
	keyTime          // a moment in seconds since 1970, by its time, grouped into the five age buckets
)

// RowKey is a key that a row has, which a read can sort and group by: a field of the row, or a fact that pmo
// derives. Its values are a list, so that a list field such as tags puts an item under each of its values; a key of
// one value gives a list of one, and a key with no value gives none.
type RowKey struct {
	Name string
	// Fact says the key is a derived fact, which a read must ask to derive before it can read it.
	Fact bool
	// IDs says its values are IDs of items, which a text without IDs names by their titles.
	IDs bool
	// list says its values are words of a list, such as tags, which a filter takes one by one.
	list bool
	typ  int
	// none says what FactNone keeps of a count that is never 0, where it is not a count of 0.
	none string
	// order gives the words of an enum key in the order of the preset.
	order func(p *preset.Preset) []string
	get   func(r index.Row) []string
	// counted gives the values that a row counts as, where they differ from those it stores, such as the default
	// class of its kind for an item with no class.
	counted func(p *preset.Preset, r index.Row) []string
}

// one gives a value as a list of one, and an empty value as none.
func one(v string) []string {
	if v == "" {
		return nil
	}
	return []string{v}
}

// rowKeys are the fields of a row, in the order of its JSON, that a read sorts and groups by.
var rowKeys = []RowKey{
	{Name: "id", IDs: true, get: func(r index.Row) []string { return one(r.ID) }},
	{Name: "number", typ: keyDotted, get: func(r index.Row) []string { return one(strings.TrimPrefix(r.Number, index.NoNumber)) }},
	{Name: "kind", typ: keyEnum, order: (*preset.Preset).KindNames, get: func(r index.Row) []string { return one(r.Kind) }},
	{Name: "title", get: func(r index.Row) []string { return one(r.Title) }},
	{Name: "summary", get: func(r index.Row) []string { return one(r.Summary) }},
	{Name: "status", typ: keyEnum, order: (*preset.Preset).StatusNames, get: func(r index.Row) []string { return one(r.Status) }},
	{Name: "from", typ: keyEnum, order: (*preset.Preset).StatusNames, get: func(r index.Row) []string { return one(r.From) }},
	{Name: "proof", get: func(r index.Row) []string { return one(r.Proof) }},
	{Name: "note", get: func(r index.Row) []string { return one(r.Note) }},
	{Name: "priority", typ: keyEnum, order: func(p *preset.Preset) []string { return p.Priorities }, get: func(r index.Row) []string { return one(r.Priority) }},
	{Name: "class", typ: keyEnum, order: (*preset.Preset).AllClasses, get: func(r index.Row) []string { return one(r.Class) }, counted: countedClass},
	{Name: "effort", typ: keyEnum, order: func(p *preset.Preset) []string { return p.Efforts }, get: func(r index.Row) []string { return one(r.Effort) }},
	{Name: "target", typ: keyNumber, get: func(r index.Row) []string { return one(r.Target) }},
	{Name: "value", typ: keyNumber, get: func(r index.Row) []string { return one(r.Value) }},
	{Name: "result", typ: keyEnum, order: func(p *preset.Preset) []string { return p.Results }, get: func(r index.Row) []string { return one(r.Result) }},
	{Name: "tags", list: true, get: func(r index.Row) []string { return r.Tags }},
	{Name: "scopes", list: true, get: func(r index.Row) []string { return r.Scopes }},
	{Name: "on", typ: keyEnum, order: (*preset.Preset).KindNames, get: func(r index.Row) []string { return r.On }},
	{Name: "body", get: func(r index.Row) []string { return one(r.Body) }},
	{Name: "files", list: true, get: func(r index.Row) []string { return r.Files }},
	{Name: "file_roles", typ: keyEnum, order: func(p *preset.Preset) []string { return p.FileRoles }, get: fileRoles},
	{Name: "parent", IDs: true, get: func(r index.Row) []string { return one(r.Parent) }},
	{Name: "rank", get: func(r index.Row) []string { return one(r.Rank) }},
	{Name: "step", get: func(r index.Row) []string { return one(r.Step) }},
	{Name: "path", get: func(r index.Row) []string { return one(r.Path) }},
	{Name: "module", IDs: true, get: func(r index.Row) []string { return one(r.Module) }},
	{Name: "replaced", IDs: true, get: replacedBy},
}

// countedClass gives the class that a row counts as: its own, or else the default of its kind.
func countedClass(p *preset.Preset, r index.Row) []string { return one(p.ClassOf(r.Kind, r.Class)) }

// fileRoles gives the roles of the files of an item, each once, in the order of its files.
func fileRoles(r index.Row) []string {
	var out []string
	for _, f := range r.Files {
		if role := r.FileRoles[f]; role != "" && !slices.Contains(out, role) {
			out = append(out, role)
		}
	}
	return out
}

func replacedBy(r index.Row) []string {
	if r.Replaced == nil {
		return nil
	}
	return r.Replaced.By
}

// keyAliases are other names of a key, as a filter names it.
var keyAliases = map[string]string{"tag": "tags"}

// factKey makes the key of a derived fact.
func factKey(d FactDef) RowKey {
	k := RowKey{Name: d.Name, Fact: true, typ: keyText, none: d.None}
	switch d.Type {
	case FactCount:
		k.typ = keyCount
	case FactBool:
		k.typ, k.order = keyEnum, func(*preset.Preset) []string { return []string{"false", "true"} }
	case FactWord:
		k.typ, k.order = keyEnum, func(*preset.Preset) []string { return d.Words }
	case FactTime:
		k.typ = keyTime
	case FactIDs:
		k.IDs = true
	}
	k.get = func(r index.Row) []string {
		v, _ := d.value(r.Facts)
		if v == "" {
			return nil
		}
		if d.Type == FactIDs {
			return strings.Split(v, ",")
		}
		return []string{v}
	}
	return k
}

// RowKeys are every key that a read sorts and groups by: the fields of a row, then the derived facts.
func RowKeys() []RowKey {
	out := slices.Clone(rowKeys)
	for _, d := range FactDefs {
		out = append(out, factKey(d))
	}
	return out
}

// KeyNames are the names of every key, as an error lists them.
func KeyNames() []string {
	keys := RowKeys()
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = k.Name
	}
	return out
}

// RowKeyOf finds a key by its name: a field of a row as JSON names it, or a derived fact with dashes or underscores.
func RowKeyOf(name string) (RowKey, bool) {
	name = cmp.Or(keyAliases[name], name)
	if d, ok := FactDefOf(name); ok {
		return factKey(d), true
	}
	i := slices.IndexFunc(rowKeys, func(k RowKey) bool { return k.Name == name })
	if i < 0 {
		return RowKey{}, false
	}
	return rowKeys[i], true
}

// Values gives the values of the key that a row stores, none when it has no value.
func (k RowKey) Values(r index.Row) []string { return k.get(r) }

// Counts gives the values that a row counts as, which a sort and a grouping read: those it stores, or for a class
// the default of its kind when it stores none.
func (k RowKey) Counts(p *preset.Preset, r index.Row) []string {
	if k.counted != nil {
		return k.counted(p, r)
	}
	return k.get(r)
}

// compareValue compares two values of the key, neither of them missing.
func (k RowKey) compareValue(p *preset.Preset, a, b string) int {
	switch k.typ {
	case keyEnum:
		order := k.order(p)
		return cmp.Or(compareAt(slices.Index(order, a), slices.Index(order, b)), strings.Compare(a, b))
	case keyTime:
		return compareTimes(a, b)
	case keyCount:
		x, _ := strconv.ParseInt(a, 10, 64)
		y, _ := strconv.ParseInt(b, 10, 64)
		return cmp.Compare(x, y)
	case keyNumber:
		return compareMeasure(a, b)
	case keyDotted:
		return compareDotted(a, b)
	}
	return strings.Compare(a, b)
}

// compareTimes compares two times by their seconds, where a time since the first commit is older than every other.
func compareTimes(a, b string) int {
	if (a == SinceFirstCommit) != (b == SinceFirstCommit) {
		if a == SinceFirstCommit {
			return -1
		}
		return 1
	}
	x, _ := strconv.ParseInt(a, 10, 64)
	y, _ := strconv.ParseInt(b, 10, 64)
	return cmp.Compare(x, y)
}

// compareAt compares two places in an order, where -1, a place outside it, comes after every place in it.
func compareAt(i, j int) int {
	if (i < 0) != (j < 0) {
		if i < 0 {
			return 1
		}
		return -1
	}
	return cmp.Compare(i, j)
}

// leadingNumber is the number that a measure starts with, such as 12 in "12 ms".
var leadingNumber = regexp.MustCompile(`^[-+]?[0-9]+(\.[0-9]+)?`)

// compareMeasure compares two measures by the number each starts with; one that starts with none comes after, and
// two equal numbers, or two measures with none, compare by bytes.
func compareMeasure(a, b string) int {
	x, okx := measureOf(a)
	y, oky := measureOf(b)
	if okx != oky {
		if okx {
			return -1
		}
		return 1
	}
	return cmp.Or(cmp.Compare(x, y), strings.Compare(a, b))
}

func measureOf(s string) (float64, bool) {
	m := leadingNumber.FindString(strings.TrimSpace(s))
	if m == "" {
		return 0, false
	}
	f, err := strconv.ParseFloat(m, 64)
	return f, err == nil
}

// compareDotted compares two numbers of the tree part by part, each as a number, such as 2.9 before 2.10.
func compareDotted(a, b string) int {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := range min(len(as), len(bs)) {
		x, errx := strconv.Atoi(as[i])
		y, erry := strconv.Atoi(bs[i])
		if errx != nil || erry != nil {
			if c := strings.Compare(as[i], bs[i]); c != 0 {
				return c
			}
			continue
		}
		if c := cmp.Compare(x, y); c != 0 {
			return c
		}
	}
	return cmp.Compare(len(as), len(bs))
}

// compareValues compares the values of two rows: element by element, and a list that ends first comes first.
func (k RowKey) compareValues(p *preset.Preset, a, b []string) int {
	for i := range min(len(a), len(b)) {
		if c := k.compareValue(p, a[i], b[i]); c != 0 {
			return c
		}
	}
	return cmp.Compare(len(a), len(b))
}

// Text gives a value of the key as a line of text prints it: a time as its day, and any other value, such as a time
// since the first commit, as it is.
func (k RowKey) Text(v string) string {
	if k.typ != keyTime || v == SinceFirstCommit {
		return v
	}
	at, _ := strconv.ParseInt(v, 10, 64)
	return Day(at)
}

// groupOf gives the group that a value of the key falls in at the moment now: a time its age bucket, a time since
// the first commit a bucket of its own, and any other value itself.
func (k RowKey) groupOf(v string, now time.Time) string {
	switch {
	case k.typ != keyTime:
		return v
	case v == SinceFirstCommit:
		return GroupFirstCommit
	}
	at, _ := strconv.ParseInt(v, 10, 64)
	return AgeLabels[ageBucket(at, now)]
}
