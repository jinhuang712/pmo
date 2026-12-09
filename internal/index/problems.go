package index

import (
	"context"
	"database/sql"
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
	for _, f := range []func() ([]Problem, error){x.fileProblems, x.loopProblems, x.itemProblems, x.oneProblems, x.linkProblems, x.settingProblems} {
		ps, err := f()
		if err != nil {
			return nil, err
		}
		out = append(out, ps...)
	}
	slices.SortFunc(out, func(a, b Problem) int { return strings.Compare(a.Key(), b.Key()) })
	return out, nil
}

// checker finds the problems of an index. It is a type of its own so that the index
// stays the loading and the reading, and the rules that make a problem stand apart.
type checker struct{ *Index }

// pairs runs a query that gives rows of strings and calls fn on each.
func (x checker) pairs(q string, n int, fn func(v []string)) error {
	return x.pairsArgs(q, n, nil, fn)
}

// pairsArgs is pairs with arguments for the query.
func (x checker) pairsArgs(q string, n int, args []any, fn func(v []string)) error {
	db, err := x.sqlDB()
	if err != nil {
		return err
	}
	rs, err := db.QueryContext(context.Background(), q, args...)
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

func (x checker) fileProblems() ([]Problem, error) {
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
	for id, body := range x.raw {
		if hasMergeMarkers(body) {
			add(id, CodeMergeMarkers, "the body holds merge markers")
		}
	}
	return out, err
}

// settingProblems finds the settings that ask for what the preset does not have. Such a setting does nothing, and a
// merge or a text that was put back can bring one in. It is told under the ID of the settings, which is no item.
func (x checker) settingProblems() ([]Problem, error) {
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
	return out, nil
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
func (x checker) loopProblems() ([]Problem, error) {
	db, err := x.sqlDB()
	if err != nil {
		return nil, err
	}
	var unreached int
	err = db.QueryRowContext(context.Background(), `SELECT count(*) FROM items i WHERE NOT EXISTS (SELECT 1 FROM layout l WHERE l.id = i.id)`).Scan(&unreached)
	if err != nil || unreached == 0 {
		return nil, err // every item is reached from the root, so none is on a loop
	}
	var out []Problem
	err = x.pairs(`WITH RECURSIVE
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
	id, kind, title, status, from, proof, priority, class, effort, target, value, result, rank, path, parentKind string
	kdepth                                                                                                       int
	hasParent                                                                                                    bool
}

func (x checker) itemProblems() ([]Problem, error) {
	db, err := x.sqlDB()
	if err != nil {
		return nil, err
	}
	rs, err := db.QueryContext(context.Background(), `SELECT i.id, i.kind, i.title, i.status, i.stage, i.proof, i.priority, i.class, i.effort, i.target, i.value, i.result, i.rank, i.filepath,
	  COALESCE(p.kind, ''), COALESCE(l.kdepth, 0), p.id IS NOT NULL
	  FROM items i LEFT JOIN items p ON p.id = i.parent LEFT JOIN layout l ON l.id = i.id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rs.Close() }()
	var out []Problem
	for rs.Next() {
		var f itemFacts
		if err := rs.Scan(&f.id, &f.kind, &f.title, &f.status, &f.from, &f.proof, &f.priority, &f.class, &f.effort, &f.target, &f.value, &f.result, &f.rank, &f.path, &f.parentKind, &f.kdepth, &f.hasParent); err != nil {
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
	switch {
	case kind.Path && f.path == "":
		out = append(out, codeMsg{CodeMissingField, "path is required"})
	case !kind.Path && f.path != "":
		out = append(out, codeMsg{CodeBadField, fmt.Sprintf("kind %s takes no path", kind.Name)})
	}
	return out
}

func (x checker) linkProblems() ([]Problem, error) {
	db, err := x.sqlDB()
	if err != nil {
		return nil, err
	}
	rs, err := db.QueryContext(context.Background(), `SELECT k.src, k.type, k.dst, s.kind, d.kind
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
