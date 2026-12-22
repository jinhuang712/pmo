package pack

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jinhuang712/pmo/internal/testutil"
)

// smallFile returns a small file of three segments with changes over its
// base, and the items it holds.
func smallFile(t *testing.T) ([]byte, []Item) {
	rng := testutil.NewRng(13)
	items := randomItems(rng, 12)
	for i := range items {
		items[i].Body = bytes.Repeat([]byte("a line of the body "+items[i].ID+"\n"), 1+SegmentSize/120)
	}
	_, p := write(t, nil, items)
	if len(p.base.segs) < 3 {
		t.Fatalf("%d segments", len(p.base.segs))
	}
	items[2].Head = append(slices.Clone(items[2].Head), "status: done\n"...)
	items[5].Body = append(slices.Clone(items[5].Body), "and one more line\n"...)
	items = append(items[:8], items[9:]...)
	items = append(items, Item{ID: "zz-added", Head: []byte("title: Added\n"), Body: []byte("a line of the body\n")})
	data, _ := write(t, p, items)
	return data, items
}

// TestDamagedFile flips every byte of a file in turn, and checks that
// reading it in full gives an error or the right content.
func TestDamagedFile(t *testing.T) {
	t.Parallel()
	data, items := smallFile(t)
	damagedFile := slices.Clone(data)
	refused := 0
	for k := range data {
		damagedFile[k] ^= 0xff
		if err := readFile(damagedFile, items); err != nil {
			refused++
			checkNamed(t, err)
		}
		damagedFile[k] = data[k]
	}
	t.Logf("%d of %d flipped bytes refused", refused, len(data))
}

// TestCutFile reads every cut of a file, and checks that each gives an
// error.
func TestCutFile(t *testing.T) {
	t.Parallel()
	data, items := smallFile(t)
	for n := range data {
		err := readFile(data[:n], items)
		if err == nil {
			t.Fatalf("a file cut to %d bytes of %d was read", n, len(data))
		}
		checkNamed(t, err)
	}
}

// readFile reads data in every way, and fails when it gives content other
// than items without an error.
func readFile(data []byte, items []Item) error {
	p, err := Read(data)
	if err != nil {
		return err
	}
	if err := readsBack(p, items); err != nil {
		if _, ok := errors.AsType[*FormatError](err); !ok {
			panic("wrong content without an error: " + err.Error())
		}
		return err
	}
	return nil
}

func checkNamed(t *testing.T, err error) {
	t.Helper()
	if fe, ok := errors.AsType[*FormatError](err); !ok || fe.Part == "" {
		t.Fatalf("the error names no part: %v", err)
	}
}

func TestHeader(t *testing.T) {
	t.Parallel()
	data, _ := write(t, nil, []Item{{ID: "a", Head: []byte("h")}})
	if !IsPacked(data) || data[0] != 0 || IsPacked([]byte("pmo 1\n")) {
		t.Fatal("IsPacked")
	}
	for _, c := range []struct {
		data []byte
		want string
	}{
		{[]byte("pmo 1\n\n== a\n"), "text form"},
		{[]byte("hello"), "not a packed store"},
		{append([]byte(Magic), 2), "format is 2"},
		{func() []byte { d := slices.Clone(data); d[len(Magic)] = Version + 1; return d }(), "a newer pmo"},
		{[]byte(Magic), "cut short"},
		{data[:len(data)-1], fmt.Sprintf("the file has %d bytes, not %d", len(data)-1, len(data))},
		{nil, "not a packed store"},
	} {
		_, err := Read(c.data)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: %v, want %q", c.data, err, c.want)
		}
		checkNamed(t, err)
	}
}

func TestItemNotThere(t *testing.T) {
	t.Parallel()
	_, p := write(t, nil, []Item{{ID: "b"}, {ID: "d"}})
	for _, id := range []string{"a", "c", "e", ""} {
		if _, ok, err := p.Item(id); ok || err != nil {
			t.Errorf("%q: %v %v", id, ok, err)
		}
	}
}

// TestReadAfterSharesTheBase checks that a version on the base of the one
// before takes the base with what is unpacked of it and reads back whole,
// and that one on another base, or damaged on the same base, does not
// pass for it.
func TestReadAfterSharesTheBase(t *testing.T) {
	t.Parallel()
	data, items := smallFile(t)
	first, err := Read(data)
	if err != nil {
		t.Fatal(err)
	}
	if err := readsBack(first, items); err != nil {
		t.Fatal(err)
	}
	later := slices.Clone(items)
	later[0].Head = append(slices.Clone(later[0].Head), "status: done\n"...)
	laterData, _ := write(t, first, later)
	next, err := ReadAfter(first, laterData)
	if err != nil {
		t.Fatal(err)
	}
	if next.base != first.base {
		t.Error("the base that both versions hold was read again")
	}
	for p, want := range map[*Pack][]Item{next: later, first: items} {
		if err := readsBack(p, want); err != nil {
			t.Error(err)
		}
	}

	otherData, _ := write(t, nil, later)
	other, err := ReadAfter(next, otherData)
	if err != nil {
		t.Fatal(err)
	}
	if other.base == first.base {
		t.Error("a version with a base of its own took the one before")
	}
	if err := readsBack(other, later); err != nil {
		t.Error(err)
	}

	for _, at := range []int{headerSize + 1, headerSize + len(first.base.raw)/2, len(laterData) - 1} {
		broken := slices.Clone(laterData)
		broken[at] ^= 0xff
		if _, err := ReadAfter(first, broken); err == nil {
			t.Errorf("a version with byte %d flipped was read after a sound one", at)
		}
	}
}

// TestReadsByNeed checks that the IDs and the heads are read without
// unpacking a body, and one item by unpacking its own segment and the first.
func TestReadsByNeed(t *testing.T) {
	t.Parallel()
	data, items := smallFile(t)
	p, err := Read(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Entries()) != len(items) || p.base.headsDone {
		t.Fatal("the entries unpacked the heads")
	}
	if _, err := p.Heads(); err != nil || unpackedSegments(p) != 0 {
		t.Fatalf("the heads unpacked %d segments: %v", unpackedSegments(p), err)
	}
	last := p.base.ids[len(p.base.ids)-1]
	if _, ok, err := p.Item(last); !ok || err != nil || unpackedSegments(p) != 2 {
		t.Fatalf("one item unpacked %d segments: %v %v", unpackedSegments(p), ok, err)
	}
}

func unpackedSegments(p *Pack) int {
	n := 0
	for _, s := range p.base.segRaw {
		if s != nil {
			n++
		}
	}
	return n
}
