package cli

import (
	"fmt"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
)

// placeFlags are the flags that say where an item goes.
type placeFlags struct {
	in, before, after string
	first, last, root bool
}

func (c *call) addPlaceFlags(pf *placeFlags) {
	c.fs.StringVar(&pf.in, "in", "", "put it under this item")
	c.fs.StringVar(&pf.before, "before", "", "put it before this sibling")
	c.fs.StringVar(&pf.after, "after", "", "put it after this sibling")
}

func (c *call) addMoveFlags(pf *placeFlags) {
	c.fs.BoolVar(&pf.first, "first", false, "put it first among its siblings")
	c.fs.BoolVar(&pf.last, "last", false, "put it last among its siblings")
	c.fs.BoolVar(&pf.root, "root", false, "give it no parent")
}

// check refuses flags that contradict each other.
func (pf *placeFlags) check(name string) error {
	n := 0
	for _, set := range []bool{pf.before != "", pf.after != "", pf.first, pf.last} {
		if set {
			n++
		}
	}
	if n > 1 {
		return usageErr("%s: give only one of --before, --after, --first and --last", name)
	}
	if pf.root && pf.in != "" {
		return usageErr("%s: --root and --in contradict each other", name)
	}
	return nil
}

// resolve turns the flags into a parent and a placement. current is the parent
// the item has now: "" for a new item.
func (pf *placeFlags) resolve(x *index.Index, m *store.Model, current string) (string, placement, error) {
	parent := current
	if pf.root {
		parent = ""
	}
	if pf.in != "" {
		id, err := x.Resolve(pf.in)
		if err != nil {
			return "", placement{}, fail("--in: %v", err)
		}
		parent = id
	}
	switch {
	case pf.first:
		return parent, placement{mode: "first"}, nil
	case pf.before != "":
		return pf.nextTo(x, m, "before", pf.before, parent)
	case pf.after != "":
		return pf.nextTo(x, m, "after", pf.after, parent)
	}
	return parent, placement{mode: "last"}, nil
}

// nextTo places an item next to a sibling. The sibling sets the parent, and --in, when given, must agree.
func (pf *placeFlags) nextTo(x *index.Index, m *store.Model, mode, ref, parent string) (string, placement, error) {
	id, err := x.Resolve(ref)
	if err != nil {
		return "", placement{}, fail("--%s: %v", mode, err)
	}
	sibParent := effectiveParent(m, m.Items[id])
	if pf.in != "" && sibParent != parent {
		return "", placement{}, fail("--%s %s is not under the item given with --in", mode, id)
	}
	return sibParent, placement{mode: mode, sibling: id}, nil
}

// addSpec is what add was asked to make.
type addSpec struct {
	kind, title, body         string
	status, priority, summary string
	class, effort, proof      string
	tags                      stringList
	bodyFlag, id, path        string
	place                     placeFlags
}

func planAdd(c *call) (*step, error) {
	var sp addSpec
	c.flags()
	c.fs.StringVar(&sp.status, "status", "", "status of the item")
	c.fs.StringVar(&sp.priority, "priority", "", "priority of the item")
	c.fs.StringVar(&sp.class, "class", "", "class of the item: what it is worth")
	c.fs.StringVar(&sp.effort, "effort", "", "effort of the item: how large the work is")
	c.fs.StringVar(&sp.proof, "proof", "", "what proved the item")
	c.fs.Var(&sp.tags, "tag", "a tag of the item; the flag may repeat")
	c.fs.StringVar(&sp.summary, "summary", "", "summary of the item")
	c.fs.StringVar(&sp.bodyFlag, "body", "", "body: - for stdin or @<file>")
	c.fs.StringVar(&sp.id, "id", "", "the ID of the item; by default it is made from the title")
	c.fs.StringVar(&sp.path, "path", "", "where a module or a doc is written, relative to the store")
	c.addPlaceFlags(&sp.place)
	pos, err := c.parse()
	if err != nil {
		return nil, err
	}
	if len(pos) == 1 && pos[0] == c.p.KindOfRole(preset.RoleLead) {
		pos = append(pos, leadTitle)
	}
	if err := c.need(pos, 2, -1, "<kind> <title>"); err != nil {
		return nil, err
	}
	if err := sp.place.check("add"); err != nil {
		return nil, err
	}
	sp.kind, sp.title = pos[0], strings.Join(pos[1:], " ")
	if sp.bodyFlag != "" {
		if sp.body, err = c.readBody(sp.bodyFlag); err != nil {
			return nil, err
		}
	}
	var id string
	return &step{
		apply: func(m *store.Model, x *index.Index) error {
			var err error
			id, err = c.addItem(m, x, sp)
			return err
		},
		show: itemLine(&id),
	}, nil
}

