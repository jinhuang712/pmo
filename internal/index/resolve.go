package index

import (
	"fmt"
	"slices"
	"strings"
)

// ResolveError says why an ID reference fits no single item.
type ResolveError struct {
	Ref       string
	Ambiguous bool
	// Title says that the reference is the title of each item in Close, and no ID.
	Title bool
	Close []Row // up to 3 items that are close, or every item with the title
	// Where and Then are set by a caller that knows more: where the reference stands, such as in a body, and what to
	// do about it. The message says them before and after the cause.
	Where, Then string
}

// Message says what is wrong, without the list of items that are close.
func (e *ResolveError) Message() string {
	msg := fmt.Sprintf("no item has the ID %q", e.Ref)
	switch {
	case e.Title:
		msg = fmt.Sprintf("%q is the title of %d items; name one by its ID", e.Ref, len(e.Close))
	case e.Ambiguous:
		msg = fmt.Sprintf("%q fits several items; give more of the ID", e.Ref)
	}
	if e.Where != "" {
		msg = e.Where + ": " + msg
	}
	if e.Then != "" {
		msg += "; " + e.Then
	}
	return msg
}

// Error lists the items that are close first and says the cause last, so that a reader of the last line has it.
func (e *ResolveError) Error() string {
	var b strings.Builder
	switch {
	case e.Title:
		fmt.Fprintf(&b, "titled %q:\n", e.Ref)
	case len(e.Close) > 0:
		fmt.Fprintf(&b, "close to %q:\n", e.Ref)
	}
	for _, r := range e.Close {
		if e.Title {
			fmt.Fprintf(&b, "  %s\n", candidate(r))
			continue
		}
		fmt.Fprintf(&b, "  %s  %s  %s\n", r.ID, r.NumberOrMark(), r.Title)
	}
	b.WriteString(e.Message())
	return b.String()
}

const maxClose = 3

// candidate names an item that has a title which several items have, by what tells them apart: its ID, number, kind,
// status and parent.
func candidate(r Row) string {
	parts := []string{r.ID, r.NumberOrMark(), r.Kind}
	if r.Status != "" {
		parts = append(parts, r.Status)
	}
	if r.Parent != "" {
		parts = append(parts, "under "+r.Parent)
	}
	return strings.Join(parts, "  ")
}

// Titled returns the items whose title is title, as a person types it: case and the spaces around it do not count.
func (x *Index) Titled(title string) []Row {
	title = strings.TrimSpace(title)
	var out []Row
	for _, r := range x.rows {
		if strings.EqualFold(strings.TrimSpace(r.Title), title) {
			out = append(out, x.out(r))
		}
	}
	return out
}

// Was returns the former IDs of an item.
func (x *Index) Was(id string) ([]string, error) { return slices.Clone(x.was[id]), nil }

// Holder says which item has an ID: as its ID, or as a former ID.
type Holder struct {
	Row    Row
	Former bool
}

// Holders returns the items that have id as their ID or as a former ID.
func (x *Index) Holders(id string) ([]Holder, error) {
	var out []Holder
	if r, ok, _ := x.Get(id); ok {
		out = append(out, Holder{Row: r})
	}
	for _, r := range x.rowsOf(x.heldBy[id]) {
		out = append(out, Holder{Row: r, Former: true})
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
	all, err := x.List(Filter{})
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
	var rows []Row
	for _, r := range x.rows {
		if strings.HasPrefix(r.ID, ref) {
			rows = append(rows, x.out(r))
		}
	}
	switch {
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
func (x *Index) Bodies() (map[string]string, error) {
	if err := x.ensureBodies(); err != nil {
		return nil, err
	}
	x.allOnce.Do(func() {
		x.bodies = x.raw
		if x.rewrite != nil {
			x.bodies = make(map[string]string, len(x.raw))
			for id, body := range x.raw {
				x.bodies[id] = x.current(body)
			}
		}
	})
	return x.bodies, nil
}

// LinkRow is one link of the store, with its ordering step, pass result or navigation trigger.
type LinkRow struct {
	Src, Type, Dst, Step, Result, Trigger string
	Unconfirmed                           bool
}

// Links returns every link of the store.
func (x *Index) Links() ([]LinkRow, error) { return slices.Clone(x.links), nil }
