package cli

import (
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
)

// factFlags adds a flag for each fact that pmo derives, which keeps the items whose fact has one of the values given.
// It gives the filters that the flags set once the flags are parsed.
func (c *call) factFlags() func() []engine.KeyFilter {
	vals := make([]stringList, len(engine.FactDefs))
	for i, d := range engine.FactDefs {
		t, _ := c.p.Term(d.Name)
		c.fs.Var(&vals[i], d.Flag(), "keep items whose "+d.Name+" is this, a derived fact: "+t.Means+"; takes "+d.Values())
	}
	return func() []engine.KeyFilter {
		var out []engine.KeyFilter
		for i, d := range engine.FactDefs {
			if len(vals[i]) > 0 {
				out = append(out, engine.KeyFilter{Name: d.Name, Want: vals[i]})
			}
		}
		return out
	}
}

// query holds what the flags of the general queries ask for, once they are parsed: the filters of derived facts, the
// facts to give each row, and the walk along relations.
type query struct {
	facts  []engine.KeyFilter
	derive []string
	walk   engine.Walk
}

// queryFlags adds the flags of the general queries, which every read shares, and gives what they ask for once the
// flags are parsed. follows says what --follow does in this read.
func (c *call) queryFlags(follows string) func() (query, error) {
	facts := c.factFlags()
	walk := c.walkFlags(follows)
	return func() (query, error) {
		w, err := walk()
		return query{facts: facts(), derive: c.selectedFacts(), walk: w}, err
	}
}

// selectedFacts are the derived facts that --select names, which a read gives each row: in JSON under their names, and
// in text after each line as name=value.
func (c *call) selectedFacts() []string {
	var out []string
	for _, s := range c.selected {
		if d, ok := engine.FactDefOf(s); ok {
			out = append(out, d.Name)
		}
	}
	return out
}

// textKeys says whether --select names keys of a row on a command whose text prints them after each line.
func (c *call) textKeys() bool { return c.name == "list" || c.name == "tree" }

// checkTextKeys refuses a key that --select names in text and that no row has.
func (c *call) checkTextKeys() error {
	for _, name := range c.selected {
		if _, ok := engine.RowKeyOf(name); !ok {
			return usageErr("%s: --select: no row has the key %q; the keys are %s", c.name, name, strings.Join(engine.KeyNames(), ", "))
		}
	}
	return nil
}

// keyCols gives the keys that --select names, as key=value, for a line of text.
func (c *call) keyCols(r engine.Row) string {
	var cols []string
	for _, name := range c.selected {
		if k, ok := engine.RowKeyOf(name); ok {
			cols = append(cols, name+"="+c.keyText(k, r))
		}
	}
	return engine.Cols(slices.Clip(cols)...)
}

// keyText gives the value of a key of a row on one line: its values joined by commas, a time as its day, an ID by
// its title under --no-ids, a line break as \n, and - for no value.
func (c *call) keyText(k engine.RowKey, r engine.Row) string {
	vals := k.Values(r)
	if len(vals) == 0 {
		return "-"
	}
	out := make([]string, len(vals))
	for i, v := range vals {
		switch {
		case k.Name == "number" && c.refs.Hides():
			out[i] = r.Title
		case k.Name == "number" || k.IDs:
			out[i] = c.idText(v)
		default:
			out[i] = k.Text(v)
		}
	}
	return strings.ReplaceAll(strings.Join(out, ","), "\n", `\n`)
}

// idText gives an ID to print: the ID, or under --no-ids the title of its item, and a word that names no item, such
// as proof among the sources of evidence, as it is.
func (c *call) idText(id string) string {
	if !c.refs.Hides() {
		return c.ref(id)
	}
	if t, ok := c.itemTitle(id); ok {
		return t
	}
	return id
}

// itemTitle gives the title of an item, reading the titles of the store once.
func (c *call) itemTitle(id string) (string, bool) {
	if c.titles == nil {
		titles, err := c.engine().Titles()
		if err != nil {
			return "", false
		}
		c.titles = titles
	}
	t, ok := c.titles[id]
	return t, ok
}

// fieldFlags adds the flags that keep items by a field that has no flag of its own: --result by its words, and
// --note, --proof and --value by whether they have a value. It gives their filters once the flags are parsed.
func (c *call) fieldFlags() func() []engine.KeyFilter {
	names := []string{"result", "note", "proof", "value"}
	vals := make([]stringList, len(names))
	for i, name := range names {
		k, _ := engine.RowKeyOf(name)
		c.fs.Var(&vals[i], name, "keep items whose "+name+" is this; takes "+k.Takes(c.p))
	}
	return func() []engine.KeyFilter {
		var out []engine.KeyFilter
		for i, name := range names {
			if len(vals[i]) > 0 {
				out = append(out, engine.KeyFilter{Name: name, Want: vals[i]})
			}
		}
		return out
	}
}

// fieldFilterFlags adds the flags that keep items by their fields, which list and tree both take: --status,
// --priority, --class, --effort and --missing, and those of fieldFlags. Once the flags are parsed, the function it
// gives fills the filter and gives the filters of keys.
func (c *call) fieldFilterFlags() func(f *engine.FieldFilter) ([]engine.KeyFilter, error) {
	var statuses, priorities, classes, efforts, missing stringList
	c.fs.Var(&statuses, "status", "keep items with this status")
	c.fs.Var(&priorities, "priority", "keep items with this priority")
	c.fs.Var(&classes, "class", "keep items that count as this class: their own, or else the default of their kind")
	c.fs.Var(&efforts, "effort", "keep items with this effort")
	c.fs.Var(&missing, "missing", "keep the open work items that lack this field: priority, class, effort or tags; proof keeps the verified items of the board kinds that have none")
	fields := c.fieldFlags()
	return func(f *engine.FieldFilter) ([]engine.KeyFilter, error) {
		var open bool
		var err error
		if f.Statuses, open, err = c.statusesOf(statuses); err != nil {
			return nil, err
		}
		f.Open = f.Open || open
		for _, p := range priorities {
			f.Priorities = append(f.Priorities, c.priorityOf(p))
		}
		f.Classes, f.Efforts, f.Missing = classes, efforts, missingFields(missing)
		return fields(), nil
	}
}

// keyFilters gives the tags of --tag that the index keeps, and the filters of keys: those given, and, when a tag is
// :none or :any, a filter of the key tags that takes every word of --tag in place of the index.
func (c *call) keyFilters(tags []string, filters ...[]engine.KeyFilter) ([]string, []engine.KeyFilter) {
	out := slices.Concat(filters...)
	if !slices.Contains(tags, engine.FactNone) && !slices.Contains(tags, engine.FactAny) {
		return tags, out
	}
	return nil, append(out, engine.KeyFilter{Name: "tags", Want: tags})
}

// selectsBody says whether --select names the body, in text or in JSON, which a read must then read, while the mode stays.
func (c *call) selectsBody() bool { return slices.Contains(c.selected, "body") }

// sortUsage says what --sort takes, on every read that has it.
const sortUsage = "sort by these keys, any field or derived fact of a row, a comma between them; a - before a key sorts it from the highest down; " +
	"a missing value comes last either way, words of the preset in its order, counts by value, times by time with a time since the first commit before every recorded one, text and IDs by bytes, and ties keep the order of the read"
