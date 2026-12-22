package pack

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/order"
)

// maxIDLen is the longest ID a file may hold, in bytes.
const maxIDLen = 1024

// Item is one item as this package sees it: an ID and two runs of opaque
// bytes. The package never looks inside the head or the body.
type Item struct {
	ID   string // not empty, at most 1024 bytes
	Head []byte // the item's field lines
	Body []byte // the item's body, may be empty
}

// sumSize is the length of a fingerprint in bytes.
const sumSize = 8

// Sum is the fingerprint of an item: the first 8 bytes of a SHA-256.
type Sum [sumSize]byte

// Entry is the ID and the fingerprint of one item.
type Entry struct {
	ID  string
	Sum Sum
}

// Fingerprint returns the fingerprint of an item. It hashes the length and
// bytes of the ID, of the head and of the body in that order, so no two
// different items give the same input, and it depends on nothing else.
func Fingerprint(it Item) Sum {
	h := sha256.New()
	var n [binary.MaxVarintLen64]byte
	h.Write(n[:binary.PutUvarint(n[:], uint64(len(it.ID)))])
	h.Write([]byte(it.ID))
	for _, part := range [][]byte{it.Head, it.Body} {
		h.Write(n[:binary.PutUvarint(n[:], uint64(len(part)))])
		h.Write(part)
	}
	var s Sum
	copy(s[:], h.Sum(nil))
	return s
}

// sortItems returns the items in ID order, and refuses an empty, overlong
// or repeated ID, and items too large for a reader to take.
func sortItems(items []Item) ([]Item, error) {
	sorted := slices.Clone(items)
	order.By(sorted, func(a, b Item) int { return strings.Compare(a.ID, b.ID) })
	heads, bodies := 0, 0
	for i, it := range sorted {
		heads, bodies = heads+len(it.Head), bodies+len(it.Body)
		switch {
		case it.ID == "" || len(it.ID) > maxIDLen:
			return nil, fmt.Errorf("pack: an ID must be 1 to %d bytes: %q", maxIDLen, it.ID)
		case i > 0 && sorted[i-1].ID == it.ID:
			return nil, fmt.Errorf("pack: the ID %q is given twice", it.ID)
		case heads > maxRaw || bodies > maxRaw:
			return nil, fmt.Errorf("pack: the items are too large, over %d MB of heads or bodies", maxRaw>>20)
		}
	}
	return sorted, nil
}
