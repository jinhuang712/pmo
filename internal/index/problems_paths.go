package index

import (
	"cmp"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
)

// pathChecker checks one-per-parent uniqueness and path collision rules across the index.
type pathChecker struct{ *Index }

// oneProblems finds the second item of a kind that a parent may have only one of. The first is the one of the
// lowest rank, and then of the lowest ID.
func (x pathChecker) oneProblems() []Problem {
	var out []Problem
	for _, k := range x.p.Kinds {
		if k.OnePerParent {
			out = append(out, x.secondOnes(k.Name)...)
		}
	}
	return out
}

// secondOnes finds the items of the kind that come after the first of that kind under their parent.
// Leads of preset docs are unique per (module, preset doc file) rather than per parent.
func (x pathChecker) secondOnes(kind string) []Problem {
	if k, ok := x.p.Kind(kind); ok && k.Role == preset.RoleLead {
		return x.secondLeads(kind)
	}
	return x.secondByKey(x.childrenOfKind(kind), func(r Row) (string, string) { return r.Parent, r.Parent })
}

func (x pathChecker) secondByKey(held []Row, keyFn func(Row) (key, label string)) []Problem {
	kind := ""
	if len(held) > 0 {
		kind = held[0].Kind
	}
	first := map[string]string{}
	var out []Problem
	for _, r := range held {
		key, label := keyFn(r)
		if key == "" {
			continue
		}
		if f, ok := first[key]; ok {
			out = append(out, Problem{
				ID: r.ID, Code: CodeOnePerParent, Preset: true,
				Message: fmt.Sprintf("%s has one %s, and %s is the first", label, kind, f),
			})
			continue
		}
		first[key] = r.ID
	}
	return out
}

func (x pathChecker) secondLeads(kind string) []Problem {
	var docHeld, presetHeld []Row
	for _, r := range x.rows {
		if r.Kind != kind {
			continue
		}
		if r.Parent != "" && !x.isModuleRow(r.Parent) {
			docHeld = append(docHeld, r)
		} else if r.Path != "" {
			presetHeld = append(presetHeld, r)
		}
	}
	byParentRank := func(a, b Row) int {
		return cmp.Or(strings.Compare(a.Parent, b.Parent), strings.Compare(a.Rank, b.Rank), strings.Compare(a.ID, b.ID))
	}
	slices.SortFunc(docHeld, byParentRank)
	slices.SortFunc(presetHeld, func(a, b Row) int {
		return cmp.Or(strings.Compare(a.Module, b.Module), strings.Compare(a.Path, b.Path), strings.Compare(a.Rank, b.Rank), strings.Compare(a.ID, b.ID))
	})
	out := x.secondByKey(docHeld, func(r Row) (string, string) { return r.Parent, r.Parent })
	return append(out, x.secondByKey(presetHeld, func(r Row) (string, string) {
		label := r.Path
		if r.Module != "" {
			label = r.Module + " " + r.Path
		}
		return r.Module + "\x00" + r.Path, label
	})...)
}

func (x pathChecker) isModuleRow(id string) bool {
	k, ok := x.at[id]
	return ok && x.rows[k].Kind == x.p.KindOfRole(preset.RoleModule)
}

// childrenOfKind gives the items of the kind that name a parent, by parent, rank and ID.
func (x pathChecker) childrenOfKind(kind string) []Row {
	var held []Row
	for _, r := range x.rows {
		if r.Kind == kind && r.Parent != "" {
			held = append(held, r)
		}
	}
	slices.SortFunc(held, func(a, b Row) int {
		return cmp.Or(strings.Compare(a.Parent, b.Parent), strings.Compare(a.Rank, b.Rank), strings.Compare(a.ID, b.ID))
	})
	return held
}

// heldPath is an item that holds a path.
type heldPath struct{ id, path, kind string }

// heldPaths gives the items that hold a path of a file or module, by ID. Preset-doc leads
// name the doc they introduce rather than owning a file of their own.
func (x pathChecker) heldPaths() []heldPath {
	var items []heldPath
	leadKind := x.p.KindOfRole(preset.RoleLead)
	for _, r := range x.rows {
		if r.Path != "" && r.Kind != leadKind {
			items = append(items, heldPath{r.ID, r.Path, r.Kind})
		}
	}
	slices.SortFunc(items, func(a, b heldPath) int { return strings.Compare(a.id, b.id) })
	return items
}

