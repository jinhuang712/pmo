package index

import (
	"fmt"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
)

// Codes of the problems a store may hold after a merge (specs/FORMAT.md).
const (
	CodeMissingParent = "missing-parent"
	CodeMissingLink   = "missing-link-target"
	CodeMissingRef    = "missing-ref-target"
	CodeFormerTaken   = "former-id-taken"
	CodeParentLoop    = "parent-loop"
	CodeMergeMarkers  = "merge-markers"
)

// Codes of the problems that break a rule of the preset.
const (
	CodeMissingField = "missing-field"
	CodeUnknownKind  = "unknown-kind"
	CodeStatus       = "unknown-status"
	CodePriority     = "unknown-priority"
	CodeSit          = "bad-place"
	CodeLink         = "bad-link"
	CodeBadField     = "bad-field"
	CodePathTaken    = "path-taken"
	CodeClass        = "unknown-class"
	CodeEffort       = "unknown-effort"
	CodeResult       = "unknown-result"
	CodeOnePerParent = "more-than-one"
	CodePathCollides = "path-collides"
	CodeSetting      = "bad-setting"
)

// Problem is one thing wrong in the store.
type Problem struct {
	ID      string `json:"id"`
	Code    string `json:"code"`
	Message string `json:"message"`
	// Preset is true for a rule of the preset, and false for a problem of the file itself.
	Preset bool `json:"-"`
}

// String is the line that check prints.
func (p Problem) String() string { return fmt.Sprintf("%s  %s  %s", p.ID, p.Code, p.Message) }

// Key identifies a problem, so that two runs can be compared.
func (p Problem) Key() string { return p.ID + "\x00" + p.Code + "\x00" + p.Message }

// Problems lists everything wrong in the store, sorted.
func (ix *Index) Problems() ([]Problem, error) {
	if err := ix.ensureRefs(); err != nil {
		return nil, err
	}
	x := checker{ix}
	var out []Problem
	for _, f := range []func() []Problem{x.missingParents, x.missingLinks, x.missingRefs, x.formerTaken, x.markedBodies, x.loopProblems, x.itemProblems, x.oneProblems, x.linkProblems, x.settingProblems} {
		out = append(out, f()...)
	}
	slices.SortFunc(out, func(a, b Problem) int { return strings.Compare(a.Key(), b.Key()) })
	return out, nil
}

// checker finds the problems of an index. It is a type of its own so that the index
// stays the loading and the reading, and the rules that make a problem stand apart.
type checker struct{ *Index }

// isItem reports whether an item has the ID.
func (x checker) isItem(id string) bool {
	_, ok := x.at[id]
	return ok
}

// fileProblem is a problem of the file itself, which no rule of the preset makes.
func fileProblem(id, code, format string, args ...any) Problem {
	return Problem{ID: id, Code: code, Message: fmt.Sprintf(format, args...)}
}

// missingParents finds the parents that name no item.
func (x checker) missingParents() []Problem {
	var out []Problem
	for _, r := range x.rows {
		if r.Parent != "" && !x.isItem(r.Parent) {
			out = append(out, fileProblem(r.ID, CodeMissingParent, "parent %s names no item; shown at the root", r.Parent))
		}
	}
	return out
}

// missingLinks finds the links to no item.
func (x checker) missingLinks() []Problem {
	var out []Problem
	for _, l := range x.links {
		if !x.isItem(l.Dst) {
			out = append(out, fileProblem(l.Src, CodeMissingLink, "link %s %s names no item", l.Type, l.Dst))
		}
	}
	return out
}

// missingRefs finds the references in a body to no item.
func (x checker) missingRefs() []Problem {
	var out []Problem
	for dst, srcs := range x.refsTo {
		if x.isItem(dst) {
			continue
		}
		for _, src := range srcs {
			out = append(out, fileProblem(src, CodeMissingRef, "the body refers to %s, which is no item", dst))
		}
	}
	return out
}

// formerTaken finds the former IDs that are also the ID of an item.
func (x checker) formerTaken() []Problem {
	var out []Problem
	for id, was := range x.was {
		for _, w := range was {
			if x.isItem(w) {
				out = append(out, fileProblem(id, CodeFormerTaken, "former ID %s is also the ID of another item", w))
			}
		}
	}
	return out
}

// markedBodies finds the bodies that hold merge markers.
func (x checker) markedBodies() []Problem {
	var out []Problem
	for id, body := range x.raw {
		if hasMergeMarkers(body) {
			out = append(out, fileProblem(id, CodeMergeMarkers, "the body holds merge markers"))
		}
	}
	return out
}

