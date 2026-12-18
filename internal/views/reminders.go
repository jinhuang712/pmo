package views

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/render"
	"github.com/jinhuang712/pmo/internal/store"
)

// Reminder is something that is worth a look and breaks no rule, with the items it is about.
type Reminder struct {
	Text string   `json:"text"`
	IDs  []string `json:"ids"`
	// Others names, for an ID, the other items the reminder is about, such as the checkpoints that deliver it.
	Others map[string][]string `json:"others,omitempty"`
	// Files is set when IDs holds the names of files and not the IDs of items.
	Files    bool `json:"-"`
	proofRef bool // the proof audit could not confirm a named file or test
}

// remindedIDs is how many items a reminder names. The rest are counted, since naming hundreds helps nobody.
const remindedIDs = 10

func (r Reminder) String() string {
	if len(r.IDs) == 0 {
		return r.Text
	}
	ids, more := r.IDs, ""
	if len(ids) > remindedIDs {
		more = fmt.Sprintf(" and %d more; `pmo check --reminders` lists them all", len(ids)-remindedIDs)
		ids = ids[:remindedIDs]
	}
	named := make([]string, len(ids))
	for i, id := range ids {
		named[i] = r.Named(id)
	}
	return fmt.Sprintf("%s (%d): %s%s", r.Text, len(r.IDs), strings.Join(named, ", "), more)
}

// Named is an ID of the reminder with the other items it is about, as "a (cp-1, cp-2)".
func (r Reminder) Named(id string) string {
	if others := r.Others[id]; len(others) > 0 {
		return id + " (" + strings.Join(others, ", ") + ")"
	}
	return id
}

// Reminders lists what is worth a look. at is the folder of the store, where the files of the items are.
func Reminders(x *index.Index, p *preset.Preset, at Folder, src HistorySource) ([]Reminder, error) {
	dir := at.Dir
	rows, err := x.List(index.Filter{})
	if err != nil {
		return nil, err
	}
	links, err := x.Links()
	if err != nil {
		return nil, err
	}
	bodies, err := x.Bodies()
	if err != nil {
		return nil, err
	}
	r := newRoad(p, rows, links)
	f := newFiles(p, x, rows, dir, bodies)
	memoSrc := MemoHistory(src)
	was := newPast(p, memoSrc.Times)
	ev := newEvidenceCache(x, p, r, memoSrc)
	// The eval and standing-duty reminders inspect the same acceptance history.
	ev.preloadItems(matchingIDs(rows, func(row index.Row) bool { return row.Status == p.DoneStatus }))
	var out []Reminder
	others := r.others()
	tagRules, tagOthers := newTagWords(rows).tagRules()
	maps.Copy(others, tagOthers)
	for _, rule := range slices.Concat(r.rules(rows, f, was, ev), tagRules, []rule{r.orphanScreenRule(links)}) {
		if ids := matchingIDs(rows, rule.test); len(ids) > 0 {
			out = append(out, Reminder{Text: rule.text, IDs: ids, Others: othersOf(others[rule.text], ids, r.byID)})
		}
	}
	out = append(out, auditReminders(p, rows, dir, at.Held)...)
	return append(out, settingReminders(x, rows, dir)...), nil
}

func matchingIDs(rows []index.Row, test func(index.Row) bool) []string {
	var ids []string
	for _, row := range rows {
		if test(row) {
			ids = append(ids, row.ID)
		}
	}
	return ids
}

// othersOf names, for each ID, the other items that the reminder is about, when the reminder names any.
func othersOf(others func(index.Row) []string, ids []string, byID map[string]index.Row) map[string][]string {
	if others == nil {
		return nil
	}
	out := map[string][]string{}
	for _, id := range ids {
		out[id] = others(byID[id])
	}
	return out
}

func settingReminders(x *index.Index, rows []index.Row, dir string) []Reminder {
	var out []Reminder
	if i18n := x.I18n(); i18n != "" && fileGone(dir, []string{i18n}) {
		out = append(out, Reminder{Text: "the dashboard translation file is missing", IDs: []string{i18n}, Files: true})
	}
	out = append(out, pathReminders(rows, dir)...)
	return append(out, uiuxReminders(x, rows, dir)...)
}

