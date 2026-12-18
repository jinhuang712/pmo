package engine

import (
	"fmt"
	"net/url"
	"path"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/render"
	"github.com/jinhuang712/pmo/internal/store"
)

// Import is a Markdown file to make a doc item of, with a section item for each heading.
type Import struct {
	// File is named from the work folder, and must lie under the folder of the store.
	File string
	// ID is the ID of the doc; by default it is made from the file name.
	ID string
	// In is the module to put the doc under.
	In string
}

// Imported is the doc that an import made.
type Imported struct {
	ID       string
	Sections int
	// Path is the path of the file from the store.
	Path string
	// Notes say what was changed to fit a doc, such as a second heading of level 1 that became a section.
	Notes []string
	// RemovedPlanDocs are the docs of the plan that an older pmo wrote and that this write removed.
	RemovedPlanDocs []string
	// DocsForVersion are the docs written again only because this pmo writes them otherwise than an older one.
	DocsForVersion []DocResult
}

// importSpec is what import was asked to make.
type importSpec struct {
	file   string // the path of the file as the store sees it
	text   string
	id     string // the ID asked for, or ""
	module string // the module asked for, or ""
}

// Import makes a doc item of a Markdown file. A file that pmo wrote is refused, and so is one whose items cannot all get an ID.
func (e *Engine) Import(q Import) (*Imported, error) {
	sp := importSpec{id: q.ID, module: q.In}
	var err error
	if sp.file, sp.text, err = e.readDocFile(q.File); err != nil {
		return nil, err
	}
	out := &Imported{Path: sp.file}
	s := &session{e: e}
	after, err := s.mutate(mutation{allowFile: sp.file, fn: func(m *store.Model, x *index.Index) error {
		var err error
		out.ID, out.Sections, out.Notes, err = e.importInto(m, x, sp)
		return err
	}})
	out.RemovedPlanDocs, out.DocsForVersion = s.applied.RemovedPlanDocs, s.applied.DocsForVersion
	if err != nil {
		return out, err
	}
	after.Close()
	return out, nil
}

// readDocFile reads the file and says where it is, as a path from the store. A generated doc is refused.
func (e *Engine) readDocFile(arg string) (rel, text string, err error) {
	abs, rel, err := e.underStore(arg)
	if err != nil {
		return "", "", err
	}
	data, err := ImportLimit.ReadFile(abs, arg)
	if err != nil {
		return "", "", err
	}
	if render.IsGenerated(data) {
		return "", "", fail("%s is already a generated doc; change its items with pmo", arg)
	}
	return rel, string(data), nil
}

// importInto makes the doc or page item, a lead when the file has text before its title, and a section item for each heading.
func (e *Engine) importInto(m *store.Model, x *index.Index, sp importSpec) (id string, sections int, notes []string, err error) {
	base := strings.TrimSuffix(filepath.Base(sp.file), filepath.Ext(sp.file))
	doc := parseMarkdown(sp.text, base)
	if id, err = e.importID(x, sp.id, base); err != nil {
		return "", 0, nil, err
	}
	parent, err := e.importParent(x, sp.module)
	if err != nil {
		return "", 0, nil, err
	}
	role := preset.RoleDoc
	if doc.page {
		role = preset.RolePage
	}
	d := &store.Item{ID: id, Kind: e.p.KindOfRole(role), Title: doc.title, Path: sp.file, Body: doc.body, Parent: parent}
	if d.Rank, err = rankFor(m, parent, "", placement{mode: "last"}); err != nil {
		return "", 0, nil, err
	}
	m.Put(d)
	used := map[string]bool{id: true}
	if doc.lead != "" {
		if err := e.importLead(m, x, d, doc.lead, used); err != nil {
			return "", 0, nil, err
		}
	}
	fallback, err := e.importSections(m, x, d, doc, used)
	if err != nil {
		return "", 0, nil, err
	}
	if fallback > 0 {
		doc.notes = append(doc.notes, fmt.Sprintf("%d heading(s) had no letters or digits and received fallback IDs (%s-section...); use pmo rename <id> <new-id> to customize", fallback, d.ID))
	}
	e.rewriteImportedAnchors(m, sp.file, d.ID)
	return id, len(doc.sections), doc.notes, nil
}

type anchorTarget struct {
	id, title string
}

