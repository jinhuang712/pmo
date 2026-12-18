// Package store holds the in-memory model of a .pmo file, its parser, its
// canonical serializer, id generation, and loading and saving under a lock.
//
// The model is a set of items. The file format (specs/FORMAT.md) is a pure
// function of that set, so the order in which items were built never shows.
package store

import (
	"cmp"
	"fmt"
	"slices"
	"sort"
	"strings"
)

// The versions of the .pmo format this package reads and writes. A store keeps the version it has: a file of
// version 1 is read and written as version 1, and only an upgrade makes it version 2.
const (
	FirstVersion  = 1
	FormatVersion = 2
)

// KV is a field the reader does not know. It is kept and written back.
type KV struct{ Key, Value string }

// Link is a relation from the item that holds it to Target.
type Link struct{ Type, Target string }

// Item is one item of the store.
type Item struct {
	ID       string
	Kind     string
	Title    string
	Summary  string
	Status   string
	From     string // the stage the item left, while its status lies beside the main line
	Proof    string // what proved it
	Note     string // review or handoff note attached to this item
	Priority string
	Class    string // what the item is worth, such as magical
	Effort   string // how large the work is, such as M
	Target   string // what a check must come to
	Value    string // what a check came to when it was last run
	Result   string // whether that passes
	Parent   string
	Rank     string
	Step     string   // its place in the work of the checkpoint that delivers it
	Path     string   // where the item is written as a doc; set for the kinds that have one
	Was      []string // former IDs, each one an ID this item had
	Tags     []string // free labels that follow the rules of an ID
	Scopes   []string // path prefixes this item applies to, relative to the store
	On       []string // kinds this item stands for by default (e.g. checkpoint, release, feature)
	Files    []string // pictures and other files that hang on the item, by path
	// FileRoles holds the roles of attached files, by path, in version 2.
	FileRoles map[string]string
	Extra     []KV
	Links     []Link
	// LinkValues holds the values that a link carries, by link, each list sorted by key. Only a store of version 2
	// has them, and a value of a link that the item does not hold is not written.
	LinkValues map[Link][]KV
	Body       string
}

// FileRole returns the role of a file, or "" when it has none.
func (it *Item) FileRole(path string) string { return it.FileRoles[path] }

// SetFileRole gives a file its role. An empty role takes it away.
func (it *Item) SetFileRole(path, role string) {
	if role == "" {
		delete(it.FileRoles, path)
		if len(it.FileRoles) == 0 {
			it.FileRoles = nil
		}
		return
	}
	if it.FileRoles == nil {
		it.FileRoles = map[string]string{}
	}
	it.FileRoles[path] = role
}

// normalizeFields sorts the repeated fields read from a text or packed item.
func (it *Item) normalizeFields() {
	// These slices belong to the parser and can be sorted in place.
	it.Was = sortUnique(it.Was)
	it.Tags = sortUnique(it.Tags)
	it.Scopes = sortUnique(it.Scopes)
	it.On = sortUnique(it.On)
	it.Files = sortUnique(it.Files)
	if !slices.IsSortedFunc(it.Extra, compareKV) {
		slices.SortFunc(it.Extra, compareKV)
	}
	it.Extra = slices.Compact(it.Extra)
	if !slices.IsSortedFunc(it.Links, compareLink) {
		slices.SortFunc(it.Links, compareLink)
	}
	it.Links = slices.Compact(it.Links)
	for file := range it.FileRoles {
		if _, held := slices.BinarySearch(it.Files, file); !held {
			it.SetFileRole(file, "")
		}
	}
}

// HasLink reports whether the item holds the link.
func (it *Item) HasLink(l Link) bool {
	return slices.Contains(it.Links, l)
}

// AddLink adds a link and reports whether it changed anything.
func (it *Item) AddLink(l Link) bool {
	if it.HasLink(l) {
		return false
	}
	it.Links = append(it.Links, l)
	return true
}

