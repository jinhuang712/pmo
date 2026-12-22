package pack

import (
	"bytes"
	"encoding/binary"
	"sort"
)

// Magic is the first four bytes of a packed file. The zero byte tells it
// apart from a text store, which starts with "pmo ".
const Magic = "\x00pmo"

// Version is the format number this package writes and reads.
const Version = 1

// headerSize is the length of the header: the magic, the format number,
// the lengths of the base and of the changes, and its checksum.
const headerSize = 17

// IsPacked says whether data starts like a packed file.
func IsPacked(data []byte) bool { return bytes.HasPrefix(data, []byte(Magic)) }

// Pack is a packed file that has been read. It unpacks a part the first
// time a part is needed and keeps it. A Pack is not safe for use by more
// than one goroutine at a time, and the bytes it returns are its own: a
// caller must not change them.
type Pack struct {
	base    *base
	changes []change
	view    []entry // every item of the file in ID order
}

// entry is one item of the file: where its newest content is.
type entry struct {
	id  string
	sum Sum
	at  int // its place in the base, or -1
	ch  int // its change entry, or -1
}

// Read reads a packed file. It checks every checksum: of the header, the
// tables, the index, every frame and the changes. A fingerprint is checked
// when its item is unpacked. It keeps data, which must not change
// while the Pack is in use. A file of another format, a damaged file and a
// cut file give a *FormatError.
func Read(data []byte) (*Pack, error) { return ReadAfter(nil, data) }

// ReadAfter reads a packed file as Read does, for a reader that goes from
// one version of a file to the next. A version that holds the base of prev,
// byte for byte, shares it with all that is unpacked of it, so a walk
// through many versions unpacks each base once. Of packs that share a base,
// too, only one may be in use at a time. prev may be nil.
func ReadAfter(prev *Pack, data []byte) (*Pack, error) {
	baseLen, changesLen, err := readHeader(data)
	if err != nil {
		return nil, err
	}
	b, err := baseAfter(prev, data[headerSize:headerSize+baseLen])
	if err != nil {
		return nil, err
	}
	changes, err := parseChanges(data[headerSize+baseLen:headerSize+baseLen+changesLen], b)
	if err != nil {
		return nil, err
	}
	return &Pack{base: b, changes: changes, view: merge(b, changes)}, nil
}

func baseAfter(prev *Pack, raw []byte) (*base, error) {
	if prev != nil && bytes.Equal(prev.base.raw, raw) {
		return prev.base, nil
	}
	return parseBase(raw)
}

func readHeader(data []byte) (baseLen, changesLen int, err error) {
	switch {
	case bytes.HasPrefix(data, []byte("pmo ")):
		return 0, 0, damaged("header", "this is a store in text form")
	case !IsPacked(data):
		return 0, 0, damaged("header", "not a packed store")
	case len(data) <= len(Magic):
		return 0, 0, damaged("header", "cut short")
	case data[len(Magic)] != Version:
		return 0, 0, damaged("header", "the format is %d, and this pmo reads %d; a newer pmo may read it", data[len(Magic)], Version)
	case len(data) < headerSize:
		return 0, 0, damaged("header", "cut short")
	}
	c := cursor{b: data[len(Magic)+1 : headerSize], part: "header"}
	baseLen, changesLen = int(c.u32()), int(c.u32())
	if c.sealed(data[:headerSize]); c.err != nil {
		return 0, 0, c.err
	}
	if want := headerSize + baseLen + changesLen; len(data) != want {
		return 0, 0, damaged("header", "the file has %d bytes, not %d", len(data), want)
	}
	return baseLen, changesLen, nil
}

// appendHeader writes the header of a file whose base and changes have
// lengths that fit in 4 bytes.
func appendHeader(dst []byte, baseLen, changesLen uint32) []byte {
	start := len(dst)
	dst = append(dst, Magic...)
	dst = append(dst, Version)
	dst = binary.LittleEndian.AppendUint32(dst, baseLen)
	dst = binary.LittleEndian.AppendUint32(dst, changesLen)
	return appendU32(dst, checksum(dst[start:]))
}

// merge lays the changes over the base.
func merge(b *base, changes []change) []entry {
	view := make([]entry, 0, len(b.ids)+len(changes))
	i := 0
	for j, ch := range changes {
		for ; i < len(b.ids) && b.ids[i] < ch.id; i++ {
			view = append(view, entry{id: b.ids[i], sum: b.sums[i], at: i, ch: -1})
		}
		if ch.op != opAdded {
			i++
		}
		if ch.op != opRemoved {
			view = append(view, entry{id: ch.id, sum: ch.sum, at: ch.at, ch: j})
		}
	}
	for ; i < len(b.ids); i++ {
		view = append(view, entry{id: b.ids[i], sum: b.sums[i], at: i, ch: -1})
	}
	return view
}

// Len returns the number of items in the file.
func (p *Pack) Len() int { return len(p.view) }

// Entries returns the ID and the fingerprint of every item in ID order. It
// unpacks nothing.
func (p *Pack) Entries() []Entry {
	out := make([]Entry, len(p.view))
	for i, e := range p.view {
		out[i] = Entry{ID: e.id, Sum: e.sum}
	}
	return out
}

