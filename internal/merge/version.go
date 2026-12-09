package merge

import (
	"maps"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/store"
)

// What version 2 of the format adds to a merge: the values on links, the settings, and three versions that are not
// all of the same version of the format.

// settingsID names the settings in a conflict, since they belong to no item.
const settingsID = "settings"

// lifted gives the three versions one version of the format. When one of them is of version 2, the others are
// upgraded in memory as pmo upgrade does, so that an upgrade on one branch and changes on another merge cleanly and
// the result is of version 2. The models given are not changed.
func lifted(models ...*store.Model) []*store.Model {
	newest := 0
	for _, m := range models {
		newest = max(newest, m.Version)
	}
	out := make([]*store.Model, len(models))
	for i, m := range models {
		out[i] = m
		if m.Version < newest {
			out[i] = m.Copy()
			out[i].Upgrade()
		}
	}
	return out
}

// packedLike makes out of the packed form when one of the sides is packed, written on the file of the first of
// them that is.
func packedLike(out *store.Model, sides ...*store.Model) {
	for _, m := range sides {
		if m.Form == store.PackedForm {
			out.PackOn(m)
			return
		}
	}
	out.Form = store.TextForm
}

// mergeLinkValues merges the values of each link that the result holds, each key as a field of the link.
func mergeLinkValues(id string, b, o, t, out *store.Item) []Conflict {
	var conflicts []Conflict
	for _, l := range out.Links {
		keys := map[string]bool{}
		for _, it := range []*store.Item{b, o, t} {
			for _, kv := range it.LinkValues[l] {
				keys[kv.Key] = true
			}
		}
		for _, key := range slices.Sorted(maps.Keys(keys)) {
			bv, ov, tv := b.LinkValue(l, key), o.LinkValue(l, key), t.LinkValue(l, key)
			v, c := three(bv, ov, tv)
			out.SetLinkValue(l, key, v)
			if c {
				conflicts = append(conflicts, Conflict{ID: id, Field: "link " + l.Type + " " + l.Target + " " + key, Base: bv, Ours: ov, Theirs: tv})
			}
		}
	}
	return conflicts
}

// linkValuesText writes the values of the links of an item, so that two items that differ only in them differ.
func linkValuesText(it *store.Item) string {
	var b strings.Builder
	for _, l := range slices.SortedFunc(maps.Keys(it.LinkValues), func(x, y store.Link) int {
		return strings.Compare(x.Type+" "+x.Target, y.Type+" "+y.Target)
	}) {
		if !it.HasLink(l) {
			continue
		}
		b.WriteString(l.Type + " " + l.Target)
		for _, kv := range it.LinkValues[l] {
			b.WriteString(" " + kv.Key + "=" + kv.Value)
		}
		b.WriteString("\n")
	}
	return b.String()
}

// mergeSettings merges the settings of the project. A setting that may repeat is merged as a link is: each addition
// and removal is applied. Any other counts as a field, with all its values as one.
func mergeSettings(b, o, t []store.KV) ([]store.KV, []Conflict) {
	only := func(list []store.KV, repeats bool) []store.KV {
		return slices.DeleteFunc(slices.Clone(list), func(kv store.KV) bool { return (kv.Key == store.WriteSetting) != repeats })
	}
	out := mergeSet(only(b, true), only(o, true), only(t, true))
	rest, conflicts := mergeExtra(settingsID, only(b, false), only(o, false), only(t, false))
	for i := range conflicts {
		conflicts[i].Field = "setting " + conflicts[i].Field
	}
	return append(out, rest...), conflicts
}
