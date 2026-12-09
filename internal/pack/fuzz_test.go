package pack

import (
	"encoding/binary"
	"slices"
	"testing"
)

// itemsFrom makes items from fuzz bytes: each item takes an ID of up to 8
// bytes, a head and a body, their lengths given by the bytes themselves.
// A repeated ID is dropped.
func itemsFrom(data []byte) []Item {
	var items []Item
	seen := map[string]bool{}
	take := func(n int) []byte {
		n = min(n, len(data))
		out := data[:n:n]
		data = data[n:]
		return out
	}
	for len(data) > 0 {
		id := string(take(1 + int(data[0])%8))
		head := take(int(binary.LittleEndian.Uint16(append(take(2), 0, 0))) % 512)
		body := take(int(binary.LittleEndian.Uint16(append(take(2), 0, 0))))
		if !seen[id] {
			seen[id] = true
			items = append(items, Item{ID: id, Head: head, Body: body})
		}
	}
	return items
}

// FuzzRoundTrip writes items made from the input, then a second version in
// which some are changed, removed and added, and reads both back.
func FuzzRoundTrip(f *testing.F) {
	f.Add([]byte("\x01ab\x03\x00hea\x04\x00body"), []byte("\x00x\x01\x00h\x00\x00"))
	f.Add([]byte{}, []byte{})
	f.Add([]byte("\x07abcdefgh\x10\x00\x00\x00\xff\xfe\x00\x01\x02\x03\x04\x05\x06\x07\x08\x09\x0a\x0b\x0c\x0d\x0e\x0f"), []byte("\x00a"))
	f.Fuzz(func(t *testing.T, first, second []byte) {
		v1 := itemsFrom(first)
		_, p := write(t, nil, v1)
		v2 := itemsFrom(second)
		for i, it := range v1 {
			switch i % 3 {
			case 0:
				it.Head = append(append([]byte(nil), it.Head...), second...)
				v2 = keep(v2, it)
			case 1:
				v2 = keep(v2, it)
			}
		}
		write(t, p, v2)
	})
}

// keep adds it to items unless its ID is there.
func keep(items []Item, it Item) []Item {
	for _, x := range items {
		if x.ID == it.ID {
			return items
		}
	}
	return append(items, it)
}

// readAll calls every way of reading on data, and returns the first error.
func readAll(data []byte) error {
	p, err := Read(data)
	if err != nil {
		return err
	}
	entries := p.Entries()
	if _, err := p.Heads(); err != nil {
		return err
	}
	for _, e := range entries {
		if _, _, err := p.Item(e.ID); err != nil {
			return err
		}
	}
	_, err = p.Items()
	return err
}

func fuzzSeeds(f *testing.F) {
	for _, items := range [][]Item{
		nil,
		{{ID: "a", Head: []byte("title: A\n"), Body: []byte("text\n")}},
		itemsFrom([]byte("\x02abc\x05\x00hello\x05\x00world\x01zz\x00\x00\x03\x00abc")),
	} {
		data, err := Write(nil, items)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data)
		p, err := Read(data)
		if err != nil {
			f.Fatal(err)
		}
		next := append(slices.Clone(items), Item{ID: "new", Head: []byte("h"), Body: []byte("b")})
		if len(next) > 1 {
			next[0].Head = append([]byte("changed "), next[0].Head...)
		}
		if data, err = Write(p, next); err != nil {
			f.Fatal(err)
		}
		f.Add(data)
	}
}

// FuzzRead feeds arbitrary bytes to Read and to every way of reading. It
// must never panic.
func FuzzRead(f *testing.F) {
	fuzzSeeds(f)
	f.Fuzz(func(_ *testing.T, data []byte) {
		_ = readAll(data)
	})
}

// FuzzReadUnchecked is FuzzRead with every checksum passing, so that the
// input reaches the code behind them.
func FuzzReadUnchecked(f *testing.F) {
	fuzzSeeds(f)
	f.Fuzz(func(_ *testing.T, data []byte) {
		checksumsOff = true
		defer func() { checksumsOff = false }()
		_ = readAll(data)
	})
}
