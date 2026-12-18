package engine

import (
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
	"github.com/jinhuang712/pmo/internal/views"
)

// checkValues refuses a filter value that the preset does not know.
func checkValues(what string, vals, known []string) error {
	for _, v := range vals {
		if !slices.Contains(known, v) {
			return fail("%s %q is not one of: %s", what, v, strings.Join(known, ", "))
		}
	}
	return nil
}

// FieldFilter keeps items by the fields they store, as a list and a tree both take them, so that the two cannot
// differ. An empty field keeps every item.
type FieldFilter struct {
	Kinds, Statuses, Priorities []string
	// Classes keeps the items that count as any of these classes: their own, or else the default of their kind.
	Classes, Efforts []string
	// Tags keeps the items that carry any of these tags.
	Tags []string
	// Open keeps the items that are not done and not put away.
	Open bool
	// Missing keeps the items that lack any of these fields, as views.MissingSet says.
	Missing []string
	// For keeps items matching this relative path prefix (plus global unscoped items).
	For string
}

// validate refuses a value of a field that the preset does not know, and a path that leaves the project.
func (f FieldFilter) validate(p *preset.Preset) error {
	if _, err := cleanForPath(f.For); err != nil {
		return err
	}
	for _, chk := range []error{
		checkValues("kind", f.Kinds, p.KindNames()),
		checkValues("status", f.Statuses, p.StatusNames()),
		checkValues("priority", f.Priorities, p.Priorities),
		checkValues("class", f.Classes, p.AllClasses()),
		checkValues("effort", f.Efforts, p.Efforts),
		checkValues("--missing: field", f.Missing, views.MissingFields),
	} {
		if chk != nil {
			return chk
		}
	}
	return nil
}

// index gives the part of the filter that the index applies as it lists, under the item of the full ID in.
func (f FieldFilter) index(in string) index.Filter {
	return index.Filter{Kinds: f.Kinds, Statuses: f.Statuses, Priorities: f.Priorities, Classes: f.Classes, Efforts: f.Efforts, Tags: f.Tags, In: in}
}

// keepFields keeps the rows that pass the part of the filter that reads more than the index applies: open, missing
// and the path.
func (e *Engine) keepFields(x *index.Index, rows []index.Row, f FieldFilter) ([]index.Row, error) {
	if f.Open {
		rows = slices.DeleteFunc(rows, func(r index.Row) bool { return r.Status == "" || e.p.IsClosed(r.Status) })
	}
	if len(f.Missing) > 0 {
		var err error
		if rows, err = e.listMissing(x, rows, f.Missing); err != nil {
			return nil, err
		}
	}
	return e.filterByFor(x, rows, f.For)
}

// ListRequest says which items to list. An empty field keeps every item.
type ListRequest struct {
	FieldFilter
	// In keeps the descendants of this item.
	In string
	// Full fills each returned row's Body.
	Full bool
	// Facts keeps the items whose derived facts pass every one of these filters.
	Facts []views.KeyFilter
	// Derive names more derived facts to give each row, beside those that the filters name.
	Derive []string
	// Walk keeps the items that a walk along relations reaches, in the order it reaches them.
	Walk Walk
	// Sort orders the rows by these keys, each with a - before it to sort from the highest value down; rows equal on
	// every key keep the order of the read.
	Sort []string
	// By names the keys that the rows are grouped by, which the read derives when they are facts.
	By []string
}

// factNames are the derived facts that a request reads: those its filters name, then those it asks to give.
func (q ListRequest) factNames() []string {
	names := factNamesOf(q.Facts)
	keyed, _ := keyFacts(q.Sort, q.By) // validate has refused keys that no row has
	return uniqNames(append(append(names, q.Derive...), keyed...))
}

