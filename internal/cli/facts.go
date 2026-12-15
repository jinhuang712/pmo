package cli

import (
	"slices"

	"github.com/jinhuang712/pmo/internal/engine"
)

// factFlags adds a flag for each fact that pmo derives, which keeps the items whose fact has one of the values given.
// It gives the filters that the flags set once the flags are parsed.
func (c *call) factFlags() func() []engine.FactFilter {
	vals := make([]stringList, len(engine.FactDefs))
	for i, d := range engine.FactDefs {
		t, _ := c.p.Term(d.Name)
		c.fs.Var(&vals[i], d.Flag(), "keep items whose "+d.Name+" is this, a derived fact: "+t.Means+"; takes "+d.Values())
	}
	return func() []engine.FactFilter {
		var out []engine.FactFilter
		for i, d := range engine.FactDefs {
			if len(vals[i]) > 0 {
				out = append(out, engine.FactFilter{Name: d.Name, Want: vals[i]})
			}
		}
		return out
	}
}

// query holds what the flags of the general queries ask for, once they are parsed: the filters of derived facts, the
// facts to give each row, and the walk along relations.
type query struct {
	facts  []engine.FactFilter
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

// textFacts says whether --select names derived facts alone on a command whose text can print them.
func (c *call) textFacts() bool { return (c.name == "list" || c.name == "tree") && c.onlyFacts() }

// onlyFacts says whether --select names derived facts alone, which text can print.
func (c *call) onlyFacts() bool {
	return len(c.selected) > 0 && len(c.selectedFacts()) == len(c.selected)
}

// factCols gives the derived facts that --select names, as name=value, for a line of text.
func (c *call) factCols(r engine.Row) string {
	var cols []string
	for _, name := range c.selectedFacts() {
		cols = append(cols, name+"="+engine.FactText(name, r.Facts))
	}
	return engine.Cols(slices.Clip(cols)...)
}

// sortUsage says what --sort takes, on every read that has it.
const sortUsage = "sort by these keys, any field or derived fact of a row, a comma between them; a - before a key sorts it from the highest down; " +
	"a missing value comes last either way, words of the preset in its order, counts by value, text and IDs by bytes, and ties keep the order of the read"
