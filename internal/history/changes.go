package history

import (
	"slices"

	"github.com/jinhuang712/pmo/internal/store"
)

// The fields of a Change. Field says what changed, and From and To the values before and after; an empty value is
// none. A summary or a body has no values in a change, since it can be long.
const (
	FieldItem       = "item"        // the item was added (To is its ID) or removed (From is its ID)
	FieldID         = "id"          // the item was renamed
	FieldParent     = "parent"      // the item moved under another, or to the top
	FieldTag        = "tag"         // a tag was added (To) or taken off (From)
	FieldScope      = "scope"       // a scope was added (To) or taken off (From)
	FieldOn         = "on"          // a standing taskset gained (To) or lost (From) a kind
	FieldLink       = "link"        // a link was added (To) or removed (From), as "<type> <other-id>"
	FieldMerge      = "merge"       // several earlier items and their assignments became one
	FieldLinkResult = "link-result" // a result on one link, distinct from a result on the item
	FieldPlan       = "plan"        // a checkpoint came to deliver the item (To) or no longer does (From)
)

// Change is one change of one item between two versions of the store.
type Change struct {
	ID    string // the item, by its ID in the later version, or in the earlier one when it was removed
	Field string
	From  string
	To    string
	Link  string // "<type> <other-id>" for a change of a link result
}

// Words says the change in the words of `pmo history` and `pmo diff`.
func (c Change) Words() string {
	switch c.Field {
	case FieldItem:
		if c.To != "" {
			return "added"
		}
		return "removed"
	case FieldMerge:
		return "merged " + c.From + " into " + c.To
	case FieldLinkResult:
		return c.Link + " result " + orDash(c.From) + " → " + orDash(c.To)
	case FieldID:
		return "renamed from " + c.From
	case FieldParent:
		if c.To == "" {
			return "moved to the top"
		}
		return "moved under " + c.To
	case "summary", "body":
		return c.Field + " changed"
	case "proof", "note":
		if c.To == "" {
			return c.Field + " cleared"
		}
		return c.Field + " set"
	case "title":
		return "title " + quoted(c.From) + " → " + quoted(c.To)
	}
	return c.listWords()
}

