package views

import (
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
)

// KeptLink is a link in a body that a write wrote again, so that it reaches the same file and heading it did
// before. If the heading was already missing, the link keeps its file. Was is its address before, and Now the one it has.
type KeptLink struct {
	ID  string `json:"id"`
	Was string `json:"was"`
	Now string `json:"now"`
}

// LinkChanges describes the links affected by a write. Bodies holds the repaired bodies by item ID.
type LinkChanges struct {
	Bodies       map[string]string
	Kept         []KeptLink
	Broken, Lost []BrokenLink
}

// RepairLinks finds the links a write broke or redirected and rewrites the ones that can still reach their old
// file or heading. Broken describes newly broken links before those repairs. Lost describes links whose anchor now
// belongs to a different heading and whose original heading is gone.
func RepairLinks(w Write) (LinkChanges, error) {
	var result LinkChanges
	bodies, err := w.After.Bodies()
	if err != nil || !hasFileLinks(bodies) {
		return result, err
	}
	bf, err := filesOf(w.Before, w.Preset, w.Dir)
	if err != nil {
		return result, err
	}
	af, err := filesOf(w.After, w.Preset, w.Dir)
	if err != nil {
		return result, err
	}
	bf, af = bf.forWrite(nil), af.forWrite(w.Wrote)
	now, err := af.brokenLinks()
	if err != nil {
		return result, err
	}
	if len(now) > 0 {
		was, err := bf.brokenLinks()
		if err != nil {
			return result, err
		}
		result.Broken = NewlyBroken(was, now)
	}
	moved := movedBodies(bf, af)
	retargeted, lost := (retarget{bf: bf, af: af, pairs: headingPairs{}}).bodies()
	result.Lost = lost
	moved = append(moved, retargeted...)
	if len(result.Broken)+len(moved) > 0 {
		result.Bodies, result.Kept = newKeeper(bf, af).repairs(result.Broken, moved)
	}
	return result, nil
}

// Only local links in surviving bodies can be broken or need repair.
func hasFileLinks(bodies map[string]string) bool {
	for _, body := range bodies {
		if len(store.FileLinkTargets(body)) > 0 {
			return true
		}
	}
	return false
}

func (k *keeper) repairs(broken []BrokenLink, moved []string) (map[string]string, []KeptLink) {
	broken = slices.Clip(broken)
	for _, id := range moved {
		k.moved[id] = true
		broken = append(broken, BrokenLink{ID: id})
	}
	bodies := map[string]string{}
	var kept []KeptLink
	for _, b := range broken {
		if _, done := bodies[b.ID]; done {
			continue
		}
		body, links := k.keepBody(b.ID, append([]string{b.ID}, b.Was...))
		if len(links) > 0 {
			bodies[b.ID] = body
			kept = append(kept, links...)
		}
	}
	return bodies, kept
}

// Write is a write to the store as the links of the bodies see it: the states before and after it, and the docs that
// pmo wrote before it. Dir is the folder of the store.
type Write struct {
	Before, After *index.Index
	Preset        *preset.Preset
	Dir           string
	Wrote         []string
}

// keeper finds where what a link reached before a write is after it.
type keeper struct {
	after  *index.Index
	bf, af files
	// paths is the path of each doc that pmo writes after the write.
	paths map[docKey]string
	// moved holds the items whose body the write moved to another folder: their whole links are checked too.
	moved map[string]bool
	pairs headingPairs
	// addresses remembers each former body's link addresses without scanning it for every link.
	addresses map[string]map[string]bool
}

// movedBodies lists the items whose folder a write changed, as a doc that moves or a section put in a doc
// elsewhere: a relative link of such a body may now reach another file than before, though it is not broken.
func movedBodies(before, after files) []string {
	was := foldersOf(before.rows, before.places)
	now := foldersOf(after.rows, after.places)
	var out []string
	for _, r := range after.rows {
		if folder, ok := was[r.ID]; ok && folder != now[r.ID] {
			out = append(out, r.ID)
		}
	}
	return out
}

func newKeeper(bf, af files) *keeper {
	k := &keeper{
		after: af.x, bf: bf, af: af, paths: map[docKey]string{},
		moved: map[string]bool{}, pairs: headingPairs{}, addresses: map[string]map[string]bool{},
	}
	for file, key := range af.keys {
		k.paths[key] = file
	}
	return k
}

