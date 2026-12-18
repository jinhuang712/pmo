package engine

import (
	"slices"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/store"
)

// Tag adds tags to an item, and Untag removes them. A tag it has, or lacks, changes nothing. The tags must be
// clean, as CleanTags gives them. The result of each is a Tagged. A tag that no item had before is named in
// Applied.NewTags when the project has tags close to it.
type Tag struct {
	Ref  string
	Tags []string
}

// Untag removes tags from an item, or clears all of them when All is set.
type Untag struct {
	Ref  string
	Tags []string
	All  bool
}

// DropTag removes Tags from every item in the store that holds at least one of them.
type DropTag struct {
	Tags []string
}

// RenameTag renames or merges one or more tags into To across every item in the store.
type RenameTag struct {
	From []string
	To   string
}

// Tagged is an item and the tags it has now, in order.
type Tagged struct {
	ID   string   `json:"id"`
	Tags []string `json:"tags"`
}

// DroppedTags lists the items changed by DropTag, in ID order.
type DroppedTags struct {
	Items []Tagged `json:"items"`
}

// RenamedTags lists the items changed by RenameTag, in ID order.
type RenamedTags struct {
	From  []string `json:"from"`
	Items []Tagged `json:"items"`
	To    string   `json:"to"`
}

// tagOp is what to do with tags.
type tagOp int

const (
	tagAdd tagOp = iota
	tagRemove
)

func (t Tag) guarded() bool       { return true }
func (t Untag) guarded() bool     { return true }
func (d DropTag) guarded() bool   { return true }
func (r RenameTag) guarded() bool { return true }

func (t Tag) apply(s *session, m *store.Model, x *index.Index) (outcome, error) {
	return s.tags(m, x, t.Ref, t.Tags, tagAdd)
}

func (t Untag) apply(s *session, m *store.Model, x *index.Index) (outcome, error) {
	if t.All {
		return s.clearTags(m, x, t.Ref)
	}
	return s.tags(m, x, t.Ref, t.Tags, tagRemove)
}

func (d DropTag) apply(_ *session, m *store.Model, _ *index.Index) (outcome, error) {
	if len(d.Tags) == 0 {
		return nil, fail("drop tag requires at least one tag")
	}
	var changed []string
	for _, id := range m.IDs() {
		it := m.Items[id]
		if !hasAnyTag(it.Tags, d.Tags) {
			continue
		}
		changeTags(it, d.Tags, tagRemove)
		changed = append(changed, id)
	}
	return func(after *index.Index) (any, error) {
		items, err := taggedList(after, changed)
		if err != nil {
			return nil, err
		}
		return DroppedTags{Items: items}, nil
	}, nil
}

func (r RenameTag) apply(_ *session, m *store.Model, _ *index.Index) (outcome, error) {
	if len(r.From) == 0 || r.To == "" {
		return nil, fail("rename tag requires at least one source tag and a target tag")
	}
	from, err := CleanTags(r.From)
	if err != nil {
		return nil, err
	}
	tos, err := CleanTags([]string{r.To})
	if err != nil {
		return nil, err
	}
	to := tos[0]
	remove := slices.DeleteFunc(slices.Clone(from), func(t string) bool { return t == to })
	changed := applyTagRename(m, remove, to)
	return func(after *index.Index) (any, error) {
		items, err := taggedList(after, changed)
		if err != nil {
			return nil, err
		}
		return RenamedTags{From: from, To: to, Items: items}, nil
	}, nil
}

func applyTagRename(m *store.Model, remove []string, to string) []string {
	if len(remove) == 0 {
		return nil
	}
	var changed []string
	for _, id := range m.IDs() {
		it := m.Items[id]
		if !hasAnyTag(it.Tags, remove) {
			continue
		}
		changeTags(it, remove, tagRemove)
		changeTags(it, []string{to}, tagAdd)
		changed = append(changed, id)
	}
	return changed
}

func taggedList(after *index.Index, ids []string) ([]Tagged, error) {
	items := make([]Tagged, 0, len(ids))
	for _, id := range ids {
		r, err := rowOf(after, id)
		if err != nil {
			return nil, err
		}
		items = append(items, Tagged{ID: r.ID, Tags: nonNil(r.Tags)})
	}
	return items, nil
}

func hasAnyTag(have, remove []string) bool {
	return slices.ContainsFunc(remove, func(t string) bool { return slices.Contains(have, t) })
}

func (s *session) clearTags(m *store.Model, x *index.Index, ref string) (outcome, error) {
	id, err := x.Resolve(ref)
	if err != nil {
		return nil, fail("%w", err)
	}
	m.Items[id].Tags = nil
	return taggedOutcome(id), nil
}

func (s *session) tags(m *store.Model, x *index.Index, ref string, tags []string, op tagOp) (outcome, error) {
	id, err := x.Resolve(ref)
	if err != nil {
		return nil, fail("%w", err)
	}
	if op == tagAdd {
		s.noteNewTags(x, tags)
	}
	changeTags(m.Items[id], tags, op)
	return taggedOutcome(id), nil
}

func taggedOutcome(id string) outcome {
	return func(after *index.Index) (any, error) {
		r, err := rowOf(after, id)
		if err != nil {
			return nil, err
		}
		return Tagged{ID: r.ID, Tags: nonNil(r.Tags)}, nil
	}
}

// changeTags adds tags to an item, or removes them. A tag it has, or lacks, changes nothing.
func changeTags(it *store.Item, tags []string, op tagOp) {
	for _, t := range tags {
		switch {
		case op == tagAdd && !slices.Contains(it.Tags, t):
			it.Tags = append(it.Tags, t)
		case op == tagRemove:
			it.Tags = slices.DeleteFunc(it.Tags, func(have string) bool { return have == t })
		}
	}
	slices.Sort(it.Tags)
}

// noteNewTags notes, for each tag that no item has, which tags of the project are close to it,
// so that a slip does not make a second tag. It never refuses.
func (s *session) noteNewTags(x *index.Index, tags []string) {
	known, err := x.Tags()
	if err != nil {
		return
	}
	have := map[string]bool{}
	for _, t := range known {
		have[t.Tag] = true
	}
	for _, t := range tags {
		if have[t] {
			continue
		}
		if near := closeTags(known, t); len(near) > 0 {
			s.applied.NewTags = append(s.applied.NewTags, NewTag{Tag: t, Near: near})
		}
	}
}

// closeTags lists the tags that stand close to a tag: one starts the other, or they differ by 1 or 2
// characters. A short tag is held to a smaller difference, since two short words differ by 2 easily.
func closeTags(known []index.TagCount, tag string) []TagCount {
	var out []TagCount
	for _, k := range known {
		if index.IsCloseTag(k.Tag, tag) {
			out = append(out, k)
		}
	}
	return out
}
