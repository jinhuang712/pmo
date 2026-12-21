package pack

import (
	"strconv"
)

// SegmentSize is the body text after which a segment of the base is cut:
// a segment ends after the first item that brings it to this size or more.
const SegmentSize = 256 << 10

// half names the head or the body of an item.
type half uint8

const (
	headHalf half = iota
	bodyHalf
)

// base is the parsed base of a file: its index in full, and the packed
// frames it unpacks by need.
type base struct {
	raw     []byte   // the bytes of the base, copied verbatim to a new version
	ids     []string // in ID order
	sums    []Sum
	headOff []int // the head of item i is heads[headOff[i]:headOff[i+1]]
	seg     []int // the segment that holds the body of item i
	bodyOff []int // the body of item i starts here in its segment
	bodyLen []int

	heads   frame   // all heads
	segs    []frame // the bodies of each segment
	segSize []int   // the unpacked size of each segment
	unpacked
}

// cutSegments gives the segment of each body, where it starts in it, and
// the size of each segment, by the rule of SegmentSize.
func cutSegments(bodyLen []int) (seg, off, size []int) {
	seg = make([]int, len(bodyLen))
	off = make([]int, len(bodyLen))
	acc := 0
	for i, n := range bodyLen {
		seg[i], off[i] = len(size), acc
		acc += n
		if acc >= SegmentSize {
			size = append(size, acc)
			acc = 0
		}
	}
	if acc > 0 {
		size = append(size, acc)
	}
	return seg, off, size
}

// appendBase packs items, in ID order with their sums, as a base.
func appendBase(dst []byte, items []Item, sums []Sum) []byte {
	index := indexOf(items, sums)
	var heads []byte
	for _, it := range items {
		heads = append(heads, it.Head...)
	}
	frames := [][]byte{compress(index, nil, baseLevel), compress(heads, nil, baseLevel)}
	texts := segmentTexts(items)
	var lead []byte
	if len(texts) > 1 {
		lead = leadOf(heads, texts[0])
	}
	for s, text := range texts {
		dict := heads
		if s > 0 {
			dict = lead
		}
		frames = append(frames, compress(text, dict, baseLevel))
	}
	table := appendSize(nil, len(items))
	table = appendSize(table, len(texts))
	table = appendSize(table, len(index))
	for _, f := range frames {
		table = appendSize(table, len(f))
	}
	dst = appendSealed(dst, table)
	for _, f := range frames {
		dst = appendSealed(dst, f)
	}
	return dst
}

// indexOf writes the index: the IDs, the sizes of the heads, the sizes of
// the bodies and the fingerprints, each in a column of its own.
func indexOf(items []Item, sums []Sum) []byte {
	var index []byte
	prev := ""
	for _, it := range items {
		index = appendID(index, prev, it.ID)
		prev = it.ID
	}
	for _, it := range items {
		index = appendSize(index, len(it.Head))
	}
	for _, it := range items {
		index = appendSize(index, len(it.Body))
	}
	for _, s := range sums {
		index = append(index, s[:]...)
	}
	return index
}

// segmentTexts returns the text of each segment: the bodies it holds, one
// after the other.
func segmentTexts(items []Item) [][]byte {
	bodyLen := make([]int, len(items))
	for i, it := range items {
		bodyLen[i] = len(it.Body)
	}
	seg, _, size := cutSegments(bodyLen)
	texts := make([][]byte, len(size))
	for i, it := range items {
		if len(it.Body) > 0 {
			texts[seg[i]] = append(texts[seg[i]], it.Body...)
		}
	}
	return texts
}

// leadOf returns the dictionary of every segment after the first: all the
// heads, then the first segment. Later segments then share the words of the
// first, at the cost of unpacking it too.
func leadOf(heads, first []byte) []byte {
	return append(append(make([]byte, 0, len(heads)+len(first)), heads...), first...)
}