// uniqNames gives each name once, in the order first given.
func uniqNames(names []string) []string {
	var out []string
	for _, n := range names {
		if !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

func (q ListRequest) validate(e *Engine) error {
	if err := e.checkQueries(q.Facts, q.Derive, q.Walk); err != nil {
		return err
	}
	if _, err := keyFacts(q.Sort, q.By); err != nil {
		return err
	}
	if err := q.FieldFilter.validate(e.p); err != nil {
		return err
	}
	return q.Walk.startless("list")
}

// List gives one row for each item that the request keeps, in tree order.
func (e *Engine) List(q ListRequest) ([]Row, error) {
	if err := q.validate(e); err != nil {
		return nil, err
	}
	var rows []Row
	err := e.read(func(path string, x *index.Index) error {
		var err error
		rows, err = e.list(x, q, views.NewQuery(x, e.p, factSource(path)))
		return err
	})
	return rows, err
}

func (e *Engine) list(x *index.Index, q ListRequest, query *views.Query) ([]Row, error) {
	f, err := listFilter(x, q)
	if err != nil {
		return nil, err
	}
	rows, err := x.List(f)
	if err != nil {
		return nil, err
	}
	if rows, err = e.keepFields(x, rows, q.FieldFilter); err != nil {
		return nil, err
	}
	if rows, err = e.filterFacts(x, query, rows, q.Facts, q.factNames()); err != nil {
		return nil, err
	}
	if rows, err = e.walkList(x, rows, q.Walk); err != nil {
		return nil, err
	}
	if q.Full {
		if err := fillRowBodies(x, rows); err != nil {
			return nil, err
		}
	}
	if err := e.markReplaced(x, rows); err != nil {
		return nil, err
	}
	keys, _ := parseSort(q.Sort) // validate has refused keys that no row has
	views.SortRows(e.p, keys, rows)
	return nonNil(rows), nil
}

func (e *Engine) listMissing(x *index.Index, rows []index.Row, fields []string) ([]index.Row, error) {
	missing, err := views.MissingSet(x, e.p, fields)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(rows, func(r index.Row) bool { return !missing[r.ID] }), nil
}

func listFilter(x *index.Index, q ListRequest) (index.Filter, error) {
	if q.In == "" {
		return q.index(""), nil
	}
	id, err := x.Resolve(q.In)
	if err != nil {
		return index.Filter{}, fail("--in: %w", err)
	}
	return q.index(id), nil
}

// CheckKinds fails when a name is not a kind of the preset.
func (e *Engine) CheckKinds(kinds []string) error {
	return checkValues("kind", kinds, e.p.KindNames())
}

func cleanForPath(raw string) (string, error) {
	if raw == "" {
		return "", nil
	}
	clean, ok := store.CleanPath(raw)
	if !ok {
		return "", usageErr("--for %q: %s", raw, store.PathRules)
	}
	return clean, nil
}

func (e *Engine) filterByFor(x *index.Index, rows []index.Row, rawFor string) ([]index.Row, error) {
	target, err := cleanForPath(rawFor)
	if err != nil || target == "" {
		return rows, err
	}
	modPaths, err := modulePaths(x, e.p)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(rows, func(r index.Row) bool {
		return !matchesForPath(r, e.p, modPaths, target)
	}), nil
}

func modulePaths(x *index.Index, p *preset.Preset) (map[string]string, error) {
	all, err := x.List(index.Filter{})
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, r := range all {
		if k, ok := p.Kind(r.Kind); ok && k.Role == preset.RoleModule && r.Path != "" {
			out[r.ID] = r.Path
		}
	}
	return out, nil
}

func matchesForPath(r index.Row, p *preset.Preset, modPaths map[string]string, target string) bool {
	if len(r.Scopes) > 0 {
		return slices.ContainsFunc(r.Scopes, func(s string) bool { return pathMatches(s, target) })
	}
	if r.Module != "" {
		if mp := modPaths[r.Module]; mp != "" {
			return pathMatches(mp, target)
		}
	}
	if k, ok := p.Kind(r.Kind); ok && k.Role == preset.RoleModule && r.Path != "" {
		return pathMatches(r.Path, target)
	}
	return true
}

func pathMatches(a, b string) bool {
	return a == b || strings.HasPrefix(b, a+"/") || strings.HasPrefix(a, b+"/")
}

func fillRowBodies(x *index.Index, rows []index.Row) error {
	for i := range rows {
		b, err := x.Body(rows[i].ID)
		if err != nil {
			return err
		}
		rows[i].Body = b
	}
	return nil
}
