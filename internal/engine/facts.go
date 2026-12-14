package engine

import (
	"slices"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/views"
)

// FactDefs are the facts that pmo derives for an item, as views defines them.
var FactDefs = views.FactDefs

// FactFilter keeps the items whose derived fact has a value, as views says.
type FactFilter = views.FactFilter

// filterFacts gives the rows the derived facts named, and keeps those that pass every filter.
func (e *Engine) filterFacts(x *index.Index, rows []index.Row, filters []views.FactFilter, names []string) ([]index.Row, error) {
	if err := views.Derive(x, e.p, rows, names); err != nil {
		return nil, err
	}
	return slices.DeleteFunc(rows, func(r index.Row) bool {
		return slices.ContainsFunc(filters, func(f views.FactFilter) bool { return !f.Keeps(r.Facts) })
	}), nil
}

// checkQueries refuses what the general queries of a read cannot do: a fact pmo does not derive, a value it cannot
// have, or a walk that cannot be followed.
func (e *Engine) checkQueries(filters []views.FactFilter, derive []string, w Walk) error {
	if err := checkFacts(filters, derive); err != nil {
		return err
	}
	return w.validate(e)
}

// checkFacts refuses a fact that pmo does not derive, and a value that the fact cannot have.
func checkFacts(filters []views.FactFilter, derive []string) error {
	for _, name := range derive {
		if _, ok := views.FactDefOf(name); !ok {
			return usageErr("no derived fact is named %q; pmo help terms lists them", name)
		}
	}
	for _, f := range filters {
		d, ok := views.FactDefOf(f.Name)
		if !ok {
			return usageErr("no derived fact is named %q; pmo help terms lists them", f.Name)
		}
		for _, w := range f.Want {
			if !d.Fits(w) {
				return usageErr("--%s takes %s, not %q", d.Flag(), d.Values(), w)
			}
		}
	}
	return nil
}

// FactDefOf finds a derived fact by its name, with dashes or underscores.
func FactDefOf(name string) (views.FactDef, bool) { return views.FactDefOf(name) }

// FactText gives the value of a derived fact of an item as text, and "-" when it does not apply.
func FactText(name string, f *index.Facts) string { return views.FactText(name, f) }