func filesOf(x *index.Index, p *preset.Preset, dir string) (files, error) {
	rows, err := x.List(index.Filter{})
	if err != nil {
		return files{}, err
	}
	bodies, err := x.Bodies()
	if err != nil {
		return files{}, err
	}
	return newFiles(p, x, rows, dir, bodies), nil
}

// keepBody writes again each link of the body of an item that can be kept. formers are the IDs the item had
// before the write, its own first, since a body may come from an item it was renamed from or merged with.
func (k *keeper) keepBody(id string, formers []string) (string, []KeptLink) {
	var kept []KeptLink
	edited := store.EditedLinkAddrs(k.bf.bodies[id], k.af.bodies[id])
	i := -1
	body := store.MapLinkAddrs(k.af.bodies[id], func(addr string) (string, bool) {
		i++
		if edited[i] {
			return "", false
		}
		now, ok := k.keep(id, formers, addr)
		if ok && !slices.ContainsFunc(kept, func(l KeptLink) bool { return l.Was == addr }) {
			kept = append(kept, KeptLink{ID: id, Was: addr, Now: now})
		}
		return now, ok
	})
	return body, kept
}

// keep gives the address a link takes to reach what it reached before the write, if it can.
func (k *keeper) keep(id string, formers []string, addr string) (string, bool) {
	t, ok := store.ParseLinkTarget(addr)
	if !ok {
		return "", false
	}
	broken := k.af.broken(id, t)
	if !broken && !k.moved[id] {
		return "", false
	}
	r, ok := k.previous(formers, addr, t)
	if !ok {
		return "", false
	}
	to, ok := k.whereNow(r)
	if !ok || (!broken && k.reaches(id, t, to.file, to.frag)) {
		return "", false
	}
	now := k.address(id, to, queryOf(addr))
	nt, _ := store.ParseLinkTarget(now)
	return now, now != addr && k.keepsTarget(id, nt, to)
}

// previous finds an address from one of the former bodies. A newly written address is interpreted where the body is now.
func (k *keeper) previous(formers []string, addr string, t store.LinkTarget) (reached, bool) {
	for _, from := range formers {
		if k.addressesOf(from)[addr] {
			if r, ok := k.reach(from, t); ok {
				return r, true
			}
		}
	}
	return reached{}, false
}

func (k *keeper) addressesOf(id string) map[string]bool {
	if addresses, ok := k.addresses[id]; ok {
		return addresses
	}
	addresses := map[string]bool{}
	store.MapLinkAddrs(k.bf.bodies[id], func(addr string) (string, bool) {
		addresses[addr] = true
		return "", false
	})
	k.addresses[id] = addresses
	return addresses
}

func (k *keeper) keepsTarget(id string, t store.LinkTarget, to reached) bool {
	if to.anchorMissing {
		return k.reaches(id, t, to.file, to.frag)
	}
	return !k.af.broken(id, t)
}

// reaches reports whether a link of the body of an item reaches, after the write, the file and the fragment given.
func (k *keeper) reaches(id string, t store.LinkTarget, file, frag string) bool {
	return linkFile(k.af, id, t) == file && strings.EqualFold(t.Fragment, frag)
}

// reached records a link's destination: a file, its generated doc if any, and the item that owns its heading, if any.
type reached struct {
	file, frag, owner string
	doc               docKey
	isDoc             bool
	anchorMissing     bool
}

// reach finds what a link of the body of the item from reached before the write.
func (k *keeper) reach(from string, t store.LinkTarget) (reached, bool) {
	file := linkFile(k.bf, from, t)
	if file == "" || (t.Path != "" && (!filepath.IsLocal(file) || !k.bf.exists(file))) {
		return reached{}, false
	}
	r := reached{file: file, frag: t.Fragment}
	r.doc, r.isDoc = k.bf.keys[file]
	if t.Fragment == "" || (t.Path != "" && !isMarkdown(file)) {
		return r, true
	}
	r.anchorMissing = k.bf.missingTargetAnchor(from, t)
	if r.anchorMissing {
		return r, t.Path != ""
	}
	r.owner = k.bf.ownerOf(file, t.Fragment)
	return r, true
}