// framePart names the frame at place i of the base: the index, the heads,
// then the segments.
func framePart(i int) string {
	switch i {
	case 0:
		return "index"
	case 1:
		return "heads"
	}
	return "segment " + strconv.Itoa(i-2)
}

// parseBase reads a base and its index. It checks the checksum of the
// table and of every frame, which costs far less than unpacking them, so a
// damaged file is refused whatever part of it a reader needs.
func parseBase(raw []byte) (*base, error) {
	c := cursor{b: raw, part: "base table"}
	n := c.size(len(raw))
	nseg := c.size(len(raw))
	indexSize := c.size(maxRaw)
	lens := make([]int, 0, 2+nseg)
	for range 2 + nseg {
		lens = append(lens, c.size(len(raw)))
	}
	if c.sealed(raw); c.err != nil {
		return nil, c.err
	}
	frames := make([]frame, len(lens))
	for i, l := range lens {
		frames[i] = frame{part: framePart(i), data: c.bytes(l), crc: c.u32()}
	}
	c.part = "base"
	if c.done(); c.err != nil {
		return nil, c.err
	}
	for _, f := range frames {
		if !sumOK(f.data, f.crc) {
			return nil, damaged(f.part, "checksum does not match")
		}
	}
	b := &base{raw: raw, heads: frames[1], segs: frames[2:]}
	return b, b.parseIndex(frames[0], n, indexSize)
}

// minIndexEntry is the fewest bytes an item takes in the index: two for its
// ID, one for each size, and its fingerprint.
const minIndexEntry = 4 + sumSize

// parseIndex unpacks the index of n items and checks it against the frames.
func (b *base) parseIndex(f frame, n, size int) error {
	if n*minIndexEntry > size {
		return damaged("index", "%d items cannot fit in %d bytes", n, size)
	}
	raw, err := f.unpack(nil, size, nil)
	if err != nil {
		return err
	}
	c := cursor{b: raw, part: "index"}
	b.ids = c.ids(n)
	b.headOff = make([]int, n+1)
	for i := range n {
		b.headOff[i+1] = b.headOff[i] + c.size(maxRaw)
	}
	b.bodyLen = make([]int, n)
	for i := range n {
		b.bodyLen[i] = c.size(maxRaw)
	}
	sums := c.bytes(sumSize * n)
	if c.done(); c.err != nil {
		return c.err
	}
	b.sums = make([]Sum, n)
	for i := range b.sums {
		copy(b.sums[i][:], sums[sumSize*i:])
	}
	return b.checkSizes()
}

func (b *base) checkSizes() error {
	if b.headOff[len(b.ids)] > maxRaw {
		return damaged("index", "the heads are too large")
	}
	var size []int
	b.seg, b.bodyOff, size = cutSegments(b.bodyLen)
	if len(size) != len(b.segs) {
		return damaged("base table", "%d segments, but the index makes %d", len(b.segs), len(size))
	}
	total := 0
	for _, s := range size {
		if total += s; total > maxRaw {
			return damaged("index", "the bodies are too large")
		}
	}
	b.segSize = size
	b.segRaw = make([][]byte, len(size))
	return nil
}

// find returns the place of id in the base, or -1.
func (b *base) find(id string) int {
	k := b.place(id)
	if k < len(b.ids) && b.ids[k] == id {
		return k
	}
	return -1
}

// place returns the place of the first ID of the base that is not before
// id, or the number of items when there is none.
func (b *base) place(id string) int {
	lo, hi := 0, len(b.ids)
	for lo < hi {
		m := int(uint(lo+hi) >> 1)
		if b.ids[m] < id {
			lo = m + 1
		} else {
			hi = m
		}
	}
	return lo
}

// size returns the size of the head or the body of item i.
func (b *base) size(i int, h half) int {
	if h == bodyHalf {
		return b.bodyLen[i]
	}
	return b.headOff[i+1] - b.headOff[i]
}
