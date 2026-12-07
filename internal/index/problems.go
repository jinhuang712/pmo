package index

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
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
	id, kind, title, status, priority, rank, parentKind string
	depth                                               int
	hasParent                                           bool
}

func (x *Index) itemProblems() ([]Problem, error) {
	rs, err := x.db.QueryContext(context.Background(), `SELECT i.id, i.kind, i.title, i.status, i.priority, i.rank,
	  COALESCE(p.kind, ''), COALESCE(l.depth, 0), p.id IS NOT NULL
	  FROM items i LEFT JOIN items p ON p.id = i.parent LEFT JOIN layout l ON l.id = i.id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rs.Close() }()
	var out []Problem
	for rs.Next() {
		var f itemFacts
		if err := rs.Scan(&f.id, &f.kind, &f.title, &f.status, &f.priority, &f.rank, &f.parentKind, &f.depth, &f.hasParent); err != nil {
			return nil, err
		}
		out = append(out, x.checkItem(f)...)
	}
	return out, rs.Err()
}

func (x *Index) checkItem(f itemFacts) []Problem {
	var out []Problem
	add := func(code, msg string) { out = append(out, Problem{ID: f.id, Code: code, Message: msg, Preset: true}) }
	for name, v := range map[string]string{"kind": f.kind, "title": f.title, "status": f.status, "rank": f.rank} {
		if v == "" {
			add(CodeMissingField, name+" is required")
		}
	}
	if _, ok := x.p.Kind(f.kind); !ok && f.kind != "" {
		add(CodeUnknownKind, fmt.Sprintf("kind %q is not one of: %s", f.kind, strings.Join(x.p.KindNames(), ", ")))
	}
	if _, ok := x.p.Status(f.status); !ok && f.status != "" {
		add(CodeStatus, fmt.Sprintf("status %q is not one of: %s", f.status, strings.Join(x.p.StatusNames(), ", ")))
	}
	if f.priority != "" && !x.p.ValidPriority(f.priority) {
		add(CodePriority, fmt.Sprintf("priority %q is not one of: %s", f.priority, strings.Join(x.p.Priorities, ", ")))
	}
	parentKind := ""
	if f.hasParent {
		parentKind = f.parentKind
	}
	if rule := x.p.CheckSit(f.kind, parentKind, f.depth); rule != "" {
		add(CodeSit, rule)
	}
	return out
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
