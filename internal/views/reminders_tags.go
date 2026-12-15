package views

import (
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
)

// The reminders about tags: a tag that repeats the item's own field, and one close to another tag of the project,
// with the command that mends it.
const (
	remindOwnFieldTag = "tag duplicates the item's own field value"
	remindNearTag     = "a tag is close to another tag of the project, likely one word spelt two ways: pmo tag --into <tag> <other> merges them"
)

// tagWords says, of each tag of the project, the tags it is close to. A tag close to none is not in it.
type tagWords struct {
	near map[string][]string
}

// newTagWords reads the tags of every item. Numbered siblings, such as cp1 and cp2, are not close.
func newTagWords(rows []index.Row) tagWords {
	tags := projectTags(rows)
	w := tagWords{near: map[string][]string{}}
	for i, t := range tags {
		w.markNear(t, tags[i+1:])
	}
	return w
}

// projectTags gives every tag of the project once, in order.
func projectTags(rows []index.Row) []string {
	var tags []string
	for _, r := range rows {
		tags = append(tags, r.Tags...)
	}
	slices.Sort(tags)
	return slices.Compact(tags)
}

// markNear records each of the later tags that is close to t, both ways.
func (w tagWords) markNear(t string, later []string) {
	for _, u := range later {
		if index.IsCloseTag(t, u) {
			w.near[t] = append(w.near[t], u)
			w.near[u] = append(w.near[u], t)
		}
	}
}

// ownFieldTag reports whether an item carries a tag equal to one of its own field values: its kind, status, class,
// priority, effort or result, which the field already says.
func ownFieldTag(row index.Row) bool {
	own := []string{row.Kind, row.Status, row.Class, row.Priority, row.Effort, row.Result}
	return slices.ContainsFunc(row.Tags, func(tag string) bool {
		return slices.ContainsFunc(own, func(v string) bool { return v != "" && strings.EqualFold(tag, v) })
	})
}

// nearOf names the tags of an item that are close to another tag, each with the tags it is close to.
func (w tagWords) nearOf(row index.Row) []string {
	var out []string
	for _, t := range row.Tags {
		if near := w.near[t]; len(near) > 0 {
			out = append(out, t+" near "+strings.Join(near, ", "))
		}
	}
	return out
}

// tagRules are the reminders about tags, and what each names about an item.
func (w tagWords) tagRules() ([]rule, map[string]func(index.Row) []string) {
	rules := []rule{
		{remindOwnFieldTag, ownFieldTag},
		{remindNearTag, func(row index.Row) bool { return len(w.nearOf(row)) > 0 }},
	}
	return rules, map[string]func(index.Row) []string{remindNearTag: w.nearOf}
}