// Sum returns the fingerprint of one item, and false when the file does not
// hold it.
func (p *Pack) Sum(id string) (Sum, bool) {
	e, ok := p.lookup(id)
	return e.sum, ok
}

// Heads returns every item in ID order with its head and without its body.
// It unpacks no body.
func (p *Pack) Heads() ([]Item, error) {
	out := make([]Item, len(p.view))
	err := p.VisitHeads(func(i int, it Item) error {
		out[i] = it
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// VisitHeads visits each of the Len heads at its index in ID order.
// The callback can run concurrently for distinct indices.
func (p *Pack) VisitHeads(visit func(int, Item) error) error {
	if _, err := p.base.allHeads(); err != nil {
		return err
	}
	return parallel(len(p.view), itemsPerTask, func(lo, hi int) error {
		var batch decodeBatch
		defer batch.release()
		for i := lo; i < hi; i++ {
			e := p.view[i]
			h, err := p.textWith(e, headHalf, &batch)
			if err != nil {
				return err
			}
			if err := visit(i, Item{ID: e.id, Head: h}); err != nil {
				return err
			}
		}
		return nil
	})
}

// Item returns one item whole, and false when the file does not hold it.
// It unpacks the heads, at most two segments and at most one change entry,
// and checks the item against its fingerprint.
func (p *Pack) Item(id string) (Item, bool, error) {
	e, ok := p.lookup(id)
	if !ok {
		return Item{}, false, nil
	}
	it, err := p.item(e)
	return it, err == nil, err
}

func (p *Pack) lookup(id string) (entry, bool) {
	k := sort.Search(len(p.view), func(k int) bool { return p.view[k].id >= id })
	if k == len(p.view) || p.view[k].id != id {
		return entry{}, false
	}
	return p.view[k], true
}

// Body unpacks the active body of id, using the checksums verified by Read.
func (p *Pack) Body(id string) ([]byte, error) {
	e, ok := p.lookup(id)
	if !ok {
		return nil, nil
	}
	return p.text(e, bodyHalf)
}

// Items returns every item whole in ID order, each checked against its
// fingerprint. It unpacks the segments after the first at the same time,
// and then the items on as many goroutines as there are processors.
func (p *Pack) Items() ([]Item, error) { return p.items(p.itemWith) }

// Unchecked is Items without the check of the fingerprints, for a reader
// that only asks questions: Read has checked every checksum already, and a
// check of the whole file uses Items.
func (p *Pack) Unchecked() ([]Item, error) { return p.items(p.unpackItemWith) }

// itemBatches reuses separate head and body decoders across a range of items
// so each keeps its dictionary warm without evicting the other.
type itemBatches struct {
	head decodeBatch
	body decodeBatch
}

func (b *itemBatches) release() {
	b.head.release()
	b.body.release()
}

// items unpacks every item with one, on as many goroutines as there are
// processors.
func (p *Pack) items(one func(entry, *itemBatches) (Item, error)) ([]Item, error) {
	if err := p.base.unpackAll(); err != nil {
		return nil, err
	}
	out := make([]Item, len(p.view))
	err := parallel(len(p.view), itemsPerTask, func(lo, hi int) error {
		var batches itemBatches
		defer batches.release()
		for k := lo; k < hi; k++ {
			it, err := one(p.view[k], &batches)
			if err != nil {
				return err
			}
			out[k] = it
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// item unpacks one item and checks it against its fingerprint.
func (p *Pack) item(e entry) (Item, error) {
	var batches itemBatches
	defer batches.release()
	return p.itemWith(e, &batches)
}

func (p *Pack) itemWith(e entry, batches *itemBatches) (Item, error) {
	it, err := p.unpackItemWith(e, batches)
	if err != nil {
		return Item{}, err
	}
	if Fingerprint(it) != e.sum {
		part := "base"
		if e.ch >= 0 {
			part = "change " + e.id
		}
		return Item{}, damaged(part, "%q does not match its fingerprint", e.id)
	}
	return it, nil
}

// unpackItemWith unpacks one item using reusable head and body decoders.
func (p *Pack) unpackItemWith(e entry, batches *itemBatches) (Item, error) {
	h, err := p.textWith(e, headHalf, &batches.head)
	if err != nil {
		return Item{}, err
	}
	b, err := p.textWith(e, bodyHalf, &batches.body)
	if err != nil {
		return Item{}, err
	}
	return Item{ID: e.id, Head: h, Body: b}, nil
}

// text returns the head or the body of e.
func (p *Pack) text(e entry, h half) ([]byte, error) {
	var batch decodeBatch
	defer batch.release()
	return p.textWith(e, h, &batch)
}

func (p *Pack) textWith(e entry, h half, batch *decodeBatch) ([]byte, error) {
	if e.ch < 0 {
		return p.base.own(e.at, h)
	}
	pc := p.changes[e.ch].piece(h)
	var dict []byte
	var err error
	switch pc.mode {
	case modeRaw:
		return pc.data, nil
	case modeSame:
		return p.base.own(e.at, h)
	case modeNear:
		dict, err = p.base.near(e.id, h)
	}
	if err != nil {
		return nil, err
	}
	return batch.unpack("change "+e.id, pc.data, dict, pc.size, nil)
}
