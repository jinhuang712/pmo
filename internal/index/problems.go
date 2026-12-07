package index

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/preset"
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
	CodePathCollides = "path-collides"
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
func (x *Index) Problems() ([]Problem, error) {
	var out []Problem
	for _, f := range []func() ([]Problem, error){x.fileProblems, x.loopProblems, x.itemProblems, x.linkProblems} {
		ps, err := f()
		if err != nil {
			return nil, err
		}
		out = append(out, ps...)
	}
	slices.SortFunc(out, func(a, b Problem) int { return strings.Compare(a.Key(), b.Key()) })
	return out, nil
}

// pairs runs a query that gives rows of strings and calls fn on each.
func (x *Index) pairs(q string, n int, fn func(v []string)) error {
	rs, err := x.db.QueryContext(context.Background(), q)
	if err != nil {
		return err
	}
	defer func() { _ = rs.Close() }()
	for rs.Next() {
		vals := make([]string, n)
		ptrs := make([]any, n)
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rs.Scan(ptrs...); err != nil {
			return err
		}
		fn(vals)
	}
	return rs.Err()
}

func (x *Index) fileProblems() ([]Problem, error) {
	var out []Problem
	add := func(id, code, msg string) { out = append(out, Problem{ID: id, Code: code, Message: msg}) }
	err := x.pairs(`SELECT id, parent FROM items WHERE parent <> '' AND parent NOT IN (SELECT id FROM items)`, 2,
		func(v []string) {
			add(v[0], CodeMissingParent, fmt.Sprintf("parent %s names no item; shown at the root", v[1]))
		})
	if err != nil {
		return nil, err
	}
	err = x.pairs(`SELECT src, type, dst FROM links WHERE dst NOT IN (SELECT id FROM items)`, 3,
		func(v []string) { add(v[0], CodeMissingLink, fmt.Sprintf("link %s %s names no item", v[1], v[2])) })
	if err != nil {
		return nil, err
	}
	err = x.pairs(`SELECT src, dst FROM refs WHERE dst NOT IN (SELECT id FROM items)`, 2,
		func(v []string) {
			add(v[0], CodeMissingRef, fmt.Sprintf("the body refers to %s, which is no item", v[1]))
		})
	if err != nil {
		return nil, err
	}
	err = x.pairs(`SELECT f.id, f.was FROM former f JOIN items i ON i.id = f.was ORDER BY f.id, f.was`, 2,
		func(v []string) {
			add(v[0], CodeFormerTaken, fmt.Sprintf("former ID %s is also the ID of another item", v[1]))
		})
	if err != nil {
		return nil, err
	}
	err = x.pairs(`SELECT id, '' FROM items WHERE
	  (char(10) || body) LIKE '%' || char(10) || '<<<<<<< %' OR (char(10) || body) LIKE '%' || char(10) || '>>>>>>> %'`, 2,
		func(v []string) { add(v[0], CodeMergeMarkers, "the body holds merge markers") })
	return out, err
}

// loopProblems finds the items that sit on a loop of parents.
func (x *Index) loopProblems() ([]Problem, error) {
	var out []Problem
	err := x.pairs(`WITH RECURSIVE
	  walk(start, cur) AS (
	    SELECT id, parent FROM items WHERE parent <> '' AND parent IN (SELECT id FROM items)
	    UNION
	    SELECT w.start, i.parent FROM walk w JOIN items i ON i.id = w.cur
	    WHERE i.parent <> '' AND i.parent IN (SELECT id FROM items))
	  SELECT DISTINCT start, '' FROM walk WHERE start = cur ORDER BY start`, 2,
		func(v []string) {
			out = append(out, Problem{ID: v[0], Code: CodeParentLoop, Message: "the item is its own ancestor"})
		})
	return out, err
}

type itemFacts struct {
	id, kind, title, status, priority, rank, path, parentKind string
	kdepth                                                    int
	hasParent                                                 bool
}