// whereNow updates the file and fragment of what a link reached before the write. It is false when that is gone.
func (k *keeper) whereNow(r reached) (reached, bool) {
	if r.owner != "" {
		owner := k.current(r.owner)
		r.file, r.frag = k.af.places[owner], k.fragNow(r, owner)
		return r, owner != "" && r.file != "" && k.af.hasAnchor(r.file, r.frag)
	}
	if r.isDoc {
		r.file = k.paths[docKey{item: k.current(r.doc.item), file: r.doc.file, module: k.current(r.doc.module)}]
		if r.file == "" {
			return r, false
		}
	} else if !k.af.exists(r.file) {
		return r, false
	}
	return r, r.anchorMissing || r.frag == "" || !isMarkdown(r.file) || k.af.hasAnchor(r.file, r.frag)
}

// fragNow is the fragment, after the write, of the heading or anchor of the item owner that a link reached as r.owner:
// its ID when the link named it, or else the same heading of the item, numbered as it is in its doc now.
func (k *keeper) fragNow(r reached, owner string) string {
	if strings.EqualFold(r.frag, r.owner) {
		return owner
	}
	if i := headingIndex(k.bf.headings[r.owner], r.frag); i >= 0 {
		if j := k.pairs.of(k.bf, k.af, r.owner, owner)[i]; j >= 0 {
			return k.af.headings[owner][j].Anchor
		}
	}
	return r.frag
}

// current gives the ID that an item of the state before has after the write, or "" when it is gone. "" stays "".
func (k *keeper) current(id string) string {
	if id == "" {
		return ""
	}
	holders, err := k.after.Holders(id)
	if err != nil || len(holders) == 0 {
		return ""
	}
	return holders[0].Row.ID
}

// address writes the path, query and fragment from the folder of the item. It can omit the path to a heading in the
// item's own doc when that heading exists. An already missing heading still needs a file to follow on a later move.
func (k *keeper) address(id string, to reached, q string) string {
	if !to.anchorMissing && to.frag != "" && to.file == k.af.places[id] && k.af.docIDs[id] != "" {
		return q + "#" + escapeAddr(to.frag)
	}
	rel, err := filepath.Rel(filepath.FromSlash(path.Clean("./"+k.af.folders[id])), filepath.FromSlash(to.file))
	if err != nil {
		rel = to.file
	}
	out := escapeAddr(filepath.ToSlash(rel)) + q
	if to.frag != "" {
		out += "#" + escapeAddr(to.frag)
	}
	return out
}

// ownerOf finds the item whose heading or anchor a fragment names in a file: in a doc that items write, the one its
// numbered anchors say; elsewhere the item with that ID, or else the first one whose title or body makes that anchor.
func (f files) ownerOf(file, frag string) string {
	if id := f.numberedOwner(file, frag); id != "" {
		return id
	}
	var in []index.Row
	for _, r := range f.rows {
		if f.places[r.ID] != file {
			continue
		}
		if strings.EqualFold(r.ID, frag) {
			return r.ID
		}
		in = append(in, r)
	}
	return f.firstMaking(in, frag)
}

// numberedOwner is the item that an anchor of a doc written by items belongs to, as the doc numbers its headings.
func (f files) numberedOwner(file, frag string) string {
	owners := f.owners[f.pathToDoc[file]]
	if id := owners[frag]; id != "" {
		return id
	}
	return owners[strings.ToLower(frag)]
}

// firstMaking is the first of the items whose title or body makes an anchor.
func (f files) firstMaking(in []index.Row, frag string) string {
	for _, r := range in {
		anchors := store.ExtractAnchors("# " + r.Title + "\n" + f.bodies[r.ID])
		if anchors[frag] || anchors[strings.ToLower(frag)] {
			return r.ID
		}
	}
	return ""
}

// hasAnchor reports whether a file has a heading or an anchor. A file whose anchors cannot be read is taken to have it,
// as check takes it.
func (f files) hasAnchor(file, frag string) bool {
	anchors, known := f.anchorsForPath(file)
	return !known || anchors[frag] || anchors[strings.ToLower(frag)]
}

func isMarkdown(file string) bool {
	ext := strings.ToLower(path.Ext(file))
	return ext == ".md" || ext == ".markdown"
}

// queryOf is what follows a ? in the path of an address, which a kept link keeps.
func queryOf(addr string) string {
	p, _, _ := strings.Cut(addr, "#")
	if i := strings.IndexByte(p, '?'); i >= 0 {
		return p[i:]
	}
	return ""
}

// escapeAddr writes the characters that would end the address of a Markdown link as escapes.
var escapeAddr = strings.NewReplacer(" ", "%20", "(", "%28", ")", "%29", "<", "%3C", ">", "%3E").Replace