// pathReminders names the items whose path or attached file leaves the folder of the store through a link. pmo writes
// no doc there and reads no file there; the link is for a person to look at, and the store a clone brought may have put it.
func pathReminders(rows []index.Row, dir string) []Reminder {
	var ids []string
	for _, r := range rows {
		for _, p := range append([]string{r.Path}, r.Files...) {
			if _, ok := errors.AsType[*store.LinkError](store.Contained(dir, p)); ok {
				ids = append(ids, r.ID)
				break
			}
		}
	}
	if len(ids) == 0 {
		return nil
	}
	return []Reminder{{Text: "path leaves the folder of the store through a link, and pmo does not write or read there", IDs: ids}}
}

// rule is a reminder in words, and the test that an item it is about passes.
type rule struct {
	text string
	test func(index.Row) bool
}

// remindMultiDelivered is the reminder of an item that two checkpoints deliver.
const remindMultiDelivered = "delivered by more than one checkpoint"

const remindAwayOnly = "open work assigned only to archived or dropped checkpoints"

const remindInherited = "open work inherits its checkpoint through archived or dropped work, a reference or a road stop"

// remindReplacement is the reminder of a decision or a design rule whose replacement leaves the current guidance unclear.
const remindReplacement = "replaced in a chain that loops or that ends in two items that both stand, so which guidance is current is unclear"

// unclearReplacement reports whether what replaced an item loops or ends in two items.
func (r *road) unclearReplacement(row index.Row) bool {
	rp, ok := r.replaced[row.ID]
	return ok && (rp.Loop || len(rp.Current) > 1)
}

// replacers names the items that replace an item.
func (r *road) replacers(row index.Row) []string { return r.replaced[row.ID].By }

// others names, for a reminder, the other items that the reminder of an item is about, so that a reader can settle
// it without asking for each: the checkpoints that deliver an item twice.
func (r *road) others() map[string]func(index.Row) []string {
	return map[string]func(index.Row) []string{
		remindMultiDelivered: r.deliverers, remindAwayOnly: r.awayOwners,
		remindInherited: r.unusualPlacement,
		remindReference: r.references, remindReplacement: r.replacers,
	}
}

// files is what the reminders about files look at: the folder of the store, the bodies, the file that each item is
// written in and its folder, and the docs that pmo writes.
type files struct {
	dir        string
	x          *index.Index
	rows       []index.Row
	bodies     map[string]string
	places     map[string]string
	folders    map[string]string
	docIDs     map[string]string
	pathToDoc  map[string]string
	docAnchors map[string]map[string]bool
	// owners says, for each doc, which item each of its anchors belongs to; headings gives the anchors of the headings
	// of each item in its doc, in order, its title first; counts holds, for each doc, how often each heading came so far.
	owners     map[string]map[string]string
	headings   map[string][]store.Heading
	counts     map[string]map[string]int
	presetDocs map[string]map[string]bool
	// keys says which doc pmo writes at a path.
	keys map[string]docKey
	// inWrite is set for the states of a write. Then gone holds the docs that pmo wrote before the write and writes no
	// longer, whose files are still on disk until the docs are written again, and a path that leaves the folder of the
	// store leads to no file.
	inWrite bool
	gone    map[string]bool
}

// docKey says which doc pmo writes at a path: a doc item, or a doc of the method for a module ("" for none).
type docKey struct{ item, file, module string }

// newFiles reads what the reminders about files look at.
func newFiles(p *preset.Preset, x *index.Index, rows []index.Row, dir string, bodies map[string]string) files {
	places := render.Places(x, p, rows)
	f := files{
		dir: dir, x: x, rows: rows, bodies: bodies, places: places, folders: foldersOf(rows, places), docIDs: map[string]string{},
		pathToDoc: map[string]string{}, docAnchors: map[string]map[string]bool{}, owners: map[string]map[string]string{},
		headings: map[string][]store.Heading{}, counts: map[string]map[string]int{}, presetDocs: map[string]map[string]bool{},
		keys: map[string]docKey{}, gone: map[string]bool{},
	}
	f.indexDocs(p, x, rows)
	return f
}

