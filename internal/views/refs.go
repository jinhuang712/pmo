package views

import "strings"

// Refs is how a text shows the internal references of items: their IDs and their numbers in the tree. A writer
// passes every reference it would print through it, so that it counts the ones it shows, and with Hidden it shows
// none. A command then knows from what it printed whether its output holds a reference, which an agent could pass
// on to a person. A nil Refs shows every reference and counts none.
type Refs struct {
	Hidden bool
	shown  int
}

// ID gives a reference to print, or "" when references are hidden. It counts the ones it gives.
func (r *Refs) ID(ref string) string {
	if r == nil {
		return ref
	}
	if r.Hidden || ref == "" {
		return ""
	}
	r.shown++
	return ref
}

// Mark counts a reference that the output shows in a form that does not go through ID, such as a JSON value.
func (r *Refs) Mark() {
	if r != nil && !r.Hidden {
		r.shown++
	}
}

// Shown reports whether the output showed a reference.
func (r *Refs) Shown() bool { return r != nil && r.shown > 0 }

// Hides reports whether references are hidden.
func (r *Refs) Hides() bool { return r != nil && r.Hidden }

// Cols joins the columns of a line with two spaces, and leaves out the empty ones, such as a hidden reference.
func Cols(cols ...string) string {
	kept := make([]string, 0, len(cols))
	for _, c := range cols {
		if c != "" {
			kept = append(kept, c)
		}
	}
	return strings.Join(kept, "  ")
}

// Bracket gives " [ref]" after a title, or "" when the reference is hidden.
func (r *Refs) Bracket(ref string) string {
	if s := r.ID(ref); s != "" {
		return " [" + s + "]"
	}
	return ""
}

// List gives references joined with commas, or, when they are hidden, how many items they name.
func (r *Refs) List(refs []string) string {
	if r.Hides() {
		return plural(len(refs), "item", "items")
	}
	for range refs {
		r.Mark()
	}
	return strings.Join(refs, ", ")
}