// RemoveLink removes a link and reports whether it changed anything.
func (it *Item) RemoveLink(l Link) bool {
	for i, x := range it.Links {
		if x == l {
			it.Links = append(it.Links[:i:i], it.Links[i+1:]...)
			delete(it.LinkValues, l)
			return true
		}
	}
	return false
}

// Model is the set of items of a store, by ID, with the settings of the project.
type Model struct {
	Items map[string]*Item
	// Version is the version of the format the store is written in.
	Version int
	// Settings belong to the project and to no item. Only a store of version 2 has them.
	Settings []KV
	// Form is how the store is written in its file. Only a store of version 2 may be packed.
	Form Form
	// packed is the packed file the model was read from, or nil.
	packed *packedFile
	// lazy says that the items hold no bodies yet: readers unpack them from packed.
	lazy bool
}

// New returns an empty model of version 1.
func New() *Model { return &Model{Items: map[string]*Item{}, Version: FirstVersion} }

// Empty returns an empty model of the same version, settings and form as m, to put items in.
func (m *Model) Empty() *Model {
	return &Model{Items: map[string]*Item{}, Version: m.Version, Settings: slices.Clone(m.Settings), Form: m.Form, packed: m.packed}
}

// Put adds or replaces an item.
func (m *Model) Put(it *Item) { m.Items[it.ID] = it }

// IDs returns every ID in byte order.
func (m *Model) IDs() []string {
	ids := make([]string, 0, len(m.Items))
	for id := range m.Items {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// Exists reports whether an item has the ID.
func (m *Model) Exists(id string) bool { _, ok := m.Items[id]; return ok }

// NormalizeBody gives the canonical form of a body: LF line ends, no carriage return at the end of a line, and no
// empty line at its start or end. A carriage return at the end of a line belongs to the line end, however many
// there are: the text form cannot keep one there, since a reader takes it and the newline after it for one line
// end. One inside a line stays.
func NormalizeBody(s string) string {
	if strings.Contains(s, "\r") {
		lines := strings.Split(s, "\n")
		for i, line := range lines {
			lines[i] = strings.TrimRight(line, "\r")
		}
		s = strings.Join(lines, "\n")
	}
	return strings.Trim(s, "\n")
}

// CleanValue checks and trims a one-line field value.
func CleanValue(field, v string) (string, error) {
	v = strings.TrimSpace(v)
	if strings.ContainsAny(v, "\r\n") {
		return "", fmt.Errorf("%s must be one line", field)
	}
	return v, nil
}

func sortUnique(in []string) []string {
	if !slices.IsSorted(in) {
		slices.Sort(in)
	}
	return slices.Compact(in)
}

func sortedStrings(in []string) []string {
	if len(in) <= 1 {
		return in
	}
	return sortUnique(slices.Clone(in))
}

func compareKV(a, b KV) int {
	return cmp.Or(strings.Compare(a.Key, b.Key), strings.Compare(a.Value, b.Value))
}

func sortedKVs(in []KV) []KV {
	out := slices.Clone(in)
	slices.SortFunc(out, compareKV)
	return slices.Compact(out)
}

func compareLink(a, b Link) int {
	return cmp.Or(strings.Compare(a.Type, b.Type), strings.Compare(a.Target, b.Target))
}

func sortedLinks(in []Link) []Link {
	if len(in) <= 1 {
		return in
	}
	out := slices.Clone(in)
	slices.SortFunc(out, compareLink)
	return slices.Compact(out)
}

// Bodies gives the body of every item that has one, by ID. A model read without its bodies unpacks them now, and
// relies on the checksums verified when it was read.
func (m *Model) Bodies() (map[string]string, error) {
	if m.lazy {
		return m.packedBodies()
	}
	out := make(map[string]string, len(m.Items))
	for id, it := range m.Items {
		if it.Body != "" {
			out[id] = it.Body
		}
	}
	return out, nil
}
