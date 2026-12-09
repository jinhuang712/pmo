// Package pack turns a set of items into the bytes of the packed form of a
// store and back. An item is an ID, a head and a body; the package knows
// nothing of kinds, fields or commands, and treats the head and the body as
// opaque bytes.
//
// A file holds two layers. The base holds every item as it was at one
// moment, packed together. The changes hold each item that differs from the
// base now, packed on the text of the base, and the ID of each item that was
// removed. A new version written on the same base keeps the bytes of the
// base and of every change entry whose item did not change, so git keeps
// little more than what changed. When the changes pass RebaseShare of the
// base, the next version has a new base.
//
// # Layout
//
// Numbers are little-endian. A uvarint is an unsigned LEB128 number, as
// encoding/binary writes it. A CRC is a CRC-32C (Castagnoli) of 4 bytes. A
// frame is a zstd frame without its first 4 bytes, the zstd magic number
// 28 b5 2f fd, which a reader puts back; it has one segment, no checksum and
// no dictionary ID, and a frame of no bytes stands for no content. A frame
// "on" some text was packed with that text as a raw zstd dictionary.
//
//	file    = header base changes
//
//	header  = magic format baseLen changesLen crc         (17 bytes)
//	magic   = 00 70 6d 6f                                 ("\x00pmo")
//	format  = 1 byte, 1 for this layout
//	baseLen, changesLen = 4 bytes each, the lengths of base and changes
//	crc     = CRC of the 13 bytes before it
//
//	base    = table crc  indexFrame crc  headsFrame crc  segmentFrame crc ...
//	table   = uvarint N            the number of items in the base
//	          uvarint S            the number of segments
//	          uvarint indexSize    the unpacked size of the index
//	          uvarint len, 2+S times: the length of the index frame, the
//	                               heads frame and each segment frame
//
// Each crc in the base is the CRC of the table or the frame just before it.
//
// The index frame, packed on nothing, holds four columns, each in ID order:
// the IDs, each as a uvarint of the bytes it shares with the ID before it, a
// uvarint of the length of the rest, and the rest; a uvarint of the size of
// each head; a uvarint of the size of each body; and the 8-byte fingerprint
// of each item.
//
// The heads frame, packed on nothing, holds every head one after the other
// in ID order.
//
// The bodies, one after the other in ID order, are cut into segments: a
// segment ends after the first item that brings it to SegmentSize bytes or
// more, and the last one ends with the last body. The index thus tells where
// each body is. The first segment frame is packed on all the heads, and every
// later one on all the heads followed by the text of the first segment. One
// body is read by unpacking the heads, the first segment and its own.
//
// The changes are empty when no item differs from the base. Otherwise:
//
//	changes = uvarint tableLen  table  crc  data  crc
//	table   = uvarint M, then M entries in ID order
//	entry   = flags place-or-ID [sum head body]
//	flags   = 1 byte: bits 0-1 the kind, 0 removed, 1 changed, 2 added;
//	          bits 2-3 the mode of the head, bits 4-5 the mode of the body;
//	          bits 6-7 zero, and bits 2-7 zero for a removed item
//
// The first crc is of the uvarint and the table, the second of the data.
//
// A removed or changed entry names its item by its place in the base: a
// uvarint of how many places it is past the place of the last removed or
// changed entry before it, plus one (the first counts from place -1). An
// added entry gives its ID front-coded on the ID of the entry before it, as
// the index does, and the base must not hold that ID. A changed or added
// entry then has the item's 8-byte fingerprint, then the head and the body,
// each by its mode:
//
//	0 same   nothing; the same bytes as the item has in the base (changed only)
//	1 raw    uvarint size; the data is the bytes themselves
//	2 plain  uvarint size, uvarint dataLen; the data is a frame on nothing
//	3 near   uvarint size, uvarint dataLen; the data is a frame on the text
//	         of the base near the item: for a head all the heads of the base,
//	         for a body the text of the segment that holds the last item of
//	         the base whose ID is not after the entry's ID (the first segment
//	         when there is none)
//
// The data is the data of every changed and added entry in order, its head's
// and then its body's.
//
// # A new base
//
// A version written on a previous file keeps its base while the changes part
// it would have, in bytes, times 100 is at most RebaseShare times the length
// of the base, or of MinBase when the base is shorter. Otherwise the version
// has a new base of all its items and no changes.
//
// # Fingerprints
//
// The fingerprint of an item is the first 8 bytes of the SHA-256 of a
// uvarint of the length of the ID, the ID, a uvarint of the length of the
// head, the head, a uvarint of the length of the body and the body.
package pack