func (e *Engine) rewriteImportedAnchors(m *store.Model, curDocPath, curDocID string) {
	targets := e.buildImportAnchorTargets(m)
	docDir := path.Dir(curDocPath)
	curDoc := m.Items[curDocID]
	var ids []string
	ids = append(ids, curDocID)
	if leadID := curDocID + "-lead"; m.Items[leadID] != nil {
		ids = append(ids, leadID)
	}
	for _, id := range m.IDs() {
		if ownerDoc(e.p, m, m.Items[id].Parent) == curDocID {
			ids = append(ids, id)
		}
	}
	for _, id := range ids {
		it := m.Items[id]
		if it == nil || it.Body == "" || curDoc == nil {
			continue
		}
		it.Body = rewriteItemAnchorLinks(it.Body, curDocPath, docDir, targets)
	}
}

func (e *Engine) buildImportAnchorTargets(m *store.Model) map[string]anchorTarget {
	out := map[string]anchorTarget{}
	for _, id := range m.IDs() {
		doc := m.Items[id]
		k, ok := e.p.Kind(doc.Kind)
		if !ok || !k.IsDocFile() || doc.Path == "" {
			continue
		}
		e.collectDocAnchors(m, doc, out)
	}
	return out
}

// collectDocAnchors gives the anchors of the sections of a doc, each to be written as the ID of its section, which the
// rendered doc gives each section. The heading of the title of the doc is left out: the rendered doc keeps that heading
// and gives it no anchor of the doc's ID, so a link to it stays as it is written.
func (e *Engine) collectDocAnchors(m *store.Model, doc *store.Item, out map[string]anchorTarget) {
	var secs []*store.Item
	e.walkDocSections(m, doc.ID, &secs)
	titles := make([]string, len(secs))
	for i, s := range secs {
		titles[i] = s.Title
	}
	for i, a := range store.UniqueGitHubAnchors(titles) {
		if a != "" {
			out[doc.Path+"#"+a] = anchorTarget{secs[i].ID, secs[i].Title}
		}
	}
}

func (e *Engine) walkDocSections(m *store.Model, parent string, out *[]*store.Item) {
	secKind := e.p.KindOfRole(preset.RoleSection)
	var kids []*store.Item
	for _, s := range siblingsOf(m, parent, "") {
		if s.Kind == secKind {
			kids = append(kids, s)
		}
	}
	for _, s := range kids {
		*out = append(*out, s)
		e.walkDocSections(m, s.ID, out)
	}
}

func rewriteItemAnchorLinks(body, curDocPath, docDir string, targets map[string]anchorTarget) string {
	return store.MapMarkdownLinks(body, func(label, addr string) (string, bool) {
		return rewriteOneAnchorLink(label, addr, curDocPath, docDir, targets)
	})
}

func rewriteOneAnchorLink(label, addr, curDocPath, docDir string, targets map[string]anchorTarget) (string, bool) {
	if strings.HasPrefix(addr, "/") || strings.Contains(addr, ":") {
		return "", false
	}
	rawPath, frag, hasFrag := strings.Cut(addr, "#")
	if !hasFrag || frag == "" {
		return "", false
	}
	cleanPath, _, _ := strings.Cut(rawPath, "?")
	target, ok := lookupAnchorTarget(cleanPath, frag, curDocPath, docDir, targets)
	if !ok {
		return "", false
	}
	if strings.EqualFold(strings.TrimSpace(label), strings.TrimSpace(target.title)) {
		return "[[" + target.id + "]]", true
	}
	return "[" + label + "](" + cleanPath + "#" + target.id + ")", true
}

func lookupAnchorTarget(cleanPath, frag, curDocPath, docDir string, targets map[string]anchorTarget) (anchorTarget, bool) {
	resolved := curDocPath
	if cleanPath != "" {
		unescPath, _ := url.PathUnescape(cleanPath)
		resolved = path.Clean(path.Join(docDir, unescPath))
	}
	unescFrag, _ := url.PathUnescape(frag)
	if t, ok := targets[resolved+"#"+unescFrag]; ok {
		return t, true
	}
	t, ok := targets[resolved+"#"+strings.ToLower(unescFrag)]
	return t, ok
}

// importID takes the ID asked for, or makes one from the file name, and checks that it is free.
func (e *Engine) importID(x *index.Index, given, base string) (string, error) {
	id := given
	if id == "" {
		var ok bool
		if id, ok = store.Slug(base); !ok {
			return "", fail("no ID can be made from the file name %q; pass --id <id> (%s)", base, store.IDRules)
		}
	} else if !store.ValidID(id) {
		return "", fail("--id %q: %s", id, store.IDRules)
	}
	if err := checkFree(x, id, ""); err != nil {
		return "", fail("%w; pass --id <id> with another name", err)
	}
	if utf8.RuneCountInString(id) > maxDocIDForSections {
		return "", fail("the ID %q is too long to make IDs for its sections; pass a shorter --id", id)
	}
	return id, nil
}

