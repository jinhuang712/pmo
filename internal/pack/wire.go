package pack

import (
	"encoding/binary"
	"fmt"
	"hash/crc32"
)

// castagnoli is the table of CRC-32C, the checksum of every part.
var castagnoli = crc32.MakeTable(crc32.Castagnoli)

func checksum(b []byte) uint32 { return crc32.Checksum(b, castagnoli) }

// checksumsOff makes every checksum pass. Only a fuzz test sets it, to
// reach the code behind the checksums.
var checksumsOff = false

// sumOK says whether b has the checksum want.
func sumOK(b []byte, want uint32) bool { return checksumsOff || checksum(b) == want }

// maxRaw bounds every unpacked size a file may declare, so a damaged length
// cannot make a reader allocate without limit.
const maxRaw = 256 << 20

// FormatError says that a file is damaged, cut or of an unknown format, and
// which part of the file it found that in.
type FormatError struct {
	Part string // the part of the file, such as "header" or "segment 2"
	Msg  string // what is wrong with it
}

func (e *FormatError) Error() string { return "pack: " + e.Part + ": " + e.Msg }

func damaged(part, format string, args ...any) error {
	return &FormatError{Part: part, Msg: fmt.Sprintf(format, args...)}
}

// cursor reads the fields of one part in turn. The first error sticks, and
// every read after it returns zero values.
type cursor struct {
	b    []byte
	part string
	err  error
}

func (c *cursor) fail(format string, args ...any) {
	if c.err == nil {
		c.err = damaged(c.part, format, args...)
	}
}

func (c *cursor) uvarint() uint64 {
	if c.err != nil {
		return 0
	}
	v, n := binary.Uvarint(c.b)
	if n <= 0 {
		c.fail("bad number")
		return 0
	}
	c.b = c.b[n:]
	return v
}

// maxNumber bounds every number a file holds, far above any real size.
const maxNumber = 1 << 40

// size reads a number that must not pass limit.
func (c *cursor) size(limit int) int {
	v := c.uvarint()
	if v > maxNumber {
		c.fail("size %d is out of range", v)
		return 0
	}
	if n := int(v); n <= limit {
		return n
	}
	c.fail("size %d is out of range", v)
	return 0
}

// appendSize writes n, which is never negative, as a uvarint.
func appendSize(b []byte, n int) []byte {
	if n < 0 {
		panic("pack: a negative size")
	}
	return binary.AppendUvarint(b, uint64(n))
}

func (c *cursor) bytes(n int) []byte {
	if c.err != nil {
		return nil
	}
	if n < 0 || n > len(c.b) {
		c.fail("cut short")
		return nil
	}
	out := c.b[:n:n]
	c.b = c.b[n:]
	return out
}

func (c *cursor) u8() byte {
	b := c.bytes(1)
	if b == nil {
		return 0
	}
	return b[0]
}

func (c *cursor) u32() uint32 {
	b := c.bytes(4)
	if b == nil {
		return 0
	}
	return binary.LittleEndian.Uint32(b)
}

// sealed reads a checksum and checks it against what the cursor read since
// it stood at start.
func (c *cursor) sealed(start []byte) {
	read := start[:len(start)-len(c.b)]
	if crc := c.u32(); c.err == nil && !sumOK(read, crc) {
		c.fail("checksum does not match")
	}
}

// done fails unless every byte of the part was read.
func (c *cursor) done() {
	if c.err == nil && len(c.b) != 0 {
		c.fail("%d bytes left over", len(c.b))
	}
}

func appendU32(b []byte, v uint32) []byte { return binary.LittleEndian.AppendUint32(b, v) }

// appendSealed appends part and its CRC-32C.
func appendSealed(b, part []byte) []byte {
	return appendU32(append(b, part...), checksum(part))
}

// appendID writes id front-coded against prev: the length of the prefix the
// two share, then the length and bytes of the rest.
func appendID(b []byte, prev, id string) []byte {
	shared := 0
	for shared < len(prev) && shared < len(id) && prev[shared] == id[shared] {
		shared++
	}
	b = appendSize(b, shared)
	b = appendSize(b, len(id)-shared)
	return append(b, id[shared:]...)
}

// idBytes is the room an ID is expected to take, to size a buffer.
const idBytes = 32

// ids reads n IDs written by appendID, each after the one before it, into
// one string that they share.
func (c *cursor) ids(n int) []string {
	all := make([]byte, 0, idBytes*n)
	ends := make([]int, n)
	start := 0
	for i := range ends {
		shared := c.size(len(all) - start)
		rest := c.bytes(c.size(maxIDLen))
		if c.err != nil {
			return nil
		}
		prevStart := start
		start = len(all)
		all = append(all, all[prevStart:prevStart+shared]...)
		all = append(all, rest...)
		ends[i] = len(all)
		if msg := checkID(all[prevStart:start], all[start:]); msg != "" {
			c.fail("%s", msg)
			return nil
		}
	}
	text := string(all)
	out := make([]string, n)
	start = 0
	for i, end := range ends {
		out[i], start = text[start:end], end
	}
	return out
}

// checkID says what is wrong with id, which follows prev, or nothing. Every
// ID follows the empty one.
func checkID(prev, id []byte) string {
	switch {
	case len(id) == 0 || len(id) > maxIDLen:
		return "bad ID"
	case string(id) <= string(prev):
		return fmt.Sprintf("IDs out of order at %q", id)
	}
	return ""
}

// id reads one ID written by appendID after prev, which it must follow.
func (c *cursor) id(prev string) string {
	shared := c.size(len(prev))
	rest := c.bytes(c.size(maxIDLen))
	if c.err != nil {
		return ""
	}
	id := prev[:shared] + string(rest)
	if msg := checkID([]byte(prev), []byte(id)); msg != "" {
		c.fail("%s", msg)
		return ""
	}
	return id
}