func (c *call) addItem(m *store.Model, x *index.Index, sp addSpec) (string, error) {
	parent, at, err := sp.place.resolve(x, m, "")
	if err != nil {
		return "", err
	}
	it, err := c.newItem(m, x, sp, parent)
	if err != nil {
		return "", err
	}
	if it.Body, err = resolveRefs(x, sp.body); err != nil {
		return "", err
	}
	it.Parent = parent
	if it.Rank, err = rankFor(m, parent, "", at); err != nil {
		return "", err
	}
	m.Put(it)
	return it.ID, nil
}

// newItem makes the item that add was asked for, without its place and its body.
func (c *call) newItem(m *store.Model, x *index.Index, sp addSpec, parent string) (*store.Item, error) {
	title, err := store.CleanValue("title", sp.title)
	if err != nil || title == "" {
		return nil, fail("the title must be one line and not empty")
	}
	id, err := c.chooseItemID(m, x, sp, title, parent)
	if err != nil {
		return nil, err
	}
	it := &store.Item{ID: id, Kind: sp.kind, Title: title}
	if c.p.HasStatus(sp.kind) {
		it.Status = c.p.FirstStatus()
	}
	for _, f := range []struct{ name, val string }{{"status", sp.status}, {"priority", sp.priority}, {"class", sp.class}, {"effort", sp.effort}, {"proof", sp.proof}, {"summary", sp.summary}, {"path", sp.path}} {
		if f.val == "" {
			continue
		}
		if err := assign(it, f.name, f.val); err != nil {
			return nil, err
		}
	}
	tags, err := cleanTags(sp.tags)
	if err != nil {
		return nil, err
	}
	it.Tags = tags
	return it, nil
}

