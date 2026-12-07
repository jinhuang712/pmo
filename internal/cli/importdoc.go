package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
)

// importSpec is what import was asked to make.
type importSpec struct {
	file   string // the path of the file as the store sees it
	text   string
	id     string // the ID asked for, or ""
	module string // the module asked for, or ""
}

func (c *call) importDoc() error {
	var sp importSpec
	c.flags()
	c.fs.StringVar(&sp.id, "id", "", "the ID of the doc; by default it is made from the file name")
	c.fs.StringVar(&sp.module, "in", "", "put the doc under this module")
	pos, err := c.parse()
	if err != nil {
		return err
	}
	if err := c.need(pos, 1, 1, "<file>"); err != nil {
		return err
	}
	if sp.file, sp.text, err = c.readDocFile(pos[0]); err != nil {
		return err
	}
	var id string
	var sections int
	after, err := c.mutateChange(change{allowFile: sp.file, fn: func(m *store.Model, x *index.Index) error {
		var err error
		id, sections, err = c.importInto(m, x, sp)
		return err
	}})
	if err != nil {
		return err
	}
	after.Close()
	if c.json {
		return c.printJSON(map[string]any{"id": id, "sections": sections, "path": sp.file})
	}
	c.printf("%s  %d sections  %s\n", id, sections, sp.file)
	return nil
}

// readDocFile reads the file and says where it is, as a path from the store. A generated doc is refused.
func (c *call) readDocFile(arg string) (rel, text string, err error) {
	abs := arg
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(c.workDir(), arg)
	}
	storePath, err := c.storePath()
	if err != nil {
		return "", "", err
	}
	rel, err = filepath.Rel(filepath.Dir(storePath), abs)
	if err != nil || !store.ValidPath(filepath.ToSlash(rel)) {
		return "", "", fail("%s is not a file under the folder of the store", arg)
	}
	data, err := os.ReadFile(filepath.Clean(abs))
	if err != nil {
		return "", "", fail("%v", err)
	}
	if generated(abs) {
		return "", "", fail("%s is already a generated doc; change its items with pmo", arg)
	}
	return filepath.ToSlash(rel), string(data), nil
}

// importInto makes the doc item and a section item for each heading.
func (c *call) importInto(m *store.Model, x *index.Index, sp importSpec) (string, int, error) {
	base := strings.TrimSuffix(filepath.Base(sp.file), filepath.Ext(sp.file))
	doc := parseMarkdown(sp.text, base)
	docID := sp.id
	if docID == "" {
		var ok bool
		if docID, ok = store.Slug(base); !ok {
			return "", 0, fail("no ID can be made from the file name %q; pass --id <id> (%s)", base, store.IDRules)
		}
	} else if !store.ValidID(docID) {
		return "", 0, fail("--id %q: %s", docID, store.IDRules)
	}
	if err := checkFree(x, docID, ""); err != nil {
		return "", 0, fail("%v; pass --id <id> with another name", err)
	}
	if len(docID) > maxDocIDForSections {
		return "", 0, fail("the ID %q is too long to make IDs for its sections; pass a shorter --id", docID)
	}
	parent, err := c.importParent(x, sp.module)
	if err != nil {
		return "", 0, err
	}
	d := &store.Item{ID: docID, Kind: c.p.KindOfRole(preset.RoleDoc), Title: doc.title, Path: sp.file, Body: doc.body, Parent: parent}
	if d.Rank, err = rankFor(m, parent, "", placement{mode: "last"}); err != nil {
		return "", 0, err
	}
	m.Put(d)
	if err := c.importSections(m, x, d, doc); err != nil {
		return "", 0, err
	}
	return docID, len(doc.sections), nil
}

// maxDocIDForSections leaves room for a hyphen, a word and a counter after the ID of a doc.
const maxDocIDForSections = 32

func (c *call) importParent(x *index.Index, module string) (string, error) {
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
func (c *call) importSections(m *store.Model, x *index.Index, d *store.Item, doc mdDoc) error {
	used := map[string]bool{d.ID: true}
	kind := c.p.KindOfRole(preset.RoleSection)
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
		id := cutKeeping(base, store.MaxIDLen-len(suffix), len(docID)+1) + suffix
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
	cut := store.CutAtWord(id, limit)
	if len(cut) > keep {
		return cut
	}
	return strings.TrimRight(id[:min(limit, len(id))], "-")
}
