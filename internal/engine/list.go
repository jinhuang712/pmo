package engine

import (
	"path/filepath"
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

// ListRequest says which items to list. An empty field keeps every item.
type ListRequest struct {
	Kinds, Statuses, Priorities []string
	Classes, Efforts, Tags      []string
	// In keeps the descendants of this item.
	In string
	// Checkpoint keeps what this checkpoint delivers, in the order of its work.
	Checkpoint string
	// Subwork adds to what Checkpoint delivers its subwork, each item after the item it comes through.
	Subwork bool
	// Unplanned keeps schedulable leaf work items that no checkpoint delivers.
	Unplanned bool
	// Open keeps the items that are not done and not put away.
	Open bool
	// Uncovered keeps the must-have features that carry no evidence. A design rule never owes evidence.
	Uncovered bool
	// Missing keeps the items that lack any of these fields, as views.MissingSet says.
	Missing []string
	// For keeps items matching this relative path prefix (plus global unscoped items).
	For string
	// Full fills each returned row's Body.
	Full bool
	// Facts keeps the items whose derived facts pass every one of these filters.
	Facts []views.FactFilter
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
	var names []string
	for _, f := range q.Facts {
		names = append(names, f.Name)
	}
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
	if q.Unplanned && q.Checkpoint != "" {
		return usageErr("--unplanned and --checkpoint cannot go together")
	}
	if q.Subwork && q.Checkpoint == "" {
		return usageErr("--subwork goes with --checkpoint")
	}
	if _, err := cleanForPath(q.For); err != nil {
		return err
	}
	p := e.p
	for _, chk := range []error{
		checkValues("kind", q.Kinds, p.KindNames()),
		checkValues("status", q.Statuses, p.StatusNames()),
		checkValues("priority", q.Priorities, p.Priorities),
		checkValues("class", q.Classes, p.AllClasses()),
		checkValues("effort", q.Efforts, p.Efforts),
		checkValues("--missing: field", q.Missing, views.MissingFields),
		q.Walk.startless("list"),
	} {
		if chk != nil {
			return chk
		}
	}
	return nil
}

// List gives one row for each item that the request keeps, in tree order.
func (e *Engine) List(q ListRequest) ([]Row, error) {
	if err := q.validate(e); err != nil {
		return nil, err
	}
	var rows []Row
	err := e.read(func(path string, x *index.Index) error {
		var err error
		rows, err = e.list(x, q, filepath.Dir(path))
		return err
	})
	return rows, err
}

func (e *Engine) list(x *index.Index, q ListRequest, dir string) ([]Row, error) {
	f, err := listFilter(x, q)
	if err != nil {
		return nil, err
	}
	rows, err := x.List(f)
	if err != nil {
		return nil, err
	}
	if rows, err = e.filterListRows(x, rows, q, dir); err != nil {
		return nil, err
	}
	if rows, err = e.filterFacts(x, rows, q.Facts, q.factNames()); err != nil {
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

func (e *Engine) filterListRows(x *index.Index, rows []index.Row, q ListRequest, dir string) ([]index.Row, error) {
	if q.Open {
		rows = slices.DeleteFunc(rows, func(r index.Row) bool { return r.Status == "" || e.p.IsClosed(r.Status) })
	}
	// each filter that reads more of the store than a row, in turn, when it is asked for
	for _, f := range []struct {
		on   bool
		keep func([]index.Row) ([]index.Row, error)
	}{
		{q.Checkpoint != "", func(rows []index.Row) ([]index.Row, error) { return e.workAmong(x, rows, q) }},
		{q.Unplanned, func(rows []index.Row) ([]index.Row, error) { return e.listUnplanned(x, rows) }},
		{q.Uncovered, func(rows []index.Row) ([]index.Row, error) { return listUncovered(x, e.p, rows, dir) }},
		{len(q.Missing) > 0, func(rows []index.Row) ([]index.Row, error) { return e.listMissing(x, rows, q.Missing) }},
	} {
		if !f.on {
			continue
		}
		var err error
		if rows, err = f.keep(rows); err != nil {
			return nil, err
		}
	}
	return e.filterByFor(x, rows, q.For)
}

func (e *Engine) listMissing(x *index.Index, rows []index.Row, fields []string) ([]index.Row, error) {
	missing, err := views.MissingSet(x, e.p, fields)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(rows, func(r index.Row) bool { return !missing[r.ID] }), nil
}

func listUncovered(x *index.Index, p *preset.Preset, rows []index.Row, dir string) ([]index.Row, error) {
	uncovered, err := views.UncoveredSet(x, p, folderOf(dir))
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(rows, func(r index.Row) bool { return !uncovered[r.ID] }), nil
}

func listFilter(x *index.Index, q ListRequest) (index.Filter, error) {
	f := index.Filter{Kinds: q.Kinds, Statuses: q.Statuses, Priorities: q.Priorities, Classes: q.Classes, Efforts: q.Efforts, Tags: q.Tags}
	if q.In != "" {
		id, err := x.Resolve(q.In)
		if err != nil {
			return f, fail("--in: %w", err)
		}
		f.In = id
	}
	return f, nil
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
