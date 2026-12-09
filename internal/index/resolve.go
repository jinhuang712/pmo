package index

import (
	"context"
	"fmt"
	"strings"
)

// ResolveError says why an ID reference fits no single item.
type ResolveError struct {
	Ref       string
	Ambiguous bool
	Close     []Row // up to 3 items that are close
}

func (e *ResolveError) Error() string {
	var b strings.Builder
	if e.Ambiguous {
		fmt.Fprintf(&b, "%q fits several items; give more of the ID", e.Ref)
	} else {
		fmt.Fprintf(&b, "no item has the ID %q", e.Ref)
	}
	if len(e.Close) > 0 {
		b.WriteString("; close:")
	}
	for _, r := range e.Close {
		fmt.Fprintf(&b, "\n  %s  %s  %s", r.ID, r.NumberOrMark(), r.Title)
	}
	return b.String()
}

const maxClose = 3

// Was returns the former IDs of an item.
func (x *Index) Was(id string) ([]string, error) {
	rs, err := x.db.QueryContext(context.Background(), `SELECT was FROM former WHERE id = ? ORDER BY was`, id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rs.Close() }()
	var out []string
	for rs.Next() {
		var w string
		if err := rs.Scan(&w); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rs.Err()
}

// Holder says which item has an ID: as its ID, or as a former ID.
type Holder struct {
	Row    Row
	Former bool
}

// Holders returns the items that have id as their ID or as a former ID.
func (x *Index) Holders(id string) ([]Holder, error) {
	var out []Holder
	for _, q := range []struct {
		sql    string
		former bool
	}{
		{`SELECT ` + rowCols + rowFrom + ` WHERE i.id = ?`, false},
		{`SELECT ` + rowCols + rowFrom + ` WHERE i.id IN (SELECT id FROM former WHERE was = ?)` + treeOrder, true},
	} {
		rows, err := x.query(q.sql, id)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			out = append(out, Holder{Row: r, Former: q.former})
		}
	}
	return out, nil
}

// Resolve turns a reference into the ID of the one item it means: a full ID, a
// former ID, or the start of an ID that fits one item only. An exact ID always
// wins over a former ID, and a former ID over a start.
func (x *Index) Resolve(ref string) (string, error) {
	ref = strings.ToLower(strings.TrimSpace(ref))
	if ref != "" {
		if id, err, done := x.resolveExact(ref); done {
			return id, err
		}
		if id, err, done := x.resolveStart(ref); done {
			return id, err
		}
	}
	all, err := x.query(`SELECT ` + rowCols + rowFrom + treeOrder)
	if err != nil {
		return "", err
	}
	return "", &ResolveError{Ref: ref, Close: closest(ref, all)}
}

// resolveExact looks for the ID, then for a former ID. done is false when there is neither.
func (x *Index) resolveExact(ref string) (id string, err error, done bool) {
	held, err := x.Holders(ref)
	switch {
	case err != nil:
		return "", err, true
	case len(held) > 0 && !held[0].Former, len(held) == 1:
		return held[0].Row.ID, nil, true
	case len(held) > 1:
		return "", ambiguous(ref, held), true
	}
	return "", nil, false
}

// resolveStart looks for the one ID that starts with ref.
func (x *Index) resolveStart(ref string) (id string, err error, done bool) {
	rows, err := x.query(`SELECT `+rowCols+rowFrom+` WHERE substr(i.id, 1, ?) = ?`+treeOrder, len(ref), ref)
	switch {
	case err != nil:
		return "", err, true
	case len(rows) == 1:
		return rows[0].ID, nil, true
	case len(rows) > 1:
		return "", &ResolveError{Ref: ref, Ambiguous: true, Close: rows[:min(len(rows), maxClose)]}, true
	}
	return "", nil, false
}

func ambiguous(ref string, held []Holder) error {
	var rows []Row
	for _, h := range held[:min(len(held), maxClose)] {
		rows = append(rows, h.Row)
	}
	return &ResolveError{Ref: ref, Ambiguous: true, Close: rows}
}

// Bodies returns the body of every item that has one, by ID. The map is the index's own, and is not to be changed.
func (x *Index) Bodies() (map[string]string, error) { return x.bodies, nil }

// LinkRow is one link of the store. Step is the place of Dst in the work of Src, when Src delivers it.
type LinkRow struct{ Src, Type, Dst, Step string }

// Links returns every link of the store.
func (x *Index) Links() ([]LinkRow, error) {
	rs, err := x.db.QueryContext(context.Background(), `SELECT src, type, dst, step FROM links ORDER BY src, type, dst`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rs.Close() }()
	var out []LinkRow
	for rs.Next() {
		var l LinkRow
		if err := rs.Scan(&l.Src, &l.Type, &l.Dst, &l.Step); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rs.Err()
}
