package engine

import (
	"fmt"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
)

// Place says where an item goes. With none of its fields set, an item goes last under the parent it has, or at the root.
type Place struct {
	// In is the item to put it under.
	In string
	// Before and After name a sibling to put it next to.
	Before, After string
	// First and Last put it first or last among its siblings.
	First, Last bool
	// Root gives it no parent.
	Root bool
}

// resolve turns the flags into a parent and a placement. current is the parent
// the item has now: "" for a new item.
func (pf *Place) resolve(x *index.Index, m *store.Model, current string) (string, placement, error) {
	parent := current
	if pf.Root {
		parent = ""
	}
	if pf.In != "" {
		id, err := x.Resolve(pf.In)
		if err != nil {
			return "", placement{}, fail("--in: %w", err)
		}
		parent = id
	}
	switch {
	case pf.First:
		return parent, placement{mode: "first"}, nil
	case pf.Before != "":
		return pf.nextTo(x, m, "before", pf.Before, parent)
	case pf.After != "":
		return pf.nextTo(x, m, "after", pf.After, parent)
	}
	return parent, placement{mode: "last"}, nil
}

// nextTo places an item next to a sibling. The sibling sets the parent, and --in, when given, must agree.
func (pf *Place) nextTo(x *index.Index, m *store.Model, mode, ref, parent string) (string, placement, error) {
	id, err := x.Resolve(ref)
	if err != nil {
		return "", placement{}, fail("--%s: %w", mode, err)
	}
	sibParent := effectiveParent(m, m.Items[id])
	if pf.In != "" && sibParent != parent {
		return "", placement{}, fail("--%s %s is not under the item given with --in", mode, id)
	}
	return sibParent, placement{mode: mode, sibling: id}, nil
}

// Add makes an item. Its result is the Row of the new item.
type Add struct {
	Kind, Title               string
	Status, Priority, Summary string
	Class, Effort, Proof      string
	Note                      string
	Target, Value, Result     string
	Tags, Scopes, On          []string
	Body                      string
	// ID is the ID to give; by default it is made from the title.
	ID string
	// Path is where a module or a doc is written, relative to the store.
	Path  string
	Place Place
}

func (a Add) guarded() bool { return true }

func (a Add) apply(s *session, m *store.Model, x *index.Index) (outcome, error) {
	id, err := s.addItem(m, x, a)
	if err != nil {
		return nil, err
	}
	s.added = append(s.added, id)
	return func(after *index.Index) (any, error) { return rowOf(after, id) }, nil
}

