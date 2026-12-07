package cli

import (
	"fmt"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/store"
)

func planTag(c *call) (*step, error)   { return c.planTags(tagAdd) }
func planUntag(c *call) (*step, error) { return c.planTags(tagRemove) }

// tagOp is what to do with tags.
type tagOp int

const (
	tagAdd tagOp = iota
	tagRemove
)

func (c *call) planTags(op tagOp) (*step, error) {
	c.flags()
	pos, err := c.parse()
	if err != nil {
		return nil, err
	}
	if err := c.need(pos, 2, -1, "<id> <tag>..."); err != nil {
		return nil, err
	}
	var words []string
	for _, w := range pos[1:] {
		words = append(words, strings.Split(w, ",")...)
	}
	tags, err := cleanTags(words)
	if err != nil {
		return nil, err
	}
	var id string
	return &step{
		apply: func(m *store.Model, x *index.Index) error {
			var err error
			if id, err = x.Resolve(pos[0]); err != nil {
				return fail("%v", err)
			}
			if op == tagAdd {
				c.noteNewTags(x, tags)
			}
			changeTags(m.Items[id], tags, op)
			return nil
		},
		show: func(x *index.Index) (string, any, error) { return showTags(x, id) },
	}, nil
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

// showTags prints the tags of an item in order: <id>  <tags>, or a dash when it has none.
func showTags(x *index.Index, id string) (string, any, error) {
	r, ok, err := x.Get(id)
	if err != nil || !ok {
		return "", nil, fail("item %s vanished", id)
	}
	list := "-"
	if len(r.Tags) > 0 {
		list = strings.Join(r.Tags, " ")
	}
	return r.ID + "  " + list + "\n", map[string]any{"id": r.ID, "tags": nonNil(r.Tags)}, nil
}

// noteNewTags says on stderr, for each tag that no item has, which tags of the project are close to it,
// so that a slip does not make a second tag. It never refuses.
func (c *call) noteNewTags(x *index.Index, tags []string) {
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
			fmt.Fprintf(c.env.Stderr, "pmo: note: the tag %q is new to the project; close to it: %s\n", t, strings.Join(near, ", "))
		}
	}
}

// closeTags lists the tags that stand close to a tag: one starts the other, or they differ by 1 or 2
// characters. A short tag is held to a smaller difference, since two short words differ by 2 easily.
func closeTags(known []index.TagCount, tag string) []string {
	var out []string
	for _, k := range known {
		if k.Tag != tag && isClose(k.Tag, tag) {
			out = append(out, fmt.Sprintf("%s (%d)", k.Tag, k.Items))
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
	if strings.HasPrefix(a, b) || strings.HasPrefix(b, a) {
		return true
	}
	short := min(len(a), len(b))
	d := index.EditDistance(a, b)
	return (short >= minLenForOne && d <= 1) || (short >= minLenForTwo && d <= 2)
}
