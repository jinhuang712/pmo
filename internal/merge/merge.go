// Package merge merges two versions of a store against their common ancestor,
// item by item and field by field, as specs/FORMAT.md says.
package merge

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/store"
)

// Conflict is a change that could not be merged. The result holds ours for it,
// or, for a body, the merge markers.
//
// For a field, Base, Ours and Theirs are its values. For Field "item" they are the text of the whole item on each
// side, and empty where the side has no such item. For Field "body" the places that conflict are in Hunks.
type Conflict struct {
	ID     string `json:"id"`
	Title  string `json:"title"` // the title of the item in the result
	Field  string `json:"field"` // a field name, "body", or "item"
	Base   string `json:"base"`
	Ours   string `json:"ours"`
	Theirs string `json:"theirs"`
	Note   string `json:"note,omitempty"` // for Field "item": what happened
	Hunks  []Hunk `json:"hunks,omitempty"`
}

// String is the line pmo prints on stderr.
func (c Conflict) String() string {
	if c.Note != "" {
		return fmt.Sprintf("conflict %s %s: %s", c.ID, c.Field, c.Note)
	}
	return fmt.Sprintf("conflict %s %s: ours %s, theirs %s", c.ID, c.Field, quote(c.Ours), quote(c.Theirs))
}

func quote(v string) string {
	if v == "" {
		return "(none)"
	}
	return fmt.Sprintf("%q", v)
}

// Merge merges three versions of a file. The base may be empty. The result is
// in canonical form. When there are conflicts the result is still complete.
func Merge(base, ours, theirs []byte) ([]byte, []Conflict, error) {
	b, err := store.ParseBase(base)
	if err != nil {
		return nil, nil, fmt.Errorf("common ancestor: %w", err)
	}
	o, err := store.Parse(ours)
	if err != nil {
		return nil, nil, fmt.Errorf("our version: %w", err)
	}
	t, err := store.Parse(theirs)
	if err != nil {
		return nil, nil, fmt.Errorf("their version: %w", err)
	}
	m, conflicts, err := Models(b, o, t)
	if err != nil {
		return nil, nil, err
	}
	out, err := m.File()
	if err != nil {
		return nil, nil, err
	}
	return out, conflicts, nil
}

// Models merges three models. When they are not all of the same version of the format, the result is of the newest.
// When one of them is packed, the result is packed too, on the file of ours when ours is packed, and of theirs
// otherwise, so that the bytes of a base stay.
func Models(base, ours, theirs *store.Model) (*store.Model, []Conflict, error) {
	all := lifted(base, ours, theirs)
	base, ours, theirs, conflicts := alignRenames(all[0], all[1], all[2])
	out := ours.Empty()
	settings, cs := mergeSettings(base.Settings, ours.Settings, theirs.Settings)
	out.Settings, conflicts = settings, append(conflicts, cs...)
	ids := map[string]bool{}
	for _, m := range []*store.Model{base, ours, theirs} {
		for id := range m.Items {
			ids[id] = true
		}
	}
	for _, id := range slices.Sorted(maps.Keys(ids)) {
		it, cs, err := mergeItem(id, base.Items[id], ours.Items[id], theirs.Items[id], out.Version)
		if err != nil {
			return nil, nil, err
		}
		if it != nil {
			out.Put(it)
		}
		conflicts = append(conflicts, cs...)
	}
	conflicts = append(conflicts, mergeAcceptanceConflicts(base, ours, theirs, out)...)
	packedLike(out, ours, theirs, base)
	for i, c := range conflicts {
		if it := out.Items[c.ID]; it != nil {
			conflicts[i].Title = it.Title
		}
	}
	return out, conflicts, nil
}

// text is the text of one item without the head of the file, as a person reads it in a conflict.
func text(it *store.Item, version int) string {
	return strings.TrimSpace(store.ItemText(it, version))
}

func mergeItem(id string, b, o, t *store.Item, version int) (*store.Item, []Conflict, error) {
	switch {
	case o == nil && t == nil:
		return nil, nil, nil
	case b == nil:
		return mergeAdded(id, o, t, version)
	case o == nil:
		return mergeRemoved(id, b, t, "ours", version)
	case t == nil:
		return mergeRemoved(id, b, o, "theirs", version)
	}
	return mergeBoth(id, b, o, t)
}

// mergeAdded handles an item that is not in the common ancestor.
func mergeAdded(id string, o, t *store.Item, version int) (*store.Item, []Conflict, error) {
	switch {
	case o == nil:
		return t, nil, nil
	case t == nil:
		return o, nil, nil
	case store.ItemText(o, version) == store.ItemText(t, version):
		return o, nil, nil
	}
	note := fmt.Sprintf("added on both sides with different content (ours %q, theirs %q); ours is kept and nothing of theirs is merged; "+
		"one side renames its item and the merge is run again", o.Title, t.Title)
	c := Conflict{ID: id, Field: "item", Ours: text(o, version), Theirs: text(t, version), Note: note}
	return o, []Conflict{c}, nil
}

// mergeRemoved handles an item that one side removed; other is the version on the side that kept it.
func mergeRemoved(id string, b, other *store.Item, remover string, version int) (*store.Item, []Conflict, error) {
	if store.ItemText(b, version) == store.ItemText(other, version) {
		return nil, nil, nil
	}
	c := Conflict{ID: id, Field: "item", Base: text(b, version)}
	if remover == "ours" {
		c.Theirs = text(other, version)
		c.Note = "removed on ours, changed on theirs; the changed item is kept"
	} else {
		c.Ours = text(other, version)
		c.Note = "removed on theirs, changed on ours; the changed item is kept"
	}
	return other, []Conflict{c}, nil
}

