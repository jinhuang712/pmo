package pack

import (
	"encoding/binary"
)

// The kinds of a change entry.
const (
	opRemoved = 0 // an item of the base was removed
	opChanged = 1 // an item of the base has other content
	opAdded   = 2 // an item the base does not hold
)

// The modes of a piece, the head or the body of a change entry.
const (
	modeSame  = 0 // the same bytes as the item's own in the base; no data
	modeRaw   = 1 // the bytes as they are
	modePlain = 2 // a frame with no dictionary
	modeNear  = 3 // a frame on the text of the base near it, see base.near
)

// The bits of the first byte of an entry: its kind, the mode of its head
// and the mode of its body, two bits each.
const (
	opBits       = 3
	headModeAt   = 2
	bodyModeAt   = 4
	modeBits     = 3
	unusedFlagAt = 6
)

// piece is the head or the body of a change entry.
type piece struct {
	mode byte
	size int    // unpacked
	data []byte // as stored in the file
	n    int    // the length of data, while the table is read
}

// change is one entry of the changes.
type change struct {
	id   string
	op   byte
	at   int // the place of the item in the base, or -1
	sum  Sum
	head piece
	body piece
}

func (ch *change) piece(h half) *piece {
	if h == bodyHalf {
		return &ch.body
	}
	return &ch.head
}

// appendChanges writes the changes part. No changes give no bytes.
func appendChanges(dst []byte, changes []change) []byte {
	if len(changes) == 0 {
		return dst
	}
	table := appendSize(nil, len(changes))
	last, prev := -1, ""
	for _, ch := range changes {
		table = append(table, ch.op|ch.head.mode<<headModeAt|ch.body.mode<<bodyModeAt)
		if ch.op == opAdded {
			table = appendID(table, prev, ch.id)
		} else {
			table = appendSize(table, ch.at-last-1)
			last = ch.at
		}
		prev = ch.id
		if ch.op != opRemoved {
			table = append(table, ch.sum[:]...)
			table = ch.head.appendTo(table)
			table = ch.body.appendTo(table)
		}
	}
	start := len(dst)
	dst = appendSize(dst, len(table))
	dst = append(dst, table...)
	dst = appendU32(dst, checksum(dst[start:]))
	start = len(dst)
	for _, ch := range changes {
		dst = append(append(dst, ch.head.data...), ch.body.data...)
	}
	return appendU32(dst, checksum(dst[start:]))
}

// appendTo writes the sizes of a piece that its mode does not tell.
func (pc piece) appendTo(b []byte) []byte {
	if pc.mode != modeSame {
		b = appendSize(b, pc.size)
	}
	if pc.mode >= modePlain {
		b = appendSize(b, len(pc.data))
	}
	return b
}

// parseChanges reads the changes part over the base b, and checks the
// checksums of its table and of its data.
func parseChanges(raw []byte, b *base) ([]change, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	c := cursor{b: raw, part: "changes table"}
	table := c.bytes(c.size(len(raw)))
	if c.sealed(raw); c.err != nil {
		return nil, c.err
	}
	rest := c.b
	c.b = table
	m := c.size(len(table))
	changes := make([]change, 0, m)
	last, prev, total := -1, "", 0
	for range m {
		ch := c.entry(b, last, prev)
		if total += ch.head.size + ch.body.size; total > 2*maxRaw {
			c.fail("the changes are too large")
		}
		if c.err != nil {
			return nil, c.err
		}
		if ch.op != opAdded {
			last = ch.at
		}
		prev = ch.id
		changes = append(changes, ch)
	}
	if c.done(); c.err != nil {
		return nil, c.err
	}
	return changes, fillData(rest, changes)
}

// entry reads one entry of the table, which follows the base place last
// and the ID prev.
func (c *cursor) entry(b *base, last int, prev string) change {
	flags := c.u8()
	ch := change{
		op:   flags & opBits,
		at:   -1,
		head: piece{mode: flags >> headModeAt & modeBits},
		body: piece{mode: flags >> bodyModeAt & modeBits},
	}
	if ch.op > opAdded || flags>>unusedFlagAt != 0 || (ch.op == opRemoved && flags>>headModeAt != 0) {
		c.fail("bad entry")
		return ch
	}
	if ch.op == opAdded {
		c.addedID(&ch, b, prev)
	} else {
		c.baseID(&ch, b, last, prev)
	}
	if c.err != nil || ch.op == opRemoved {
		return ch
	}
	copy(ch.sum[:], c.bytes(sumSize))
	c.piece(&ch, b, headHalf)
	c.piece(&ch, b, bodyHalf)
	return ch
}

// addedID reads the ID of an added item, which the base must not hold.
func (c *cursor) addedID(ch *change, b *base, prev string) {
	ch.id = c.id(prev)
	if c.err == nil && b.find(ch.id) >= 0 {
		c.fail("%q is added but the base holds it", ch.id)
	}
}

// baseID reads the place of an item of the base, which comes after the
// place last and the ID prev.
func (c *cursor) baseID(ch *change, b *base, last int, prev string) {
	ch.at = last + 1 + c.size(len(b.ids))
	switch {
	case c.err != nil:
	case ch.at >= len(b.ids):
		c.fail("no item at place %d of the base", ch.at)
	case b.ids[ch.at] <= prev:
		c.fail("IDs out of order at %q", b.ids[ch.at])
	default:
		ch.id = b.ids[ch.at]
	}
}

// piece reads the sizes of the head or the body of an entry.
func (c *cursor) piece(ch *change, b *base, h half) {
	pc := ch.piece(h)
	switch pc.mode {
	case modeSame:
		if ch.at < 0 {
			c.fail("an added item cannot be the same as the base")
			return
		}
		pc.size = b.size(ch.at, h)
	case modeRaw:
		pc.size = c.size(maxRaw)
		pc.n = pc.size
	default:
		pc.size = c.size(maxRaw)
		pc.n = c.size(maxRaw)
	}
}

// fillData checks the data of the changes and points the pieces at it. The
// data must take the rest of the part exactly, but for its checksum.
func fillData(rest []byte, changes []change) error {
	if len(rest) < 4 {
		return damaged("changes data", "cut short")
	}
	data := rest[:len(rest)-4]
	if !sumOK(data, binary.LittleEndian.Uint32(rest[len(data):])) {
		return damaged("changes data", "checksum does not match")
	}
	c := cursor{b: data, part: "changes data"}
	for i := range changes {
		ch := &changes[i]
		ch.head.data = c.bytes(ch.head.n)
		ch.body.data = c.bytes(ch.body.n)
	}
	c.done()
	return c.err
}
