package engine

import (
	"slices"
	"strings"
	"unicode/utf8"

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

// Tagged is an item and the tags it has now, in order.
type Tagged struct {
	ID   string
	Tags []string
}

// DroppedTags lists the items changed by DropTag, in ID order.
type DroppedTags struct{ Items []Tagged }

// tagOp is what to do with tags.
type tagOp int

const (
	tagAdd tagOp = iota
	tagRemove
)

func (t Tag) guarded() bool     { return true }
func (t Untag) guarded() bool   { return true }
func (d DropTag) guarded() bool { return true }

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
		items := make([]Tagged, 0, len(changed))
		for _, id := range changed {
			r, err := rowOf(after, id)
			if err != nil {
				return nil, err
			}
			items = append(items, Tagged{ID: r.ID, Tags: nonNil(r.Tags)})
		}
		return DroppedTags{Items: items}, nil
	}, nil
}

func hasAnyTag(have, remove []string) bool {
	return slices.ContainsFunc(remove, func(t string) bool { return slices.Contains(have, t) })
}

func (s *session) clearTags(m *store.Model, x *index.Index, ref string) (outcome, error) {
	id, err := x.Resolve(ref)
	if err != nil {
		return nil, fail("%v", err)
	}
	m.Items[id].Tags = nil
	return taggedOutcome(id), nil
}

func (s *session) tags(m *store.Model, x *index.Index, ref string, tags []string, op tagOp) (outcome, error) {
	id, err := x.Resolve(ref)
	if err != nil {
		return nil, fail("%v", err)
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
		if k.Tag != tag && isClose(k.Tag, tag) {
			out = append(out, k)
		}
	}
	return out
}

// The shortest tags that may differ by 1 and by 2 characters and still be called close.
const (
	minLenForOne = 3
	minLenForTwo = 5
)

func isClose(a, b string) bool {
	if ba, okA := numberedBase(a); okA {
		if bb, okB := numberedBase(b); okB && ba == bb {
			return false
		}
	}
	if strings.HasPrefix(a, b) || strings.HasPrefix(b, a) {
		return true
	}
	short := min(utf8.RuneCountInString(a), utf8.RuneCountInString(b))
	d := index.EditDistance(a, b)
	return (short >= minLenForOne && d <= 1) || (short >= minLenForTwo && d <= 2)
}

func numberedBase(s string) (string, bool) {
	i := len(s)
	for i > 0 && s[i-1] >= '0' && s[i-1] <= '9' {
		i--
	}
	if i == 0 || i == len(s) {
		return "", false
	}
	return s[:i], true
}
