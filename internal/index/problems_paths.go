package index

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/preset"
)

// oneProblems finds the second item of a kind that a parent may have only one of. The first is the one of the
// lowest rank, and then of the lowest ID.
func (x checker) oneProblems() []Problem {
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
func (x checker) secondOnes(kind string) []Problem {
	if k, ok := x.p.Kind(kind); ok && k.Role == preset.RoleLead {
		return x.secondLeads(kind)
	}
	return x.secondByKey(x.childrenOfKind(kind), func(r Row) (string, string) { return r.Parent, r.Parent })
}

func (x checker) secondByKey(held []Row, keyFn func(Row) (key, label string)) []Problem {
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
			out = append(out, Problem{ID: r.ID, Code: CodeOnePerParent, Preset: true,
				Message: fmt.Sprintf("%s has one %s, and %s is the first", label, kind, f)})
			continue
		}
		first[key] = r.ID
	}
	return out
}

func (x checker) secondLeads(kind string) []Problem {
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

func (x checker) isModuleRow(id string) bool {
	k, ok := x.at[id]
	return ok && x.rows[k].Kind == x.p.KindOfRole(preset.RoleModule)
}

// childrenOfKind gives the items of the kind that name a parent, by parent, rank and ID.
func (x checker) childrenOfKind(kind string) []Row {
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
func (x checker) heldPaths() []heldPath {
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
func (x checker) presetPaths(items []heldPath) map[string]bool {
	taken := map[string]bool{}
	for _, d := range x.p.Docs {
		taken[x.DocPath(d.File, "")] = true
	}
	for _, h := range items {
		if k, ok := x.p.Kind(h.kind); ok && k.Role == preset.RoleModule {
			for _, d := range x.p.Docs {
				taken[x.DocPath(d.File, h.path)] = true
			}
		}
	}
	return taken
}

// sideProblems checks the stage that an item left: it is kept only beside the main line, and it names a stage of that line.
func (x checker) sideProblems(f itemFacts) []codeMsg {
	switch {
	case f.from == "":
	case !x.p.IsSide(f.status):
		return []codeMsg{{CodeBadField, "from is kept only while the status is one of: " + strings.Join(x.p.SideNames(), ", ")}}
	default:
		if s, ok := x.p.Status(f.from); !ok || s.Side {
			return []codeMsg{{CodeStatus, fmt.Sprintf("from %q is not a stage of the main line", f.from)}}
		}
	}
	return nil
}

// attributeProblems checks the proof, the priority, the class and the effort of an item, and what a check came to, against what its kind may have.
func (x checker) attributeProblems(kind preset.Kind, f itemFacts) []codeMsg {
	var out []codeMsg
	check := func(name, value string, allowed bool, valid bool, code string, values []string) {
		switch {
		case value == "":
		case !allowed:
			out = append(out, codeMsg{CodeBadField, fmt.Sprintf("kind %s takes no %s", kind.Name, name)})
		case !valid:
			out = append(out, codeMsg{code, fmt.Sprintf("%s %q is not one of: %s", name, value, strings.Join(values, ", "))})
		}
	}
	classes := x.p.ClassesOf(kind)
	check("proof", f.proof, kind.Status || kind.Eval, true, CodeBadField, nil)
	check("priority", f.priority, kind.Status, x.p.ValidPriority(f.priority), CodePriority, x.p.Priorities)
	check("class", f.class, len(classes) > 0, slices.Contains(classes, f.class), CodeClass, classes)
	check("effort", f.effort, kind.Status, x.p.ValidEffort(f.effort), CodeEffort, x.p.Efforts)
	check("target", f.target, kind.Eval, true, CodeBadField, nil)
	check("value", f.value, kind.Eval, true, CodeBadField, nil)
	check("result", f.result, kind.Eval, slices.Contains(x.p.Results, f.result), CodeResult, x.p.Results)
	return out
}

// pathProblems finds a path that two items hold, and a path that a doc of the preset would use. Two paths that differ
// only in case count as one, since they are one file on macOS and on Windows.
func (x checker) pathProblems() []Problem {
	return x.pathProblemsOf(x.heldPaths())
}

// pathProblemsOf is pathProblems over the items that hold a path, by ID.
func (x checker) pathProblemsOf(items []heldPath) []Problem {
	byPath := map[string][]string{}
	for _, h := range items {
		key := strings.ToLower(h.path)
		byPath[key] = append(byPath[key], h.id)
	}
	taken := map[string]bool{}
	for p := range x.presetPaths(items) {
		taken[strings.ToLower(p)] = true
	}
	var out []Problem
	dir := x.DocsDir()
	for _, h := range items {
		if dir != "" && h.kind == x.p.KindOfRole(preset.RoleModule) && strings.EqualFold(h.path, dir) {
			out = append(out, Problem{ID: h.id, Code: CodePathCollides, Preset: true,
				Message: fmt.Sprintf("path %s collides with docs-dir", h.path)})
		}
		if taken[strings.ToLower(h.path)] {
			out = append(out, Problem{ID: h.id, Code: CodePathCollides, Preset: true,
				Message: fmt.Sprintf("path %s is where a doc of the preset is written", h.path)})
		}
		if ids := byPath[strings.ToLower(h.path)]; len(ids) > 1 {
			out = append(out, Problem{ID: h.id, Code: CodePathTaken, Preset: true,
				Message: fmt.Sprintf("path %s is held by %s", h.path, strings.Join(ids, ", "))})
		}
	}
	return out
}
