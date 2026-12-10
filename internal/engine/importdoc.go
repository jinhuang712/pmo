package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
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
	out.RemovedPlanDocs = s.applied.RemovedPlanDocs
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
	data, err := os.ReadFile(filepath.Clean(abs))
	if err != nil {
		return "", "", fail("%v", err)
	}
	if generated(abs) {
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
	if err := e.importSections(m, x, d, doc, used); err != nil {
		return "", 0, nil, err
	}
	return id, len(doc.sections), doc.notes, nil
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
		return "", fail("%v; pass --id <id> with another name", err)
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
		return fail("%v; the lead of the doc cannot get that ID, so nothing was imported", err)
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
		return "", fail("--in: %v", err)
	}
	return id, nil
}

// importSections adds the sections of a doc, nested as the headings are. A heading that skips levels
// is put under the nearest section above it that is shallower.
func (e *Engine) importSections(m *store.Model, x *index.Index, d *store.Item, doc mdDoc, used map[string]bool) error {
	kind := e.p.KindOfRole(preset.RoleSection)
	type open struct {
		level int
		id    string
	}
	var stack []open
	for _, s := range doc.sections {
		for len(stack) > 0 && stack[len(stack)-1].level >= s.level {
			stack = stack[:len(stack)-1]
		}
		parent := d.ID
		if len(stack) > 0 {
			parent = stack[len(stack)-1].id
		}
		id, err := sectionID(x, d.ID, s.title, used)
		if err != nil {
			return err
		}
		it := &store.Item{ID: id, Kind: kind, Title: s.title, Parent: parent, Body: s.body}
		if it.Rank, err = rankFor(m, parent, "", placement{mode: "last"}); err != nil {
			return err
		}
		m.Put(it)
		stack = append(stack, open{s.level, id})
	}
	return nil
}

// sectionID makes the ID of a section: the ID of its doc, a hyphen and the words of its title, cut at a word
// to the length of an ID. A later section that would get the same ID gets -2, -3 and so on. It fails, naming the
// holder, when an item of the store has the ID.
func sectionID(x *index.Index, docID, title string, used map[string]bool) (string, error) {
	words := store.Words(title)
	if words == "" {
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
			return "", fail("%v; the section %q cannot get that ID, so nothing was imported", err, title)
		}
		return id, nil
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