// forWrite gives the files as a state of a write sees them. wrote are the docs that pmo wrote before the write.
func (f files) forWrite(wrote []string) files {
	f.inWrite = true
	for _, w := range wrote {
		if _, ok := f.keys[w]; !ok {
			f.gone[w] = true
		}
	}
	return f
}

func (f files) indexDocs(p *preset.Preset, x *index.Index, rows []index.Row) {
	modPaths := map[string]string{}
	byID := map[string]index.Row{}
	for _, r := range rows {
		byID[r.ID] = r
		if k, ok := p.Kind(r.Kind); ok && k.Role == preset.RoleModule && r.Path != "" {
			modPaths[r.ID] = r.Path
		} else if ok && k.IsDocFile() && r.Path != "" {
			f.pathToDoc[r.Path] = r.ID
			f.keys[r.Path] = docKey{item: r.ID}
			f.docAnchors[r.ID] = map[string]bool{}
		}
	}
	f.indexSectionsAndPresetDocs(p, x, rows, byID, modPaths)
}

func (f files) indexSectionsAndPresetDocs(p *preset.Preset, x *index.Index, rows []index.Row, byID map[string]index.Row, modPaths map[string]string) {
	for _, r := range rows {
		f.indexDocMember(p, byID, r)
		f.indexPresetDocRow(p, x, r, modPaths)
	}
}

func (f files) indexDocMember(p *preset.Preset, byID map[string]index.Row, r index.Row) {
	k, ok := p.Kind(r.Kind)
	if !ok || (!k.IsDocFile() && k.Role != preset.RoleSection && k.Role != preset.RoleLead) {
		return
	}
	doc := findOwnerDoc(p, byID, r)
	f.docIDs[r.ID] = doc
	if doc == "" || f.docAnchors[doc] == nil {
		return
	}
	f.anchorsOf(k, r, doc)
}

// anchorsOf records the anchors that an item gives the doc it is written in, as the doc is rendered, and the item each
// belongs to: the anchor of its ID, which only a section is given; the heading of its title, which a doc and a section
// have and a page and a lead have not; and those of its body. A heading that repeats in a doc is numbered as GitHub
// numbers it, counting the items in their order in the doc: the second "Added" of a changelog is #added-1.
func (f files) anchorsOf(k preset.Kind, r index.Row, doc string) {
	if f.counts[doc] == nil {
		f.counts[doc], f.owners[doc] = map[string]int{}, map[string]string{}
	}
	own := func(a string) {
		f.docAnchors[doc][a] = true
		if _, taken := f.owners[doc][a]; !taken {
			f.owners[doc][a] = r.ID
		}
	}
	if k.Role == preset.RoleSection {
		own(r.ID)
	}
	if k.Role == preset.RoleSection || k.Role == preset.RoleDoc {
		if a := store.NumberedAnchor(r.Title, f.counts[doc]); a != "" {
			f.headings[r.ID] = append(f.headings[r.ID], store.Heading{Anchor: a})
		}
	}
	html, headings, lead := store.PieceAnchors(f.bodies[r.ID], f.counts[doc])
	if len(f.headings[r.ID]) > 0 {
		f.headings[r.ID][0].Under = strings.TrimSpace(lead) // its Text stays "": a title is matched to the title
	}
	f.headings[r.ID] = append(f.headings[r.ID], headings...)
	for _, h := range f.headings[r.ID] {
		own(h.Anchor)
	}
	for _, a := range html {
		own(a)
	}
}

func (f files) indexPresetDocRow(p *preset.Preset, x *index.Index, r index.Row, modPaths map[string]string) {
	if r.Module != "" && modPaths[r.Module] == "" {
		return
	}
	if k, ok := p.Kind(r.Kind); ok && k.Role == preset.RoleLead && r.Path != "" {
		f.indexPresetLeadRow(p, x, r, modPaths)
		return
	}
	d, _, ok := p.DocOf(r.Kind)
	if !ok || (d.Plan && !slices.Contains(x.Writes(), d.File)) {
		return
	}
	pPath := x.DocPath(d.File, modPaths[r.Module])
	f.keys[pPath] = docKey{file: d.File, module: r.Module}
	f.ensurePresetDocAnchors(pPath)[r.ID] = true
}

