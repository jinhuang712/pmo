package index

import (
	"cmp"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/order"
	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
)

// Build loads the model. A pointer that uses a former ID is loaded as the current ID of the item it means; the
// model itself is not changed, and a body is rewritten so when it is read. Build lays the items out in Go, and the bodies are
// read the first time a question needs them.
func Build(m *store.Model, p *preset.Preset) (*Index, error) {
	n, rewrite := m.NormalizedHeads()
	x := &Index{p: p, m: n, version: m.Version, source: m, rewrite: rewrite}
	x.loadSettings()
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

func (x *Index) loadSettings() {
	x.writes = x.m.Setting(store.WriteSetting)
	x.i18n = x.m.Setting(store.I18nSetting)
	x.docsDir = x.m.Setting(store.DocsDirSetting)
	x.designBases = x.m.Setting(store.DesignBaseSetting)
	x.prototypeDir = x.m.Setting(store.PrototypeDirSetting)
	x.leaves = x.m.Setting(store.LeaveSetting)
}

// Version is the version of the format of the store.
func (x *Index) Version() int { return x.version }

// Writes lists the docs of the plan that the settings of the project ask to have written as files, in order.
func (x *Index) Writes() []string { return x.writes }

// I18n returns the dashboard translation file path from project settings, or "" if none is set.
func (x *Index) I18n() string {
	if len(x.i18n) == 0 {
		return ""
	}
	return x.i18n[0]
}

// DocsDir returns the optional subfolder for root generated preset docs, or "" if none is set.
func (x *Index) DocsDir() string {
	if len(x.docsDir) == 0 {
		return ""
	}
	return x.docsDir[0]
}

// DocPath returns the relative file path where a preset doc is written for modulePath ("" for root).
func (x *Index) DocPath(file, modulePath string) string {
	if modulePath != "" {
		return modulePath + "/" + file
	}
	if dir := x.DocsDir(); dir != "" {
		return dir + "/" + file
	}
	return file
}

// DesignBases lists the files configured as design references, in order.
func (x *Index) DesignBases() []string { return slices.Clone(x.designBases) }

// Leaves lists the patterns of the Markdown files that pmo leaves alone, in order.
func (x *Index) Leaves() []string { return slices.Clone(x.leaves) }

// PrototypeDir gives the configured prototype folder, or "" when none is set.
func (x *Index) PrototypeDir() string {
	if len(x.prototypeDir) == 0 {
		return ""
	}
	return x.prototypeDir[0]
}

// loadLinks gathers every link, in the order of its source, its type and its target, with the place of the target
// in the work of the source when the source delivers it. A link that is given twice counts once.
func (x *Index) loadLinks() {
	sourceCount := x.collectLinks()
	x.linksOut = make(map[string][]int, sourceCount)
	x.linksIn = make(map[string][]int, min(len(x.links), len(x.rows)))
	for i, l := range x.links {
		x.linksOut[l.Src] = append(x.linksOut[l.Src], i)
		x.linksIn[l.Dst] = append(x.linksIn[l.Dst], i)
	}
	for i, l := range x.links {
		if l.Type == x.p.PassLink {
			x.links[i].Unconfirmed = x.Unconfirmed(l.Src, l.Dst)
		}
	}
	if x.version >= 2 {
		for i := range x.rows {
			x.rows[i].Step = x.DeliveryStep(x.rows[i].ID)
		}
	}
}

// collectLinks groups canonical links by source, returning the number of sources.
func (x *Index) collectLinks() int {
	var sources []*store.Item
	count := 0
	for _, it := range x.m.Items {
		if len(it.Links) > 0 {
			sources = append(sources, it)
			count += len(it.Links)
		}
	}
	slices.SortFunc(sources, func(a, b *store.Item) int { return strings.Compare(a.ID, b.ID) })
	if count > 0 {
		x.links = make([]LinkRow, 0, count)
	}
	for _, it := range sources {
		start := len(x.links)
		for _, l := range it.Links {
			x.links = append(x.links, x.linkRow(it, l))
		}
		work := x.links[start:]
		if !slices.IsSortedFunc(work, compareLinkTargets) {
			order.By(work, compareLinkTargets)
		}
		work = slices.CompactFunc(work, func(a, b LinkRow) bool {
			return a.Type == b.Type && a.Dst == b.Dst
		})
		x.links = x.links[:start+len(work)]
	}
	return len(sources)
}

func compareLinkTargets(a, b LinkRow) int {
	return cmp.Or(strings.Compare(a.Type, b.Type), strings.Compare(a.Dst, b.Dst))
}

// SharedEval reports whether another checkpoint also requires this evaluation.
// It applies when adding a link as well as when checking one already in the index.
func (x *Index) SharedEval(from, to string) bool {
	if x.rows[x.at[from]].Kind != x.p.CheckpointKind() {
		return false
	}
	dst, ok := x.at[to]
	if !ok {
		return false
	}
	if kind, _ := x.p.Kind(x.rows[dst].Kind); !kind.Eval {
		return false
	}
	for _, n := range x.linksIn[to] {
		l := x.links[n]
		if l.Type == x.p.PassLink && l.Src != from && x.rows[x.at[l.Src]].Kind == x.p.CheckpointKind() {
			return true
		}
	}
	return false
}

// Unconfirmed reports whether the checkpoint still needs to review the run.
// A legacy acceptance carries no review key.
func (x *Index) Unconfirmed(from, to string) bool {
	cp := x.m.Items[from]
	link := store.Link{Type: x.p.PassLink, Target: to}
	review := cp.LinkValue(link, store.ReviewKey)
	if review == store.PendingReview {
		return true
	}
	src := x.rows[x.at[from]]
	if src.Status == x.p.DoneStatus || src.From == x.p.DoneStatus {
		return false
	}
	if !x.SharedEval(from, to) {
		return false
	}
	result := cp.LinkValue(link, store.ResultKey)
	if !x.p.Passes(result) {
		return result == ""
	}
	return review != x.m.Items[to].ObservationID()
}

// DeliveryStep gives the common position on the direct deliveries of id
// from the named checkpoints, or from all of them when none are named.
// An unordered delivery counts too. A disagreement has no single position.
func (x *Index) DeliveryStep(id string, from ...string) string {
	var step string
	found := false
	for _, at := range x.linksIn[id] {
		l := x.links[at]
		if l.Type != x.p.DeliveryLink || (len(from) > 0 && !slices.Contains(from, l.Src)) {
			continue
		}
		if found && l.Step != step {
			return ""
		}
		step, found = l.Step, true
	}
	return step
}

func (x *Index) linkRow(it *store.Item, l store.Link) LinkRow {
	row := LinkRow{Src: it.ID, Type: l.Type, Dst: l.Target}
	if x.version >= 2 {
		row.Step = it.LinkValue(l, store.StepKey)
		row.Result = it.LinkValue(l, store.ResultKey)
		row.Trigger = it.LinkValue(l, store.TriggerKey)
	} else if dst := x.m.Items[l.Target]; dst != nil {
		row.Step = x.m.Step(it, l, dst)
	}
	return row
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
		fetched, err := x.source.Bodies()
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
