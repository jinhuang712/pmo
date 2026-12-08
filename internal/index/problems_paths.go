package index

import (
	"fmt"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/preset"
)

// oneProblems finds the second item of a kind that a parent may have only one of.
func (x checker) oneProblems() ([]Problem, error) {
	var out []Problem
	for _, k := range x.p.Kinds {
		if !k.OnePerParent {
			continue
		}
		first := map[string]string{}
		err := x.pairsArgs(`SELECT id, parent FROM items WHERE kind = ? AND parent <> '' ORDER BY parent, rank, id`, 2, []any{k.Name},
			func(v []string) {
				if f, ok := first[v[1]]; ok {
					out = append(out, Problem{ID: v[0], Code: CodeOnePerParent, Preset: true,
						Message: fmt.Sprintf("%s has one %s, and %s is the first", v[1], k.Name, f)})
					return
				}
				first[v[1]] = v[0]
			})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// heldPath is an item that holds a path.
type heldPath struct{ id, path, kind string }

func (x checker) heldPaths() ([]heldPath, error) {
	var items []heldPath
	err := x.pairs(`SELECT id, filepath, kind FROM items WHERE filepath <> '' ORDER BY id`, 3, func(v []string) {
		items = append(items, heldPath{v[0], v[1], v[2]})
	})
	return items, err
}

// presetPaths is every path at which a doc of the preset is written: next to the
// store, and in the folder of each module.
func (x checker) presetPaths(items []heldPath) map[string]bool {
	taken := map[string]bool{}
	for _, d := range x.p.Docs {
		taken[d.File] = true
	}
	for _, h := range items {
		if k, ok := x.p.Kind(h.kind); ok && k.Role == preset.RoleModule {
			for _, d := range x.p.Docs {
				taken[h.path+"/"+d.File] = true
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
func (x checker) pathProblems() ([]Problem, error) {
	items, err := x.heldPaths()
	if err != nil {
		return nil, err
	}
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
	for _, h := range items {
		if taken[strings.ToLower(h.path)] {
			out = append(out, Problem{ID: h.id, Code: CodePathCollides, Preset: true,
				Message: fmt.Sprintf("path %s is where a doc of the preset is written", h.path)})
		}
		if ids := byPath[strings.ToLower(h.path)]; len(ids) > 1 {
			out = append(out, Problem{ID: h.id, Code: CodePathTaken, Preset: true,
				Message: fmt.Sprintf("path %s is held by %s", h.path, strings.Join(ids, ", "))})
		}
	}
	return out, nil
}
