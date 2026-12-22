package store

import (
	"bytes"
	"fmt"
	"strings"
	"sync"

	"github.com/jinhuang712/pmo/internal/order"
	"github.com/jinhuang712/pmo/internal/pack"
)

// The packed form of a store. It holds the content of version 2 in the layout of internal/pack: one pack item for
// each item of the store, and one for the settings when the project has any.
//
// An item of the store is a pack item with the same ID. Its head is the field lines of the text form, each ended by
// a newline and with no empty line between two of them. Its body is the body of the item as the model holds it, with
// no backslash added in front of a line, since nothing in the packed form can be read as the start of an item.
// The settings are the pack item SettingsID: its head is the lines of the settings in the order of the text form,
// and it has no body.

// Form is how a store is written in its file.
type Form int

const (
	// TextForm is the text a person can read: version 1 or version 2 of the format.
	TextForm Form = iota
	// PackedForm is the packed form of version 2.
	PackedForm
)

func (f Form) String() string {
	if f == PackedForm {
		return "packed"
	}
	return "text"
}

// SettingsID is the ID of the pack item that holds the settings. It is not the ID of any item, since an ID starts
// with a letter.
const SettingsID = ".settings"

// packedFile is the packed file a model was read from, which the next version is written on.
type packedFile struct {
	mu   sync.Mutex // serializes lazy unpacking across readers of this snapshot
	data []byte
	p    *pack.Pack
}

// IsPacked says whether data is a store in the packed form.
func IsPacked(data []byte) bool { return pack.IsPacked(data) }

// parsePacked reads a store in the packed form, every item whole and checked against its fingerprint.
func parsePacked(data []byte) (*Model, error) {
	p, err := pack.Read(data)
	if err != nil {
		return nil, err
	}
	items, err := p.Items()
	if err != nil {
		return nil, err
	}
	m := &Model{Items: make(map[string]*Item, len(items)),
		Version: FormatVersion, Form: PackedForm, packed: &packedFile{data: data, p: p}}
	for _, pi := range items {
		if err := m.putPacked(pi); err != nil {
			return nil, err
		}
	}
	return m, nil
}

// parseHeads reads a store in the packed form without the bodies of its items, which Bodies unpacks when it is
// asked. Every checksum of the file is checked, and the fingerprints when the bodies are unpacked.
func parseHeads(data []byte) (*Model, error) {
	p, err := pack.Read(data)
	if err != nil {
		return nil, err
	}
	items := make([]*Item, p.Len())
	m := &Model{Items: make(map[string]*Item, p.Len()), lazy: true,
		Version: FormatVersion, Form: PackedForm, packed: &packedFile{data: data, p: p}}
	err = p.VisitHeads(func(i int, pi pack.Item) error {
		if pi.ID == SettingsID {
			return m.putPacked(pi)
		}
		var err error
		items[i], err = ItemOfHead(pi.ID, pi.Head)
		return err
	})
	if err != nil {
		return nil, err
	}
	for _, it := range items {
		if it != nil {
			m.Items[it.ID] = it
		}
	}
	return m, nil
}

// PackedError is a pack item that does not hold an item of the store, such as a field line that does not parse.
type PackedError struct {
	ID  string
	Msg string
}

func (e *PackedError) Error() string { return fmt.Sprintf("item %s: %s", e.ID, e.Msg) }

// putPacked reads one pack item into the model.
func (m *Model) putPacked(pi pack.Item) error {
	if pi.ID == SettingsID {
		for line := range strings.Lines(string(pi.Head)) {
			if err := m.parseSetting(strings.TrimSuffix(line, "\n")); err != nil {
				return &PackedError{SettingsID, err.Error()}
			}
		}
		return nil
	}
	it, err := ItemOfHead(pi.ID, pi.Head)
	if err != nil {
		return err
	}
	it.Body = string(pi.Body)
	m.Items[it.ID] = it
	return nil
}

// ItemOfHead reads an item of version 2 from its ID and the field lines of its head, without its body.
func ItemOfHead(id string, head []byte) (*Item, error) {
	if !ValidID(id) {
		return nil, &PackedError{id, "not a valid item ID: " + IDRules}
	}
	it := &Item{ID: id}
	for rest := string(head); rest != ""; {
		var line string
		line, rest, _ = strings.Cut(rest, "\n")
		if err := parseField(it, line, FormatVersion); err != nil {
			return nil, &PackedError{id, err.Error()}
		}
	}
	it.normalizeFields()
	return it, nil
}

// PackItem is the pack item of an item of version 2.
func PackItem(it *Item) pack.Item {
	var head bytes.Buffer
	for _, line := range fieldLines(it, FormatVersion) {
		head.WriteString(line)
		head.WriteByte('\n')
	}
	return pack.Item{ID: it.ID, Head: head.Bytes(), Body: []byte(NormalizeBody(it.Body))}
}

// packItems gives the pack items of the model: every item, and the settings when there are any.
func (m *Model) packItems() []pack.Item {
	out := make([]pack.Item, 0, len(m.Items)+1)
	if len(m.Settings) > 0 {
		var head bytes.Buffer
		for _, kv := range sortedSettings(m.Settings) {
			head.WriteString(kv.Key + ": " + kv.Value + "\n")
		}
		out = append(out, pack.Item{ID: SettingsID, Head: head.Bytes()})
	}
	for _, id := range m.IDs() {
		out = append(out, PackItem(m.Items[id]))
	}
	return out
}

// Pack turns the model into the packed form, as version 2. The next write gives a new base.
func (m *Model) Pack() {
	m.Upgrade()
	m.Form, m.packed = PackedForm, nil
}

// PackOn makes the model of the packed form and writes it on the file that other was read from, when other was read
// from one. A merge writes its result this way on the file of one side.
func (m *Model) PackOn(other *Model) {
	m.Pack()
	if other != nil {
		m.packed = other.packed
	}
}

// File gives the bytes of the file in the form the model has. A packed model is written on the file it was read
// from, so the bytes of that base stay; when no item differs from that file, the file is given as it was.
func (m *Model) File() ([]byte, error) {
	if m.Form != PackedForm {
		return m.Bytes(), nil
	}
	items := m.packItems()
	if m.packed == nil {
		return pack.Write(nil, items)
	}
	if m.sameAs(m.packed.p, items) {
		return m.packed.data, nil
	}
	return pack.Write(m.packed.p, items)
}

// sameAs says whether the items are those of the file p, by their fingerprints.
func (m *Model) sameAs(p *pack.Pack, items []pack.Item) bool {
	entries := p.Entries()
	if len(entries) != len(items) {
		return false
	}
	order.By(items, func(a, b pack.Item) int { return strings.Compare(a.ID, b.ID) })
	for i, it := range items {
		if entries[i].ID != it.ID || entries[i].Sum != pack.Fingerprint(it) {
			return false
		}
	}
	return true
}

// packedBodies unpacks the body of every item of a model read without them. It leaves the fingerprints unchecked,
// since every checksum was checked when the file was read; Verify checks them.
func (m *Model) packedBodies() (map[string]string, error) {
	m.packed.mu.Lock()
	defer m.packed.mu.Unlock()
	items, err := m.packed.p.Unchecked()
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(items))
	for _, pi := range items {
		if len(pi.Body) > 0 && pi.ID != SettingsID {
			out[pi.ID] = string(pi.Body)
		}
	}
	return out, nil
}