// presetPaths is every path at which a doc of the preset is written: under DocsDir (or next to the store)
// for the root scope, and in the folder of each module.
func (x pathChecker) presetPaths(items []heldPath) map[string]bool {
	taken := map[string]bool{}
	var files []string
	for _, d := range x.p.Docs {
		if d.ReserveOnWrite && !slices.Contains(x.writes, d.File) {
			continue
		}
		files = append(files, d.File)
		taken[x.DocPath(d.File, "")] = true
	}
	for _, h := range items {
		if k, ok := x.p.Kind(h.kind); ok && k.Role == preset.RoleModule {
			for _, file := range files {
				taken[x.DocPath(file, h.path)] = true
			}
		}
	}
	return taken
}

func (x pathChecker) pathProblems() []Problem {
	return x.pathProblemsOf(x.heldPaths())
}

// pathProblemsOf is pathProblems over the items that hold a path, by ID.
func (x pathChecker) pathProblemsOf(items []heldPath) []Problem {
	byPath := map[string][]string{}
	for _, h := range items {
		key := strings.ToLower(h.path)
		byPath[key] = append(byPath[key], h.id)
	}
	taken := map[string]bool{}
	for p := range x.presetPaths(items) {
		taken[strings.ToLower(p)] = true
	}
	out := x.folderProblems(items, taken)
	dir := x.DocsDir()
	for _, h := range items {
		out = append(out, reservedProblem(h)...)
		if dir != "" && h.kind == x.p.KindOfRole(preset.RoleModule) && strings.EqualFold(h.path, dir) {
			out = append(out, Problem{
				ID: h.id, Code: CodePathCollides, Preset: true,
				Message: fmt.Sprintf("path %s collides with docs-dir", h.path),
			})
		}
		if taken[strings.ToLower(h.path)] {
			out = append(out, Problem{
				ID: h.id, Code: CodePathCollides, Preset: true,
				Message: fmt.Sprintf("path %s is where a doc of the preset is written", h.path),
			})
		}
		if ids := byPath[strings.ToLower(h.path)]; len(ids) > 1 {
			out = append(out, Problem{
				ID: h.id, Code: CodePathTaken, Preset: true,
				Message: fmt.Sprintf("path %s is held by %s", h.path, strings.Join(ids, ", ")),
			})
		}
	}
	return out
}

// folderProblems finds an item whose path lies under a path where a file is written, by a doc item or as a doc of
// the preset: that file would have to be a folder too, and writing the docs would fail after the store is saved.
// presetFiles holds the paths of the docs of the preset, in lower case, as paths are compared everywhere here.
func (x pathChecker) folderProblems(items []heldPath, presetFiles map[string]bool) []Problem {
	files := map[string]string{}
	for p := range presetFiles {
		files[p] = "a doc of the preset is written"
	}
	module := x.p.KindOfRole(preset.RoleModule)
	for _, h := range items {
		if h.kind != module {
			files[strings.ToLower(h.path)] = h.id + " is written"
		}
	}
	var out []Problem
	for _, h := range items {
		for dir := path.Dir(h.path); dir != "." && dir != "/"; dir = path.Dir(dir) {
			if what, ok := files[strings.ToLower(dir)]; ok {
				out = append(out, Problem{
					ID: h.id, Code: CodePathCollides, Preset: true,
					Message: fmt.Sprintf("path %s needs %s to be a folder, where %s as a file", h.path, dir, what),
				})
				break
			}
		}
	}
	return out
}

// reservedProblem is the problem of an item whose path is one where pmo never writes, such as a path in .git.
func reservedProblem(h heldPath) []Problem {
	why := store.Reserved(h.path)
	if why == "" {
		return nil
	}
	return []Problem{{ID: h.id, Code: CodePathReserved, Preset: true, Message: fmt.Sprintf("path %s %s, where pmo never writes", h.path, why)}}
}
