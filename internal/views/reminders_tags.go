package views

import (
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// The reminders about tags, across the whole project, each with the command that mends it.
const (
	remindPresetTag = "a tag is a word of the preset, which a field or the kind already says: pmo tag --rename <tag> <new> gives it a word of its own"
	remindNearTag   = "a tag is close to another tag of the project, likely one word spelt two ways: pmo tag --into <tag> <other> merges them"
)

// tagWords says, of each tag of the project, what is wrong with it: the words of the preset it equals, and the tags it
// is close to. A tag with nothing wrong is not in it.
type tagWords struct {
	preset map[string][]string
	near   map[string][]string
}

// newTagWords reads the tags of every item. Numbered siblings, such as cp1 and cp2, are not close.
func newTagWords(p *preset.Preset, rows []index.Row) tagWords {
	vocab := presetTagVocab(p)
	tags := projectTags(rows)
	w := tagWords{preset: map[string][]string{}, near: map[string][]string{}}
	for i, t := range tags {
		if cats := vocab[strings.ToLower(t)]; len(cats) > 0 {
			w.preset[t] = cats
		}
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

// presetOf names the tags of an item that are words of the preset, each with what the word is, such as "bug, a kind".
func (w tagWords) presetOf(row index.Row) []string {
	var out []string
	for _, t := range row.Tags {
		if cats := w.preset[t]; len(cats) > 0 {
			out = append(out, t+", a "+strings.Join(cats, " and a "))
		}
	}
	return out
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
		{remindPresetTag, func(row index.Row) bool { return len(w.presetOf(row)) > 0 }},
		{remindNearTag, func(row index.Row) bool { return len(w.nearOf(row)) > 0 }},
	}
	return rules, map[string]func(index.Row) []string{remindPresetTag: w.presetOf, remindNearTag: w.nearOf}
}

// presetTagVocab gives, for each word of the preset in lower case, what it is: a kind, a class, a status, a priority, an
// effort or a result.
func presetTagVocab(p *preset.Preset) map[string][]string {
	vocab := map[string][]string{}
	add := func(term, cat string) {
		k := strings.ToLower(term)
		if !slices.Contains(vocab[k], cat) {
			vocab[k] = append(vocab[k], cat)
		}
	}
	for _, k := range p.Kinds {
		add(k.Name, "kind")
		for _, c := range k.Classes {
			add(c, "class")
		}
	}
	for _, c := range p.Classes {
		add(c, "class")
	}
	for _, s := range p.Statuses {
		add(s.Name, "status")
	}
	for _, pr := range p.Priorities {
		add(pr, "priority")
	}
	for _, ef := range p.Efforts {
		add(ef, "effort")
	}
	for _, res := range p.Results {
		add(res, "result")
	}
	for _, cats := range vocab {
		slices.Sort(cats)
	}
	return vocab
}