// importLead adds the lead of a doc: the text before its title.
func (e *Engine) importLead(m *store.Model, x *index.Index, d *store.Item, text string, used map[string]bool) error {
	id := d.ID + "-lead"
	if err := checkFree(x, id, ""); err != nil {
		return fail("%w; the lead of the doc cannot get that ID, so nothing was imported", err)
	}
	used[id] = true
	lead := &store.Item{ID: id, Kind: e.p.KindOfRole(preset.RoleLead), Title: LeadTitle, Parent: d.ID, Body: text}
	var err error
	if lead.Rank, err = rankFor(m, d.ID, "", placement{mode: "last"}); err != nil {
		return err
	}
	m.Put(lead)
	return nil
}

// LeadTitle is the title of a lead that was not given one.
const LeadTitle = "Lead"

// maxDocIDForSections leaves room for a hyphen, a word and a counter after the ID of a doc.
const maxDocIDForSections = 32

func (e *Engine) importParent(x *index.Index, module string) (string, error) {
	if module == "" {
		return "", nil
	}
	id, err := x.Resolve(module)
	if err != nil {
		return "", fail("--in: %w", err)
	}
	return id, nil
}

type openSection struct {
	level int
	id    string
}

// importSections adds the sections of a doc, nested as the headings are. A heading that skips levels
// is put under the nearest section above it that is shallower.
func (e *Engine) importSections(m *store.Model, x *index.Index, d *store.Item, doc mdDoc, used map[string]bool) (int, error) {
	adder := sectionAdder{m: m, x: x, kind: e.p.KindOfRole(preset.RoleSection), docID: d.ID, used: used}
	var stack []openSection
	fallback := 0
	for _, s := range doc.sections {
		stack = trimSectionStack(stack, s.level)
		parent := d.ID
		if len(stack) > 0 {
			parent = stack[len(stack)-1].id
		}
		id, fb, err := adder.add(parent, s)
		if err != nil {
			return 0, err
		}
		if fb {
			fallback++
		}
		stack = append(stack, openSection{s.level, id})
	}
	return fallback, nil
}

type sectionAdder struct {
	m     *store.Model
	x     *index.Index
	kind  string
	docID string
	used  map[string]bool
}

func trimSectionStack(stack []openSection, level int) []openSection {
	for len(stack) > 0 && stack[len(stack)-1].level >= level {
		stack = stack[:len(stack)-1]
	}
	return stack
}

func (a sectionAdder) add(parent string, s mdSection) (string, bool, error) {
	id, fb, err := sectionID(a.x, a.docID, s.title, a.used)
	if err != nil {
		return "", false, err
	}
	rank, err := rankFor(a.m, parent, "", placement{mode: "last"})
	if err != nil {
		return "", false, err
	}
	a.m.Put(&store.Item{ID: id, Kind: a.kind, Title: s.title, Parent: parent, Rank: rank, Body: s.body})
	return id, fb, nil
}

// sectionID makes the ID of a section: the ID of its doc, a hyphen and the words of its title, cut at a word
// to the length of an ID. Headings with no letters or digits fall back to "section", and a later section that
// would get the same ID gets -2, -3 and so on. It fails, naming the holder, when an item of the store has the ID.
func sectionID(x *index.Index, docID, title string, used map[string]bool) (string, bool, error) {
	words := store.Words(title)
	fallback := words == ""
	if fallback {
		words = "section"
	}
	base := docID + "-" + words
	for n := 1; ; n++ {
		suffix := ""
		if n > 1 {
			suffix = fmt.Sprintf("-%d", n)
		}
		id := cutKeeping(base, store.MaxIDLen-utf8.RuneCountInString(suffix), utf8.RuneCountInString(docID)+1) + suffix
		if used[id] {
			continue
		}
		used[id] = true
		if err := checkFree(x, id, ""); err != nil {
			return "", false, fail("%w; the section %q cannot get that ID, so nothing was imported", err, title)
		}
		return id, fallback, nil
	}
}

// cutKeeping cuts an ID at a word to at most limit characters, and keeps more than the keep characters at its start.
func cutKeeping(id string, limit, keep int) string {
	if limit <= 0 {
		return ""
	}
	cut := store.CutAtWord(id, limit)
	if utf8.RuneCountInString(cut) > keep {
		return cut
	}
	rs := []rune(id)
	return strings.TrimRight(string(rs[:min(limit, len(rs))]), "-")
}

// LeadKind is the kind of the lead of a doc: the text before its title.
func (e *Engine) LeadKind() string { return e.p.KindOfRole(preset.RoleLead) }