// settingProblems finds the settings that ask for what the preset does not have. Such a setting does nothing, and a
// merge or a text that was put back can bring one in. It is told under the ID of the settings, which is no item.
func (x checker) settingProblems() []Problem {
	var plan []string
	for _, d := range x.p.Docs {
		if d.Plan {
			plan = append(plan, d.File)
		}
	}
	var out []Problem
	for _, file := range x.writes {
		if !slices.Contains(plan, file) {
			out = append(out, Problem{ID: store.SettingsID, Code: CodeSetting, Preset: true,
				Message: fmt.Sprintf("write: %s names no doc of the plan; only these can be asked for: %s", file, strings.Join(plan, ", "))})
		}
	}
	if len(x.i18n) > 1 {
		out = append(out, Problem{ID: store.SettingsID, Code: CodeSetting, Preset: true,
			Message: "translations: only one translation file may be set"})
	}
	if len(x.docsDir) > 1 {
		out = append(out, Problem{ID: store.SettingsID, Code: CodeSetting, Preset: true,
			Message: "docs-dir: only one method-doc directory may be set"})
	}
	return out
}

// hasMergeMarkers reports whether a line of a body starts the way git starts a side of a conflict.
func hasMergeMarkers(body string) bool {
	for line := range strings.SplitSeq(body, "\n") {
		if strings.HasPrefix(line, "<<<<<<< ") || strings.HasPrefix(line, ">>>>>>> ") {
			return true
		}
	}
	return false
}

// loopProblems finds the items that sit on a loop of parents.
func (x checker) loopProblems() []Problem {
	if !slices.ContainsFunc(x.rows, func(r Row) bool { return !r.Placed() }) {
		return nil // every item is reached from the root, so none is on a loop
	}
	var out []Problem
	for _, id := range x.onLoops() {
		out = append(out, Problem{ID: id, Code: CodeParentLoop, Message: "the item is its own ancestor"})
	}
	return out
}

// The states of an item while onLoops walks up from it.
const (
	unwalked int8 = iota
	walking
	walked
)

// onLoops gives the items that are their own ancestor. It walks up from each item until it comes to the root, to
// an item already walked, or to an item of this walk, which closes a loop.
func (x checker) onLoops() []string {
	state := make([]int8, len(x.rows))
	var loops []string
	for i := range x.rows {
		loops = append(loops, x.walkUp(i, state)...)
	}
	return loops
}

// walkUp walks up from the item at place i through the items not yet walked, and gives the items of the loop that
// the walk closes, if it closes one.
func (x checker) walkUp(i int, state []int8) []string {
	var path []int
	j := i
	for j >= 0 && state[j] == unwalked {
		state[j] = walking
		path = append(path, j)
		j = x.parentAt(j)
	}
	var loop []string
	if j >= 0 && state[j] == walking {
		for _, k := range path[slices.Index(path, j):] {
			loop = append(loop, x.rows[k].ID)
		}
	}
	for _, k := range path {
		state[k] = walked
	}
	return loop
}

// parentAt gives the place of the parent of the item at place i, or -1 when it has none or names no item.
func (x checker) parentAt(i int) int {
	if p := x.rows[i].Parent; p != "" {
		if k, ok := x.at[p]; ok {
			return k
		}
	}
	return -1
}

type itemFacts struct {
	id, kind, title, status, from, proof, priority, class, effort, target, value, result, rank, path, parent, parentKind string
	kdepth                                                                                                               int
	hasParent                                                                                                            bool
}

// factsOf gives what the rules of an item look at: its fields, the kind of its parent, and its depth in the chain
// of its own kind, which is 0 for an item not reached from the root.
func (x checker) factsOf(r Row) itemFacts {
	f := itemFacts{id: r.ID, kind: r.Kind, title: r.Title, status: r.Status, from: r.From, proof: r.Proof,
		priority: r.Priority, class: r.Class, effort: r.Effort, target: r.Target, value: r.Value, result: r.Result,
		rank: r.Rank, path: r.Path, parent: r.Parent}
	if r.Placed() {
		f.kdepth = r.KDepth
	}
	if k, ok := x.at[r.Parent]; ok {
		f.hasParent, f.parentKind = true, x.rows[k].Kind
	}
	return f
}

func (x checker) itemProblems() []Problem {
	var out []Problem
	for _, r := range x.rows {
		out = append(out, x.checkItem(x.factsOf(r))...)
	}
	return append(out, x.pathProblems()...)
}