func (f files) indexPresetLeadRow(p *preset.Preset, x *index.Index, r index.Row, modPaths map[string]string) {
	d, ok := p.DocByFile(r.Path)
	if !ok {
		return
	}
	pPath := x.DocPath(d.File, modPaths[r.Module])
	f.setDocFolder(r.ID, pPath)
	if d.Plan && !slices.Contains(x.Writes(), d.File) {
		return
	}
	f.keys[pPath] = docKey{file: d.File, module: r.Module}
	anchors := f.ensurePresetDocAnchors(pPath)
	for a := range store.ExtractAnchors(f.bodies[r.ID]) {
		anchors[a] = true
	}
}

func (f files) setDocFolder(id, docPath string) {
	if dir := path.Dir(docPath); dir == "." {
		f.folders[id] = ""
	} else {
		f.folders[id] = dir
	}
}

func (f files) ensurePresetDocAnchors(pPath string) map[string]bool {
	if f.presetDocs[pPath] == nil {
		f.presetDocs[pPath] = map[string]bool{}
	}
	return f.presetDocs[pPath]
}

func findOwnerDoc(p *preset.Preset, byID map[string]index.Row, r index.Row) string {
	seen := map[string]bool{}
	for cur := r; cur.ID != "" && !seen[cur.ID]; {
		seen[cur.ID] = true
		if k, ok := p.Kind(cur.Kind); ok && k.IsDocFile() {
			return cur.ID
		}
		cur = byID[cur.EParent]
	}
	return ""
}

func (r *road) rules(rows []index.Row, f files, was past, ev *evidenceCache) []rule {
	groups := r.featureGroupIDs(rows)
	return []rule{
		{"verified with no proof", func(row index.Row) bool { return r.unproven(row) && !was.cameIn(row.ID, r.p.DoneStatus) }},
		{"a checkpoint is verified and something it delivers is not", func(row index.Row) bool { return r.early(row, was) }},
		{"verified while an eval that must pass has not", func(row index.Row) bool { return row.Status == r.p.DoneStatus && r.unmetEvalAtClosure(row, was, ev) }},
		{"an eval that must pass regressed after verification", func(row index.Row) bool { return row.Status == r.p.DoneStatus && r.regressedEval(row, was, ev) }},
		{"verified while a required taskset has not passed", func(row index.Row) bool { return row.Status == r.p.DoneStatus && r.unpassedTaskset(row, was, ev) }},
		{"verified while something it waits for is not", r.ahead},
		{"waits-for forms a cycle", r.waitCycle},
		{"an eval has a result and no proof", func(row index.Row) bool { return row.Result != "" && row.Proof == "" }},
		{"a feature is agreed and no checkpoint delivers it", r.offRoad(rows, groups)},
		{"a feature group is open but all its features are closed", r.openGroupWithClosedFeatures(rows, groups)},
		{remindAwayOnly, func(row index.Row) bool { return r.onlyAway(row, groups) }},
		{remindInherited, func(row index.Row) bool {
			return !r.p.IsClosed(row.Status) && r.schedulable(row, groups) && len(r.unusualPlacement(row)) > 0
		}},
		{remindMultiDelivered, r.multiDelivered},
		{remindReference, func(row index.Row) bool { return len(r.references(row)) > 0 }},
		{remindReplacement, r.unclearReplacement},
		{"a feature is being built and its screen has no picked option", r.unpicked},
		{"halted with no open blocker", func(row index.Row) bool { return row.Status == stageHalted && !r.blocked(row.ID) }},
		{"scope names a path that was not found", func(row index.Row) bool { return len(row.Scopes) > 0 && fileGone(f.dir, row.Scopes) }},
		{"a file that hangs on the item is missing", func(row index.Row) bool { return fileGone(f.dir, row.Files) }},
		{"the body links to a file that is missing", func(row index.Row) bool { return f.linkGone(row.ID) }},
		{"the body links to a heading or anchor that is missing", func(row index.Row) bool { return f.anchorGone(row.ID) }},
		{"an open checkpoint's text names items it delivers, which its delivers links already hold", func(row index.Row) bool { return r.restatesWork(row, f) }},
	}
}