// cleanTags checks tags and sorts them. A leading # is dropped, since that is how a tag is written in a doc.
func cleanTags(in []string) ([]string, error) {
	var out []string
	for _, t := range in {
		t = strings.TrimPrefix(strings.TrimSpace(t), "#")
		if !store.ValidID(t) {
			return nil, fail("tag %q: a tag follows the rules of an ID: %s", t, store.IDRules)
		}
		if !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	slices.Sort(out)
	return out, nil
}

// fieldOf names the field of an item that set may change, and says whether it is required.
func fieldOf(it *store.Item, field string) (dst *string, required bool, ok bool) {
	switch field {
	case "title":
		return &it.Title, true, true
	case "summary":
		return &it.Summary, false, true
	case "status":
		return &it.Status, false, true
	case "proof":
		return &it.Proof, false, true
	case "path":
		return &it.Path, false, true
	case "priority":
		return &it.Priority, false, true
	case "class":
		return &it.Class, false, true
	case "effort":
		return &it.Effort, false, true
	case "kind":
		return &it.Kind, true, true
	}
	return nil, false, false
}

// assign sets one of the fields that set may change. An empty value removes a field that is not required.
func assign(it *store.Item, field, value string) error {
	value, err := store.CleanValue(field, value)
	if err != nil {
		return fail("%v", err)
	}
	if field == "path" && value != "" {
		clean, ok := store.CleanPath(value)
		if !ok {
			return fail("path %q: %s", value, store.PathRules)
		}
		value = clean
	}
	dst, required, ok := fieldOf(it, field)
	if !ok {
		return usageErr("%q cannot be set; set changes title, summary, status, proof, priority, class, effort, path and kind (use move for the place)", field)
	}
	if value == "" && required {
		return fail("%s is required and cannot be empty", field)
	}
	*dst = value
	return nil
}

// setSpec is what set was asked to change.
type setSpec struct {
	ref      string
	assigns  [][2]string
	bodyFlag string
	body     string
}

func planSet(c *call) (*step, error) {
	var sp setSpec
	c.flags()
	c.fs.StringVar(&sp.bodyFlag, "body", "", "replace the body: - for stdin or @<file>")
	pos, err := c.parse()
	if err != nil {
		return nil, err
	}
	if err := c.need(pos, 1, -1, "<id> <field>=<value>... or --body"); err != nil {
		return nil, err
	}
	if len(pos) == 1 && sp.bodyFlag == "" {
		return nil, usageErr("set: nothing to change; give <field>=<value> or --body")
	}
	sp.ref = pos[0]
	if sp.assigns, err = parseAssigns(pos[1:]); err != nil {
		return nil, err
	}
	if sp.bodyFlag != "" {
		if sp.body, err = c.readBody(sp.bodyFlag); err != nil {
			return nil, err
		}
	}
	var id string
	return &step{
		apply: func(m *store.Model, x *index.Index) error {
			var err error
			id, err = c.applySet(m, x, sp)
			return err
		},
		show: itemLine(&id),
	}, nil
}

func (c *call) applySet(m *store.Model, x *index.Index, sp setSpec) (string, error) {
	id, err := x.Resolve(sp.ref)
	if err != nil {
		return "", fail("%v", err)
	}
	it := m.Items[id]
	was := *it
	for _, a := range sp.assigns {
		if err := assign(it, a[0], a[1]); err != nil {
			return "", err
		}
	}
	followStatus(c.p, it, was)
	if sp.bodyFlag != "" {
		if it.Body, err = resolveRefs(x, sp.body); err != nil {
			return "", err
		}
	}
	return id, nil
}

// followStatus keeps the fields that depend on the status in step with it. An item that goes beside the main line keeps
// the stage it left, and one that comes back drops it. Work that is taken up again is no longer proven, so its old proof goes.
func followStatus(p *preset.Preset, it *store.Item, was store.Item) {
	switch {
	case !p.IsSide(it.Status):
		it.From = ""
	case it.From == "" && !p.IsSide(was.Status):
		it.From = was.Status
	}
	reopened := was.Status == p.DoneStatus && it.Status != p.DoneStatus && !p.IsSide(it.Status)
	if reopened && it.Proof == was.Proof {
		it.Proof = ""
	}
}

func parseAssigns(words []string) ([][2]string, error) {
	var out [][2]string
	for _, w := range words {
		field, value, ok := strings.Cut(w, "=")
		if !ok || field == "" {
			return nil, usageErr("set: expected <field>=<value>, found %q", w)
		}
		out = append(out, [2]string{field, value})
	}
	return out, nil
}

// chooseItemID gives an item its ID. A section and a lead get the ID of their doc in front, as import gives it,
// and a lead is always named for its doc, since a doc has one.
func (c *call) chooseItemID(m *store.Model, x *index.Index, sp addSpec, title, parent string) (string, error) {
	k, _ := c.p.Kind(sp.kind)
	owner := ownerDoc(c.p, m, parent)
	if sp.id != "" || owner == "" || (k.Role != preset.RoleSection && k.Role != preset.RoleLead) {
		return chooseID(x, title, sp.id)
	}
	word := store.Words(title)
	if k.Role == preset.RoleLead {
		if have := leadOf(m, sp.kind, parent); have != "" {
			return "", fail("%s has one lead, %s, and a doc has at most one", parent, have)
		}
		word = leadWord
	}
	id := cutKeeping(owner+"-"+word, store.MaxIDLen, len(owner)+1)
	if word == "" || !store.ValidID(id) {
		return "", fail("no ID can be made from the title %q; pass --id <id> (%s)", title, store.IDRules)
	}
	if err := checkFree(x, id, ""); err != nil {
		return "", fail("%v; pass --id <id> with another name", err)
	}
	return id, nil
}

// leadOf finds the lead that a doc has, by the kind of leads, or "" when it has none.
func leadOf(m *store.Model, kind, parent string) string {
	for _, id := range m.IDs() {
		if it := m.Items[id]; it.Kind == kind && it.Parent == parent {
			return id
		}
	}
	return ""
}

// leadWord is the word that names the lead of a doc in its ID.
const leadWord = "lead"

// ownerDoc finds the doc or page that an item with this parent is in, or "" when it is in none.
func ownerDoc(p *preset.Preset, m *store.Model, parent string) string {
	seen := map[string]bool{}
	for id := parent; id != "" && !seen[id]; {
		seen[id] = true
		it, ok := m.Items[id]
		if !ok {
			return ""
		}
		if k, ok := p.Kind(it.Kind); ok && k.IsDocFile() {
			return id
		}
		id = it.Parent
	}
	return ""
}

// chooseID takes the ID the writer gave, or makes one from the title. It never
// changes a name to make it fit: when the ID cannot be had, the writer is asked for one.
func chooseID(x *index.Index, title, given string) (string, error) {
	id := given
	if given == "" {
		var ok bool
		if id, ok = store.Slug(title); !ok {
			return "", fail("no ID can be made from the title %q; pass --id <id> (%s)", title, store.IDRules)
		}
	} else if !store.ValidID(given) {
		return "", fail("--id %q: %s", given, store.IDRules)
	}
	if err := checkFree(x, id, ""); err != nil {
		return "", fail("%v; pass --id <id> with another name", err)
	}
	return id, nil
}

// checkFree fails, naming the holder, when an item other than self has the ID, now or formerly.
func checkFree(x *index.Index, id, self string) error {
	held, err := x.Holders(id)
	if err != nil {
		return err
	}
	for _, h := range held {
		switch {
		case h.Row.ID == self && h.Former:
			continue
		case h.Former:
			return fmt.Errorf("the ID %q is a former ID of %q (%s)", id, h.Row.Title, h.Row.ID)
		case h.Row.ID == self:
			return fmt.Errorf("the ID %q is already the ID of this item", id)
		}
		return fmt.Errorf("the ID %q is taken by %q (%s)", id, h.Row.Title, h.Row.ID)
	}
	return nil
}
