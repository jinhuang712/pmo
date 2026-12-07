// Package store holds the in-memory model of a .pmo file, its parser, its
// canonical serializer, id generation, and loading and saving under a lock.
//
// The model is a set of items. The file format (specs/FORMAT.md) is a pure
// function of that set, so the order in which items were built never shows.
package store

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// FormatVersion is the version of the .pmo format this package reads and writes.
const FormatVersion = 1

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
	Priority string
	Parent   string
	Rank     string
	Extra    []KV
	Links    []Link
	Body     string
}

// Clone returns a deep copy.
func (it *Item) Clone() *Item {
	c := *it
	c.Extra = append([]KV(nil), it.Extra...)
	c.Links = append([]Link(nil), it.Links...)
	return &c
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
			return true
		}
	}
	return false
}

// Model is the set of items of a store, by ID.
type Model struct {
	Items map[string]*Item
}

// New returns an empty model.
func New() *Model { return &Model{Items: map[string]*Item{}} }

// Clone returns a deep copy.
func (m *Model) Clone() *Model {
	c := New()
	for id, it := range m.Items {
		c.Items[id] = it.Clone()
	}
	return c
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

// NewID draws a fresh ID that is not in the model.
func (m *Model) NewID() string { return newID(m.Exists) }

// RefRe matches a reference to another item in a body.
var RefRe = regexp.MustCompile(`\[\[([0-9a-z]+)\]\]`)

// Refs returns the distinct IDs a body refers to, in order of first use.
func Refs(body string) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range RefRe.FindAllStringSubmatch(body, -1) {
		if !seen[m[1]] {
			seen[m[1]] = true
			out = append(out, m[1])
		}
	}
	return out
}

// NormalizeBody gives the canonical form of a body: LF line ends and no empty
// line at its start or end.
func NormalizeBody(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	lines := strings.Split(s, "\n")
	for len(lines) > 0 && lines[0] == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}

// CleanValue checks and trims a one-line field value.
func CleanValue(field, v string) (string, error) {
	v = strings.TrimSpace(v)
	if strings.ContainsAny(v, "\r\n") {
		return "", fmt.Errorf("%s must be one line", field)
	}
	return v, nil
}

func sortedKVs(in []KV) []KV {
	out := append([]KV(nil), in...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Key != out[j].Key {
			return out[i].Key < out[j].Key
		}
		return out[i].Value < out[j].Value
	})
	return dedupKV(out)
}

func dedupKV(in []KV) []KV {
	var out []KV
	for i, x := range in {
		if i > 0 && x == in[i-1] {
			continue
		}
		out = append(out, x)
	}
	return out
}

func sortedLinks(in []Link) []Link {
	out := append([]Link(nil), in...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Type != out[j].Type {
			return out[i].Type < out[j].Type
		}
		return out[i].Target < out[j].Target
	})
	var res []Link
	for i, x := range out {
		if i > 0 && x == out[i-1] {
			continue
		}
		res = append(res, x)
	}
	return res
}