// unproven reports whether an item of the board is verified and does not say what proved it.
func (r *road) unproven(row index.Row) bool {
	return row.Status == r.p.DoneStatus && row.Proof == "" && slices.Contains(r.p.BoardKinds(), row.Kind)
}

// early reports whether a checkpoint was called verified before its work was. What it delivered may be open again by
// now, since a feature goes back to building when more is planned under it, and that takes nothing from the checkpoint.
func (r *road) early(row index.Row, was past) bool {
	done, owed := r.p.DoneStatus, r.owed(row.ID)
	if row.Kind != r.p.CheckpointKind() || row.Status != done || r.proven(owed) == len(owed) || was.cameIn(row.ID, done) {
		return false
	}
	at := was.since(row.ID, done)
	return slices.ContainsFunc(owed, func(o index.Row) bool { return o.Status != done && !was.had(o.ID, done, at) })
}

// offRoad finds the open features that were agreed on and that no checkpoint delivers, on their own or through the
// item they sit under. A feature with features under it is a group, and its parts are looked at one by one.
// A project with no checkpoint has no road to be off.
func (r *road) offRoad(rows []index.Row, group map[string]bool) func(index.Row) bool {
	hasRoad := slices.ContainsFunc(rows, func(row index.Row) bool { return row.Kind == r.p.CheckpointKind() })
	return func(row index.Row) bool {
		return hasRoad && !group[row.ID] && r.openFeature(row) && r.reached(row, stageAgreed) && !r.delivered(row)
	}
}

// openGroupWithClosedFeatures finds groups with no open feature anywhere below them,
// including beneath a closed subgroup.
func (r *road) openGroupWithClosedFeatures(rows []index.Row, groups map[string]bool) func(index.Row) bool {
	classes := r.p.ClassKinds()
	openFeature := func(row index.Row) bool {
		return slices.Contains(classes, row.Kind) && !r.p.IsClosed(row.Status)
	}
	hasOpenFeature := make(map[string]bool)
	for _, row := range rows {
		if !openFeature(row) {
			continue
		}
		for id := row.EParent; groups[id] && !hasOpenFeature[id]; id = r.byID[id].EParent {
			hasOpenFeature[id] = true
		}
	}
	return func(row index.Row) bool {
		return groups[row.ID] && openFeature(row) && !hasOpenFeature[row.ID]
	}
}

// openFeature reports whether the item is a feature that is being worked towards.
func (r *road) openFeature(row index.Row) bool {
	return slices.Contains(r.p.ClassKinds(), row.Kind) && !r.p.IsClosed(row.Status) && !r.p.IsSide(row.Status)
}

// unpassedTaskset reports whether a verified item left an explicit or applicable standing taskset unpassed.
func (r *road) unpassedTaskset(row index.Row, was past, ev *evidenceCache) bool {
	if was.cameIn(row.ID, r.p.DoneStatus) {
		return false
	}
	tsKind := r.p.TasksetKind()
	if slices.ContainsFunc(r.gates(row.ID, ExplicitGates), func(g GateCheck) bool { return g.Kind == tsKind && !g.Passed }) {
		return true
	}
	return slices.ContainsFunc(r.tasksets, func(ts index.Row) bool {
		return r.standingTasksetUnpassed(row, ts, ev)
	})
}

func (r *road) standingTasksetUnpassed(row, ts index.Row, ev *evidenceCache) bool {
	if slices.Contains(r.pass[row.ID], ts.ID) || !r.standingApplies(ts, row) {
		return false
	}
	return ev.standingDuty(row, ts) != DutyAfterAcceptance
}

// unpicked reports whether a feature is being built while a screen that draws it has no picked option.
func (r *road) unpicked(row index.Row) bool {
	undecided := func(id string) bool {
		screen := r.byID[id]
		return !r.p.IsAway(screen.Status) && !r.reached(screen, stagePicked)
	}
	return r.openFeature(row) && r.reached(row, stageStarted) && slices.ContainsFunc(r.drew[row.ID], undecided)
}

func fileGone(dir string, files []string) bool {
	return slices.ContainsFunc(files, func(f string) bool {
		_, err := os.Stat(filepath.Join(dir, filepath.FromSlash(f)))
		return err != nil
	})
}
