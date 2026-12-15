package engine

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/jinhuang712/pmo/internal/history"
	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/views"
)

// FactDefs are the facts that pmo derives for an item, as views defines them.
var FactDefs = views.FactDefs

// KeyFilter keeps the items whose field or derived fact has a value, as views says.
type KeyFilter = views.KeyFilter

// factSource is what the facts of the store at path read beyond it: its folder, and its times from git.
func factSource(path string) views.FactSource {
	return views.FactSource{At: folderOf(filepath.Dir(path)), Times: func() map[string]*history.Times { return timesOf(path) }}
}

// filterFacts gives the rows the derived facts named, and keeps those that pass every filter.
func (e *Engine) filterFacts(x *index.Index, path string, rows []index.Row, filters []views.KeyFilter, names []string) ([]index.Row, error) {
	filters, err := resolveFilterIDs(x, filters)
	if err != nil {
		return nil, err
	}
	if err := views.Derive(x, e.p, rows, names, factSource(path)); err != nil {
		return nil, err
	}
	now := time.Now()
	return slices.DeleteFunc(rows, func(r index.Row) bool {
		return slices.ContainsFunc(filters, func(f views.KeyFilter) bool { return !f.Keeps(r, now) })
	}), nil
}

// resolveFilterIDs gives the filters with each value that must be an item resolved to its ID, as --from resolves
// one: a full ID, a former ID or the start of one. A value that names no item fails with the IDs close to it, since a
// filter by an item that does not exist would keep nothing and say nothing. A word that the fact takes beside IDs,
// such as proof among the sources of evidence, stays as it is.
func resolveFilterIDs(x *index.Index, filters []views.KeyFilter) ([]views.KeyFilter, error) {
	out := slices.Clone(filters)
	for i, f := range out {
		d, ok := views.FactDefOf(f.Name)
		if !ok || d.Type != views.FactIDs {
			continue
		}
		want, err := resolveWants(x, d, f.Want)
		if err != nil {
			return nil, err
		}
		out[i].Want = want
	}
	return out, nil
}

// resolveWants resolves the values of a filter of a fact whose values are IDs, and keeps its words as they are.
func resolveWants(x *index.Index, d views.FactDef, wants []string) ([]string, error) {
	out := slices.Clone(wants)
	for j, w := range wants {
		if w == views.FactNone || w == views.FactAny || slices.Contains(d.Words, w) {
			continue
		}
		id, err := x.Resolve(w)
		if err != nil {
			return nil, fail("--%s: %w", d.Flag(), withWords(err, d.Words))
		}
		out[j] = id
	}
	return out, nil
}

// withWords says, on a value that names no item, the words that the filter takes beside IDs.
func withWords(err error, words []string) error {
	if re, ok := errors.AsType[*index.ResolveError](err); ok && len(words) > 0 {
		re.Then = "it takes an ID, " + strings.Join(words, ", ") + ", " + views.FactNone + " or " + views.FactAny
	}
	return err
}

// checkQueries refuses what the general queries of a read cannot do: a fact pmo does not derive, a value a key cannot
// have, or a walk that cannot be followed.
func (e *Engine) checkQueries(filters []views.KeyFilter, derive []string, w Walk) error {
	if err := e.checkFilters(filters, derive); err != nil {
		return err
	}
	return w.validate(e)
}

// checkFilters refuses a fact that pmo does not derive, and a value that the key of a filter cannot have.
func (e *Engine) checkFilters(filters []views.KeyFilter, derive []string) error {
	for _, name := range derive {
		if _, ok := views.FactDefOf(name); !ok {
			return usageErr("no derived fact is named %q; pmo help terms lists them", name)
		}
	}
	for _, f := range filters {
		k, ok := views.RowKeyOf(f.Name)
		if !ok {
			return usageErr("no derived fact is named %q; pmo help terms lists them", f.Name)
		}
		for _, w := range f.Want {
			if !k.Fits(e.p, w) {
				return usageErr("--%s takes %s, not %q", FilterFlag(f.Name), k.Takes(e.p), w)
			}
		}
	}
	return nil
}

// FilterFlag is the flag that filters a key: its name with dashes, and tag for tags.
func FilterFlag(name string) string {
	if name == "tags" {
		return "tag"
	}
	return strings.ReplaceAll(name, "_", "-")
}

// factNamesOf are the derived facts that filters read.
func factNamesOf(filters []views.KeyFilter) []string {
	var names []string
	for _, f := range filters {
		if k, ok := views.RowKeyOf(f.Name); ok && k.Fact {
			names = append(names, k.Name)
		}
	}
	return names
}

// FactDefOf finds a derived fact by its name, with dashes or underscores.
func FactDefOf(name string) (views.FactDef, bool) { return views.FactDefOf(name) }

// RowKeyOf finds a key of a row by its name, as views does.
func RowKeyOf(name string) (views.RowKey, bool) { return views.RowKeyOf(name) }

// The words a filter takes besides a value: that the key has no value, or has one.
const (
	FactNone = views.FactNone
	FactAny  = views.FactAny
)

// KeyNames are the names of every key of a row, as an error lists them.
var KeyNames = views.KeyNames

// ParseAge reads a positive duration, such as 7d or 48h, as views does.
var ParseAge = views.ParseAge

// DeriveShown gives each item every derived fact that applies to it, as a list derives them, so that show and a list
// that selects a fact never disagree.
func (e *Engine) DeriveShown(items []*Item) error {
	return e.read(func(path string, x *index.Index) error {
		return e.deriveShown(x, items, factSource(path))
	})
}

func (e *Engine) deriveShown(x *index.Index, items []*Item, src views.FactSource) error {
	names := make([]string, len(views.FactDefs))
	for i, d := range views.FactDefs {
		names[i] = d.Name
	}
	rows := make([]index.Row, len(items))
	for i, it := range items {
		rows[i] = it.Row
	}
	if err := views.Derive(x, e.p, rows, names, src); err != nil {
		return err
	}
	for i, it := range items {
		it.Facts = rows[i].Facts
	}
	return nil
}