func (s *session) addItem(m *store.Model, x *index.Index, sp Add) (string, error) {
	e := s.e
	parent, at, err := sp.Place.resolve(x, m, "")
	if err != nil {
		return "", err
	}
	it, err := e.newItem(m, x, sp, parent)
	if err != nil {
		return "", err
	}
	if it.Body, err = s.refs(x, it.ID, store.NormalizeBody(sp.Body)); err != nil {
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
func (e *Engine) newItem(m *store.Model, x *index.Index, sp Add, parent string) (*store.Item, error) {
	title, err := store.CleanValue("title", sp.Title)
	if err != nil || title == "" {
		return nil, fail("the title must be one line and not empty")
	}
	id, err := e.chooseItemID(m, x, sp, title, parent)
	if err != nil {
		return nil, err
	}
	it := &store.Item{ID: id, Kind: sp.Kind, Title: title}
	if e.p.HasStatus(sp.Kind) {
		it.Status = e.p.FirstStatus()
	}
	if err := assignInitialFields(it, sp); err != nil {
		return nil, err
	}
	if err := setInitialLists(it, sp); err != nil {
		return nil, err
	}
	return it, nil
}

func assignInitialFields(it *store.Item, sp Add) error {
	for _, f := range []struct{ name, val string }{
		{"status", sp.Status},
		{"priority", sp.Priority},
		{"class", sp.Class},
		{"effort", sp.Effort},
		{"proof", sp.Proof},
		{"note", sp.Note},
		{"target", sp.Target},
		{"value", sp.Value},
		{"result", sp.Result},
		{"summary", sp.Summary},
		{"path", sp.Path},
	} {
		if f.val == "" {
			continue
		}
		if err := assign(it, f.name, f.val); err != nil {
			return err
		}
	}
	return nil
}

func setInitialLists(it *store.Item, sp Add) (err error) {
	if it.Tags, err = CleanTags(sp.Tags); err != nil {
		return err
	}
	if it.Scopes, err = CleanScopes(sp.Scopes); err != nil {
		return err
	}
	it.On, err = CleanOn(sp.On)
	return err
}

// CleanOn validates, deduplicates, and sorts standing target kinds for a taskset.
func CleanOn(in []string) ([]string, error) {
	return cleanCommaList(in, func(part string) (string, error) {
		if !store.ValidID(part) {
			return "", fail("on %q: a kind follows the rules of an ID: %s", part, store.IDRules)
		}
		return part, nil
	})
}

// CleanScopes validates, cleans, deduplicates, and sorts relative scope path prefixes.
func CleanScopes(in []string) ([]string, error) {
	return cleanCommaList(in, func(part string) (string, error) {
		clean, ok := store.CleanPath(part)
		if !ok {
			return "", fail("scope %q: %s", part, store.PathRules)
		}
		return clean, nil
	})
}

func cleanCommaList(in []string, clean func(string) (string, error)) ([]string, error) {
	var out []string
	for _, raw := range in {
		var err error
		if out, err = appendCleanParts(out, raw, clean); err != nil {
			return nil, err
		}
	}
	slices.Sort(out)
	return out, nil
}

func appendCleanParts(out []string, raw string, clean func(string) (string, error)) ([]string, error) {
	for part := range strings.SplitSeq(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		val, err := clean(part)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(out, val) {
			out = append(out, val)
		}
	}
	return out, nil
}

// CleanTags checks tags and sorts them. A leading # is dropped, since that is how a tag is written in a doc.
func CleanTags(in []string) ([]string, error) {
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
	case "note":
		return &it.Note, false, true
	case "path":
		return &it.Path, false, true
	case "priority":
		return &it.Priority, false, true
	case "class":
		return &it.Class, false, true
	case "effort":
		return &it.Effort, false, true
	case "target":
		return &it.Target, false, true
	case "value":
		return &it.Value, false, true
	case "result":
		return &it.Result, false, true
	case "kind":
		return &it.Kind, true, true
	}
	return nil, false, false
}

// assign sets one of the fields that set may change. An empty value removes a field that is not required.
func assign(it *store.Item, field, value string) error {
	value, err := store.CleanValue(field, value)
	if err != nil {
		return fail("%w", err)
	}
	if field == "path" && value != "" {
		clean, ok := store.CleanPath(value)
		if !ok {
			return fail("path %q: %s", value, store.PathRules)
		}
		value = clean
	}
	dst, required, ok := fieldOf(it, field)
	if field == "body" {
		return usageErr("body is not set as a field; pass --body - to read it from stdin, or --body @<file>")
	}
	if !ok {
		return usageErr("%q cannot be set; set changes title, summary, status, proof, note, priority, class, effort, target, value, result, path, scope, on and kind (use move for the place)", field)
	}
	if value == "" && required {
		return fail("%s is required and cannot be empty", field)
	}
	*dst = value
	return nil
}

// chooseItemID gives an item its ID. A section and a lead get the ID of their doc in front, as import gives it,
// and a lead is always named for its doc, since a doc has one.
func (e *Engine) chooseItemID(m *store.Model, x *index.Index, sp Add, title, parent string) (string, error) {
	k, _ := e.p.Kind(sp.Kind)
	owner := ownerDoc(e.p, m, parent)
	if k.Role == preset.RoleLead && owner == "" {
		return e.choosePresetLeadID(m, x, sp, title, parent)
	}
	if sp.ID != "" || owner == "" || (k.Role != preset.RoleSection && k.Role != preset.RoleLead) {
		return chooseID(x, title, sp.ID)
	}
	word := store.Words(title)
	if k.Role == preset.RoleLead {
		if have := leadOf(m, sp.Kind, parent); have != "" {
			return "", fail("%s has one lead, %s, and a doc has at most one", parent, have)
		}
		word = leadWord
	}
	id := cutKeeping(owner+"-"+word, store.MaxIDLen, utf8.RuneCountInString(owner)+1)
	if word == "" || !store.ValidID(id) {
		return "", fail("no ID can be made from the title %q; pass --id <id> (%s)", title, store.IDRules)
	}
	if err := checkFree(x, id, ""); err != nil {
		return "", fail("%w; pass --id <id> with another name", err)
	}
	return id, nil
}

func (e *Engine) choosePresetLeadID(m *store.Model, x *index.Index, sp Add, title, parent string) (string, error) {
	if sp.Path == "" {
		return chooseID(x, title, sp.ID)
	}
	if have := presetLeadOf(m, sp.Kind, parent, sp.Path); have != "" {
		scope := sp.Path
		if parent != "" {
			scope = parent + " " + sp.Path
		}
		return "", fail("%s has one lead, %s, and a doc has at most one", scope, have)
	}
	if sp.ID != "" {
		return chooseID(x, title, sp.ID)
	}
	stem := strings.TrimSuffix(sp.Path, path.Ext(sp.Path))
	word := store.Words(stem)
	if word == "" {
		return chooseID(x, title, sp.ID)
	}
	base, keep := word+"-"+leadWord, 0
	if parent != "" {
		base, keep = parent+"-"+base, utf8.RuneCountInString(parent)+1
	}
	id := cutKeeping(base, store.MaxIDLen, keep)
	if !store.ValidID(id) {
		return "", fail("no ID can be made from %q; pass --id <id> (%s)", sp.Path, store.IDRules)
	}
	if err := checkFree(x, id, ""); err != nil {
		return "", fail("%w; pass --id <id> with another name", err)
	}
	return id, nil
}

func presetLeadOf(m *store.Model, kind, parent, docPath string) string {
	for _, id := range m.IDs() {
		if it := m.Items[id]; it.Kind == kind && it.Parent == parent && it.Path == docPath {
			return id
		}
	}
	return ""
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
		return "", fail("%w; pass --id <id> with another name", err)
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