// listWords says a change of a list, or of a plain field.
func (c Change) listWords() string {
	added := c.To != ""
	switch c.Field {
	case FieldTag, FieldLink, FieldScope, FieldOn:
		if added {
			return c.Field + " + " + c.To
		}
		return c.Field + " − " + c.From
	case FieldPlan:
		if added {
			return "planned in " + c.To
		}
		return "taken out of " + c.From
	}
	return c.Field + " " + orDash(c.From) + " → " + orDash(c.To)
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func quoted(s string) string {
	if s == "" {
		return "-"
	}
	return `"` + s + `"`
}

// side is one version of the store, with the checkpoints that deliver each item.
type side struct {
	m         *store.Model
	delivered map[string][]string // the items that deliver each item by the delivery link, by ID
}

func newSide(m *store.Model, delivery string) *side {
	s := &side{m: m, delivered: map[string][]string{}}
	for _, it := range m.Items {
		for _, l := range it.Links {
			if l.Type == delivery {
				s.delivered[l.Target] = append(s.delivered[l.Target], it.ID)
			}
		}
	}
	return s
}

// Pair is two versions of the store, the one before and the one after, to compare item by item.
type Pair struct {
	a, b     *side
	delivery string
	renamed  map[string]string // the later ID for each earlier ID that was renamed or merged
}

// NewPair readies the comparison of the store a with the store b. delivery is the link type by which a checkpoint
// delivers an item: a change of it is said from the side of the item that is delivered.
func NewPair(a, b *store.Model, delivery string) *Pair {
	return pairOf(newSide(a, delivery), newSide(b, delivery), delivery)
}

func pairOf(a, b *side, delivery string) *Pair {
	p := &Pair{a: a, b: b, delivery: delivery, renamed: map[string]string{}}
	for id, it := range b.m.Items {
		for _, w := range it.Was {
			if a.m.Items[w] != nil && b.m.Items[w] == nil {
				p.renamed[w] = id
			}
		}
	}
	return p
}

// newID is the ID that an item of the version before has in the version after.
func (p *Pair) newID(id string) string {
	if n, ok := p.renamed[id]; ok {
		return n
	}
	return id
}

// Removed reports whether an item of the version before is gone from the version after, and was not renamed or merged.
func (p *Pair) Removed(id string) bool {
	_, renamed := p.renamed[id]
	return p.a.m.Items[id] != nil && p.b.m.Items[id] == nil && !renamed
}

// Item gives the changes of one item: id names it in the version after, or in the version before when it was removed.
func (p *Pair) Item(id string) []Change {
	if p.Removed(id) {
		return []Change{{ID: id, Field: FieldItem, From: id}}
	}
	it := p.b.m.Items[id]
	if it == nil {
		return nil
	}
	origins := p.origins(it)
	if len(origins) > 1 {
		out := []Change{p.merge(origins, id)}
		// If the final ID is new too, the snapshots cannot tell which item survived.
		if old := p.a.m.Items[id]; old != nil {
			out = append(out, p.fields(old, it)...)
		}
		return out
	}
	if len(origins) == 0 {
		return []Change{{ID: id, Field: FieldItem, To: id}}
	}
	oldID := origins[0]
	old := p.a.m.Items[oldID]
	var out []Change
	if oldID != id {
		out = append(out, Change{ID: id, Field: FieldID, From: oldID, To: id})
	}
	if old != it {
		out = append(out, p.fields(old, it)...)
	}
	return append(out, p.plans(oldID, id)...)
}

// withBirth gives the changes of one item, as Item does, and for an item that the version after brought in, the
// links it came with and the checkpoints that came to deliver it, after its being added. A link made in the same
// commit as its item is so in the history of the item, as a link made later is.
func (p *Pair) withBirth(id string) []Change {
	out := p.Item(id)
	if len(out) != 1 || out[0].Field != FieldItem || out[0].To == "" {
		return out
	}
	out = append(out, p.linkChanges(&store.Item{}, p.b.m.Items[id])...)
	return append(out, setChanges(id, FieldPlan, nil, p.b.delivered[id])...)
}

// fields gives the changes of the fields, tags and links of an item, in a fixed order.
func (p *Pair) fields(a, b *store.Item) []Change {
	var out []Change
	add := func(field, from, to string) {
		if from != to {
			out = append(out, Change{ID: b.ID, Field: field, From: from, To: to})
		}
	}
	add("kind", a.Kind, b.Kind)
	add("status", a.Status, b.Status)
	add("title", a.Title, b.Title)
	if a.Summary != b.Summary {
		out = append(out, Change{ID: b.ID, Field: "summary"})
	}
	if a.Body != b.Body {
		out = append(out, Change{ID: b.ID, Field: "body"})
	}
	add(FieldParent, p.newID(a.Parent), b.Parent)
	add("priority", a.Priority, b.Priority)
	add("class", a.Class, b.Class)
	add("effort", a.Effort, b.Effort)
	add("target", a.Target, b.Target)
	add("value", a.Value, b.Value)
	add("result", a.Result, b.Result)
	add("proof", a.Proof, b.Proof)
	add("note", a.Note, b.Note)
	out = append(out, setChanges(b.ID, FieldTag, a.Tags, b.Tags)...)
	out = append(out, setChanges(b.ID, FieldScope, a.Scopes, b.Scopes)...)
	out = append(out, setChanges(b.ID, FieldOn, a.On, b.On)...)
	return append(out, p.linkChanges(a, b)...)
}

// plans gives the checkpoints that came to deliver an item and those that no longer do.
func (p *Pair) plans(oldID, id string) []Change {
	before := make([]string, 0, len(p.a.delivered[oldID]))
	for _, cp := range p.a.delivered[oldID] {
		before = append(before, p.newID(cp))
	}
	return setChanges(id, FieldPlan, before, p.b.delivered[id])
}

// setChanges gives what was taken out of a list and then what was put in, each in sorted order.
func setChanges(id, field string, a, b []string) []Change {
	var out []Change
	for _, v := range sorted(a) {
		if !slices.Contains(b, v) {
			out = append(out, Change{ID: id, Field: field, From: v})
		}
	}
	for _, v := range sorted(b) {
		if !slices.Contains(a, v) {
			out = append(out, Change{ID: id, Field: field, To: v})
		}
	}
	return out
}

func sorted(s []string) []string {
	s = slices.Clone(s)
	slices.Sort(s)
	return slices.Compact(s)
}
