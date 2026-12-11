package index

import (
	"cmp"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
)

// Build loads the model. A pointer that uses a former ID is loaded as the current ID of the item it means; the
// model itself is not changed, and a body is rewritten so when it is read. Build lays the items out in Go, and the bodies are
// read the first time a question needs them.
func Build(m *store.Model, p *preset.Preset) (*Index, error) {
	n, rewrite := m.NormalizedHeads()
	x := &Index{p: p, m: n, version: m.Version, writes: m.Setting(store.WriteSetting), i18n: m.Setting(store.I18nSetting), docsDir: m.Setting(store.DocsDirSetting), fetch: m.Bodies, rewrite: rewrite}
	x.rows = layOut(n, p)
	x.at = make(map[string]int, len(x.rows))
	for i, r := range x.rows {
		x.at[r.ID] = i
		x.tagCount += len(n.Items[r.ID].Tags)
	}
	x.loadLinks()
	x.loadFormer()
	return x, nil
}

// Close frees what the index holds. An index holds nothing that needs it now; the method stays for its callers.
func (x *Index) Close() {}

// loadLinks gathers every link, in the order of its source, its type and its target, with the place of the target
// in the work of the source when the source delivers it. A link that is given twice counts once.
func (x *Index) loadLinks() {
	m := x.m
	for _, it := range m.Items {
		for _, l := range it.Links {
			step, result := "", ""
			if dst, ok := m.Items[l.Target]; ok {
				step = m.Step(it, l, dst) // the place of dst in the work of it, when it delivers dst
			}
			if x.version >= 2 {
				result = it.LinkValue(l, store.ResultKey)
			}
			x.links = append(x.links, LinkRow{Src: it.ID, Type: l.Type, Dst: l.Target, Step: step, Result: result})
		}
	}
	slices.SortFunc(x.links, func(a, b LinkRow) int {
		return cmp.Or(strings.Compare(a.Src, b.Src), strings.Compare(a.Type, b.Type), strings.Compare(a.Dst, b.Dst))
	})
	x.links = slices.CompactFunc(x.links, func(a, b LinkRow) bool { return a.Src == b.Src && a.Type == b.Type && a.Dst == b.Dst })
	x.linksOut, x.linksIn = map[string][]int{}, map[string][]int{}
	for i, l := range x.links {
		x.linksOut[l.Src] = append(x.linksOut[l.Src], i)
		x.linksIn[l.Dst] = append(x.linksIn[l.Dst], i)
	}
}

// loadFormer gathers the former IDs of each item, and the items that had each former ID.
func (x *Index) loadFormer() {
	x.was, x.heldBy = map[string][]string{}, map[string][]string{}
	for id, it := range x.m.Items { // the order does not matter: a question gives the items in tree order
		if len(it.Was) == 0 {
			continue
		}
		was := slices.Compact(slices.Sorted(slices.Values(it.Was)))
		if len(was) > 0 {
			x.was[id] = was
		}
		for _, w := range was {
			x.heldBy[w] = append(x.heldBy[w], id)
		}
	}
}

// ensureBodies reads the bodies the first time a question needs them, as the model holds them. A model that
// holds its bodies gives them at once, and a model read without them reads them now.
func (x *Index) ensureBodies() error {
	x.bodiesOnce.Do(func() {
		fetched, err := x.fetch()
		if err != nil {
			x.bodiesErr = err
			return
		}
		x.raw = make(map[string]string, len(fetched))
		for id, body := range fetched {
			if body != "" && x.m.Items[id] != nil {
				x.raw[id] = body
			}
		}
	})
	return x.bodiesErr
}

// current gives a body with every reference at the current ID of the item it means. A body that names no former
// ID is given as it is.
func (x *Index) current(body string) string {
	if x.rewrite == nil || !slices.ContainsFunc(store.Mentions(body), func(ptr string) bool { return x.rewrite(ptr) != ptr }) {
		return body
	}
	return store.MapRefs(body, func(ptr string) string { return "[[" + x.rewrite(ptr) + "]]" })
}

// ensureRefs gathers the references of every body the first time something asks for them.
func (x *Index) ensureRefs() error {
	x.refsOnce.Do(func() {
		if x.refsErr = x.ensureBodies(); x.refsErr != nil {
			return
		}
		x.refsTo = map[string][]string{}
		for id, body := range x.raw { // the order does not matter: a question gives the items in tree order
			for _, dst := range x.refsOf(body) {
				x.refsTo[dst] = append(x.refsTo[dst], id)
			}
		}
	})
	return x.refsErr
}

// refsOf gives the distinct items a body refers to, each by its current ID.
func (x *Index) refsOf(body string) []string {
	refs := store.Refs(body)
	if x.rewrite == nil {
		return refs
	}
	for i, ptr := range refs {
		refs[i] = x.rewrite(ptr)
	}
	slices.Sort(refs)
	return slices.Compact(refs)
}