func (x *Index) itemProblems() ([]Problem, error) {
	rs, err := x.db.QueryContext(context.Background(), `SELECT i.id, i.kind, i.title, i.status, i.priority, i.rank, i.filepath,
	  COALESCE(p.kind, ''), COALESCE(l.kdepth, 0), p.id IS NOT NULL
	  FROM items i LEFT JOIN items p ON p.id = i.parent LEFT JOIN layout l ON l.id = i.id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rs.Close() }()
	var out []Problem
	for rs.Next() {
		var f itemFacts
		if err := rs.Scan(&f.id, &f.kind, &f.title, &f.status, &f.priority, &f.rank, &f.path, &f.parentKind, &f.kdepth, &f.hasParent); err != nil {
			return nil, err
		}
		out = append(out, x.checkItem(f)...)
	}
	if err := rs.Err(); err != nil {
		return nil, err
	}
	paths, err := x.pathProblems()
	return append(out, paths...), err
}

func (x *Index) checkItem(f itemFacts) []Problem {
	msgs := x.kindProblems(f)
	msgs = append(msgs, x.placeProblems(f)...)
	out := make([]Problem, 0, len(msgs))
	for _, m := range msgs {
		out = append(out, Problem{ID: f.id, Code: m.code, Message: m.msg, Preset: true})
	}
	return out
}

// kindProblems checks the fields of an item that its kind decides.
func (x *Index) kindProblems(f itemFacts) []codeMsg {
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

// placeProblems checks the priority of an item, and the place it sits at.
func (x *Index) placeProblems(f itemFacts) []codeMsg {
	var out []codeMsg
	if f.priority != "" && !x.p.ValidPriority(f.priority) {
		out = append(out, codeMsg{CodePriority, fmt.Sprintf("priority %q is not one of: %s", f.priority, strings.Join(x.p.Priorities, ", "))})
	}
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
func (x *Index) fieldProblems(kind preset.Kind, f itemFacts) []codeMsg {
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
	switch {
	case kind.Path && f.path == "":
		out = append(out, codeMsg{CodeMissingField, "path is required"})
	case !kind.Path && f.path != "":
		out = append(out, codeMsg{CodeBadField, fmt.Sprintf("kind %s takes no path", kind.Name)})
	}
	return out
}

// heldPath is an item that holds a path.
type heldPath struct{ id, path, kind string }

func (x *Index) heldPaths() ([]heldPath, error) {
	var items []heldPath
	err := x.pairs(`SELECT id, filepath, kind FROM items WHERE filepath <> '' ORDER BY id`, 3, func(v []string) {
		items = append(items, heldPath{v[0], v[1], v[2]})
	})
	return items, err
}

// presetPaths is every path at which a doc of the preset is written: next to the
// store, and in the folder of each module.
func (x *Index) presetPaths(items []heldPath) map[string]bool {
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

// pathProblems finds a path that two items hold, and a path that a doc of the preset would use.
func (x *Index) pathProblems() ([]Problem, error) {
	items, err := x.heldPaths()
	if err != nil {
		return nil, err
	}
	byPath := map[string][]string{}
	for _, h := range items {
		byPath[h.path] = append(byPath[h.path], h.id)
	}
	taken := x.presetPaths(items)
	var out []Problem
	for _, h := range items {
		if taken[h.path] {
			out = append(out, Problem{ID: h.id, Code: CodePathCollides, Preset: true,
				Message: fmt.Sprintf("path %s is where a doc of the preset is written", h.path)})
		}
		if ids := byPath[h.path]; len(ids) > 1 {
			out = append(out, Problem{ID: h.id, Code: CodePathTaken, Preset: true,
				Message: fmt.Sprintf("path %s is held by %s", h.path, strings.Join(ids, ", "))})
		}
	}
	return out, nil
}

func (x *Index) linkProblems() ([]Problem, error) {
	rs, err := x.db.QueryContext(context.Background(), `SELECT k.src, k.type, k.dst, s.kind, d.kind
	  FROM links k JOIN items s ON s.id = k.src LEFT JOIN items d ON d.id = k.dst`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rs.Close() }()
	var out []Problem
	for rs.Next() {
		var src, typ, dst, from string
		var to sql.NullString
		if err := rs.Scan(&src, &typ, &dst, &from, &to); err != nil {
			return nil, err
		}
		if rule := x.p.CheckLink(typ, from, to.String); rule != "" {
			out = append(out, Problem{ID: src, Code: CodeLink, Message: fmt.Sprintf("link %s %s: %s", typ, dst, rule), Preset: true})
		}
	}
	return out, rs.Err()
}