type scalar struct {
	name string
	ref  func(*store.Item) *string
}

var scalars = []scalar{
	{"kind", func(i *store.Item) *string { return &i.Kind }},
	{"title", func(i *store.Item) *string { return &i.Title }},
	{"summary", func(i *store.Item) *string { return &i.Summary }},
	{"status", func(i *store.Item) *string { return &i.Status }},
	{"from", func(i *store.Item) *string { return &i.From }},
	{"proof", func(i *store.Item) *string { return &i.Proof }},
	{"note", func(i *store.Item) *string { return &i.Note }},
	{"priority", func(i *store.Item) *string { return &i.Priority }},
	{"class", func(i *store.Item) *string { return &i.Class }},
	{"effort", func(i *store.Item) *string { return &i.Effort }},
	{"target", func(i *store.Item) *string { return &i.Target }},
	{"value", func(i *store.Item) *string { return &i.Value }},
	{"result", func(i *store.Item) *string { return &i.Result }},
	{"parent", func(i *store.Item) *string { return &i.Parent }},
	{"rank", func(i *store.Item) *string { return &i.Rank }},
	{"step", func(i *store.Item) *string { return &i.Step }},
	{"path", func(i *store.Item) *string { return &i.Path }},
}

func mergeBoth(id string, b, o, t *store.Item) (*store.Item, []Conflict, error) {
	out := &store.Item{ID: id}
	var conflicts []Conflict
	for _, f := range scalars {
		v, c := three(*f.ref(b), *f.ref(o), *f.ref(t))
		*f.ref(out) = v
		if c {
			conflicts = append(conflicts, Conflict{ID: id, Field: f.name, Base: *f.ref(b), Ours: *f.ref(o), Theirs: *f.ref(t)})
		}
	}
	extra, cs := mergeExtra(id, b.Extra, o.Extra, t.Extra)
	out.Extra = extra
	out.Links = mergeSet(b.Links, o.Links, t.Links)
	cs = append(cs, mergeLinkValues(id, b, o, t, out)...)
	out.Was = mergeSet(b.Was, o.Was, t.Was)
	out.Tags = mergeSet(b.Tags, o.Tags, t.Tags)
	out.Scopes = mergeSet(b.Scopes, o.Scopes, t.Scopes)
	out.On = mergeSet(b.On, o.On, t.On)
	out.Files = mergeSet(b.Files, o.Files, t.Files)
	cs = append(cs, mergeFileRoles(id, b, o, t, out)...)
	body, bodyConflict, err := mergeBody(b.Body, o.Body, t.Body)
	if err != nil {
		return nil, nil, fmt.Errorf("item %s: %w", id, err)
	}
	out.Body = body
	if bodyConflict {
		hunks, err := Hunks(b.Body, o.Body, t.Body)
		if err != nil {
			return nil, nil, fmt.Errorf("item %s: %w", id, err)
		}
		cs = append(cs, Conflict{ID: id, Field: "body", Note: "both sides changed the same lines; merge markers are in the body", Hunks: hunks})
	}
	return out, append(conflicts, cs...), nil
}

// three merges one value: a change on one side wins, the same change on both is that change,
// and different changes are a conflict that keeps ours.
func three[T comparable](b, o, t T) (T, bool) {
	switch {
	case o == t:
		return o, false
	case o == b:
		return t, false
	case t == b:
		return o, false
	}
	return o, true
}

// mergeExtra merges the unknown keys, each key as one field that may hold several values.
func mergeExtra(id string, b, o, t []store.KV) ([]store.KV, []Conflict) {
	keys := map[string]bool{}
	for _, list := range [][]store.KV{b, o, t} {
		for _, kv := range list {
			keys[kv.Key] = true
		}
	}
	var out []store.KV
	var conflicts []Conflict
	for _, key := range slices.Sorted(maps.Keys(keys)) {
		bv, ov, tv := values(b, key), values(o, key), values(t, key)
		v, c := three(bv, ov, tv)
		if c {
			conflicts = append(conflicts, Conflict{ID: id, Field: key, Base: bv, Ours: ov, Theirs: tv})
		}
		for val := range strings.SplitSeq(v, "\n") {
			if val != "" {
				out = append(out, store.KV{Key: key, Value: val})
			}
		}
	}
	return out, conflicts
}

// values joins the sorted values of one key, so lists compare as plain strings.
func values(list []store.KV, key string) string {
	var vs []string
	for _, kv := range list {
		if kv.Key == key {
			vs = append(vs, kv.Value)
		}
	}
	slices.Sort(vs)
	return strings.Join(vs, "\n")
}

// mergeSet applies every addition and removal from either side, for links, former IDs, tags and files.
func mergeSet[T comparable](b, o, t []T) []T {
	var out []T
	for _, l := range slices.Concat(b, o, t) {
		if slices.Contains(out, l) {
			continue
		}
		inB, inO, inT := slices.Contains(b, l), slices.Contains(o, l), slices.Contains(t, l)
		if (inB && inO && inT) || (!inB && (inO || inT)) {
			out = append(out, l)
		}
	}
	return out
}
