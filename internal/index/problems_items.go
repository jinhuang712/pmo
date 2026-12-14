package index

import (
	"fmt"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/preset"
)

// itemChecker checks per-item preset rules: required fields, placement, status, attributes, and lead paths.
type itemChecker struct{ *Index }

type itemFacts struct {
	id, kind, title, status, from, proof, priority, class, effort, target, value, result, rank, path, parent, parentKind string
	on                                                                                                                   []string
	kdepth                                                                                                               int
	hasParent                                                                                                            bool
}

type codeMsg struct{ code, msg string }

func (x itemChecker) problems() []Problem {
	var out []Problem
	for _, r := range x.rows {
		out = append(out, x.checkItem(x.factsOf(r))...)
		out = append(out, x.fileRoleProblems(r)...)
	}
	return out
}

func (x itemChecker) fileRoleProblems(r Row) []Problem {
	var out []Problem
	for f, role := range r.FileRoles {
		if !x.p.ValidFileRole(role) {
			out = append(out, Problem{
				ID: r.ID, Code: CodeBadField, Preset: true,
				Message: fmt.Sprintf("file %q: role %q is not one of: %s", f, role, strings.Join(x.p.FileRoles, ", ")),
			})
		}
	}
	return out
}

func (x itemChecker) factsOf(r Row) itemFacts {
	f := itemFacts{
		id: r.ID, kind: r.Kind, title: r.Title, status: r.Status, from: r.From, proof: r.Proof,
		priority: r.Priority, class: r.Class, effort: r.Effort, target: r.Target, value: r.Value, result: r.Result,
		rank: r.Rank, path: r.Path, parent: r.Parent, on: r.On,
	}
	if r.Placed() {
		f.kdepth = r.KDepth
	}
	if k, ok := x.at[r.Parent]; ok {
		f.hasParent, f.parentKind = true, x.rows[k].Kind
	}
	return f
}

func (x itemChecker) checkItem(f itemFacts) []Problem {
	msgs := x.kindProblems(f)
	msgs = append(msgs, x.placeProblems(f)...)
	out := make([]Problem, 0, len(msgs))
	for _, m := range msgs {
		out = append(out, Problem{ID: f.id, Code: m.code, Message: m.msg, Preset: true})
	}
	return out
}

func (x itemChecker) kindProblems(f itemFacts) []codeMsg {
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

func (x itemChecker) placeProblems(f itemFacts) []codeMsg {
	parentKind := ""
	if f.hasParent {
		parentKind = f.parentKind
	}
	if rule := x.p.CheckSit(f.kind, parentKind, f.kdepth); rule != "" {
		return []codeMsg{{CodeSit, rule + x.deliveryInstead(f)}}
	}
	return nil
}

// deliveryInstead says, of an item placed under a checkpoint that may deliver it but not hold it, how to put it where
// it may sit and schedule it there instead: one asking for work under a checkpoint means the delivery. It says
// nothing of any other place.
func (x itemChecker) deliveryInstead(f itemFacts) string {
	k, ok := x.p.Kind(f.parentKind)
	own, known := x.p.Kind(f.kind)
	link := x.p.DeliveryLink
	if !f.hasParent || !ok || !k.Checkpoint || link == "" || x.p.CheckLink(link, f.parentKind, f.kind) != "" {
		return ""
	}
	if known && !own.Status && !own.Eval {
		return "" // a checkpoint that delivers it would only refer to it, since it is never done
	}
	return fmt.Sprintf("; a %s %s its work by a link, and an item under it is not its work, so put %s where it may sit "+
		"and run pmo plan %s --in %s, or both in one pmo batch", f.parentKind, link, f.id, f.id, f.parent)
}

func (x itemChecker) fieldProblems(kind preset.Kind, f itemFacts) []codeMsg {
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

func (x itemChecker) leadPathProblems(f itemFacts) []codeMsg {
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

func (x itemChecker) presetDocPathProblems(path string) []codeMsg {
	if path == "" {
		return []codeMsg{{CodeMissingField, "path is required"}}
	}
	if _, ok := x.p.DocByFile(path); !ok {
		return []codeMsg{{CodeBadField, fmt.Sprintf("lead path %q is not a doc of the preset (%s)", path, strings.Join(x.p.DocFiles(), ", "))}}
	}
	return nil
}

func (x itemChecker) sideProblems(f itemFacts) []codeMsg {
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

func (x itemChecker) attributeProblems(kind preset.Kind, f itemFacts) []codeMsg {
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
	return append(out, x.onProblems(kind, f.on)...)
}

func (x itemChecker) onProblems(kind preset.Kind, on []string) []codeMsg {
	if len(on) == 0 {
		return nil
	}
	if !kind.Taskset {
		return []codeMsg{{CodeBadField, fmt.Sprintf("kind %s takes no on", kind.Name)}}
	}
	lt, ok := x.p.LinkType(x.p.PassLink)
	var out []codeMsg
	for _, k := range on {
		if !ok || !slices.Contains(lt.From, k) {
			out = append(out, codeMsg{CodeBadField, fmt.Sprintf("on %q is not one of: %s", k, strings.Join(lt.From, ", "))})
		}
	}
	return out
}