func (x checker) checkItem(f itemFacts) []Problem {
	msgs := x.kindProblems(f)
	msgs = append(msgs, x.placeProblems(f)...)
	out := make([]Problem, 0, len(msgs))
	for _, m := range msgs {
		out = append(out, Problem{ID: f.id, Code: m.code, Message: m.msg, Preset: true})
	}
	return out
}

// kindProblems checks the fields of an item that its kind decides.
func (x checker) kindProblems(f itemFacts) []codeMsg {
	var out []codeMsg
	for _, req := range []struct{ name, value string }{{"kind", f.kind}, {"title", f.title}, {"rank", f.rank}} {
		if req.value == "" {
			out = append(out, codeMsg{CodeMissingField, req.name + " is required"})
		}
	}
	kind, known := x.p.Kind(f.kind)
	if !known && f.kind != "" {
		return append(out, codeMsg{CodeUnknownKind, fmt.Sprintf("kind %q is not one of: %s", f.kind, strings.Join(x.p.KindNames(), ", "))})
	}
	if known {
		out = append(out, x.fieldProblems(kind, f)...)
	}
	return out
}

// placeProblems checks the place an item sits at.
func (x checker) placeProblems(f itemFacts) []codeMsg {
	var out []codeMsg
	parentKind := ""
	if f.hasParent {
		parentKind = f.parentKind
	}
	if rule := x.p.CheckSit(f.kind, parentKind, f.kdepth); rule != "" {
		out = append(out, codeMsg{CodeSit, rule})
	}
	return out
}

type codeMsg struct{ code, msg string }

// fieldProblems checks the status and the path of an item against what its kind has.
func (x checker) fieldProblems(kind preset.Kind, f itemFacts) []codeMsg {
	var out []codeMsg
	switch {
	case kind.Status && f.status == "":
		out = append(out, codeMsg{CodeMissingField, "status is required"})
	case !kind.Status && f.status != "":
		out = append(out, codeMsg{CodeBadField, fmt.Sprintf("kind %s takes no status", kind.Name)})
	case f.status != "":
		if _, ok := x.p.Status(f.status); !ok {
			out = append(out, codeMsg{CodeStatus, fmt.Sprintf("status %q is not one of: %s", f.status, strings.Join(x.p.StatusNames(), ", "))})
		}
	}
	out = append(out, x.sideProblems(f)...)
	out = append(out, x.attributeProblems(kind, f)...)
	if kind.Role == preset.RoleLead {
		return append(out, x.leadPathProblems(f)...)
	}
	switch {
	case kind.Path && f.path == "":
		out = append(out, codeMsg{CodeMissingField, "path is required"})
	case !kind.Path && f.path != "":
		out = append(out, codeMsg{CodeBadField, fmt.Sprintf("kind %s takes no path", kind.Name)})
	}
	return out
}

// leadPathProblems checks that a lead under a doc has no path, and a lead at the root or under a module names a preset doc.
func (x checker) leadPathProblems(f itemFacts) []codeMsg {
	if f.parentKind == x.p.KindOfRole(preset.RoleDoc) {
		if f.path != "" {
			return []codeMsg{{CodeBadField, "lead under a doc takes no path"}}
		}
		return nil
	}
	if f.parent != "" && !f.hasParent {
		return nil
	}
	if f.parentKind != "" && f.parentKind != x.p.KindOfRole(preset.RoleModule) {
		return nil
	}
	return x.presetDocPathProblems(f.path)
}

func (x checker) presetDocPathProblems(path string) []codeMsg {
	if path == "" {
		return []codeMsg{{CodeMissingField, "path is required"}}
	}
	if _, ok := x.p.DocByFile(path); !ok {
		return []codeMsg{{CodeBadField, fmt.Sprintf("lead path %q is not a doc of the preset (%s)", path, strings.Join(x.p.DocFiles(), ", "))}}
	}
	return nil
}

// linkProblems finds the links that the preset does not allow between the kinds of their ends.
func (x checker) linkProblems() []Problem {
	var out []Problem
	for _, l := range x.links {
		to := ""
		if k, ok := x.at[l.Dst]; ok {
			to = x.rows[k].Kind
		}
		if rule := x.p.CheckLink(l.Type, x.rows[x.at[l.Src]].Kind, to); rule != "" {
			out = append(out, Problem{ID: l.Src, Code: CodeLink, Message: fmt.Sprintf("link %s %s: %s", l.Type, l.Dst, rule), Preset: true})
		}
	}
	return out
}
