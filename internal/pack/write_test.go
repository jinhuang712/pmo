package pack

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jinhuang712/pmo/internal/testutil"
	"github.com/klauspost/compress/zstd"
)

// idChars are the characters an ID may hold, by "IDs" in specs/FORMAT.md.
const idChars = "abcdefghijklmnopqrstuvwxyz0123456789-"

// randomID returns an ID by the rules of the format: 2 to 40 characters,
// starting with a letter and not ending with a hyphen.
func randomID(rng *testutil.Rng) string {
	n := 2 + rng.Intn(39)
	b := []byte{idChars[rng.Intn(26)]}
	for len(b) < n-1 {
		c := idChars[rng.Intn(len(idChars))]
		if c == '-' && b[len(b)-1] == '-' {
			continue
		}
		b = append(b, c)
	}
	return string(append(b, idChars[rng.Intn(len(idChars)-1)]))
}

// randomText returns n bytes of words, with now and then a zero byte or
// bytes that are not UTF-8.
func randomText(rng *testutil.Rng, n int) []byte {
	words := []string{"status: ", "agreed\n", "the ", "store ", "packs ", "\x00", "\xff\xfe", "item ", "body\n"}
	var b []byte
	for len(b) < n {
		b = append(b, words[rng.Intn(len(words))]...)
	}
	return b[:n]
}

func shuffle(rng *testutil.Rng, items []Item) {
	for i := len(items) - 1; i > 0; i-- {
		j := rng.Intn(i + 1)
		items[i], items[j] = items[j], items[i]
	}
}

// randomItems returns n items with unique IDs.
func randomItems(rng *testutil.Rng, n int) []Item {
	seen := map[string]bool{}
	var items []Item
	for len(items) < n {
		id := randomID(rng)
		if seen[id] {
			continue
		}
		seen[id] = true
		items = append(items, Item{ID: id, Head: randomText(rng, rng.Intn(300)), Body: randomText(rng, rng.Intn(3000))})
	}
	return items
}

func write(t testing.TB, prev *Pack, items []Item) ([]byte, *Pack) {
	t.Helper()
	data, err := Write(prev, items)
	if err != nil {
		t.Fatal(err)
	}
	return readWritten(t, data, items)
}

func readWritten(t testing.TB, data []byte, items []Item) ([]byte, *Pack) {
	t.Helper()
	p, err := Read(data)
	if err != nil {
		t.Fatal(err)
	}
	checkReads(t, p, items)
	return data, p
}

// checkReads checks every way of reading p against items.
func checkReads(t testing.TB, p *Pack, items []Item) {
	t.Helper()
	if err := readsBack(p, items); err != nil {
		t.Fatal(err)
	}
}

// readsBack reads p in every way and says how it differs from items.
func readsBack(p *Pack, items []Item) error {
	want, err := sortItems(items)
	if err != nil {
		return err
	}
	if err := sameEntries(p.Entries(), want); err != nil {
		return err
	}
	heads, err := p.Heads()
	if err != nil {
		return err
	}
	if len(heads) != len(want) {
		return fmt.Errorf("read %d heads, want %d", len(heads), len(want))
	}
	for i := range heads {
		if heads[i].ID != want[i].ID || !bytes.Equal(heads[i].Head, want[i].Head) || heads[i].Body != nil {
			return fmt.Errorf("head of %q differs", want[i].ID)
		}
	}
	for _, it := range want {
		got, ok, err := p.Item(it.ID)
		if err != nil {
			return err
		}
		if !ok || !sameItems([]Item{got}, []Item{it}) {
			return fmt.Errorf("item %q differs", it.ID)
		}
	}
	all, err := p.Items()
	if err != nil {
		return err
	}
	if !sameItems(all, want) {
		return fmt.Errorf("items differ")
	}
	return nil
}

func sameEntries(got []Entry, want []Item) error {
	if len(got) != len(want) {
		return fmt.Errorf("%d entries, want %d", len(got), len(want))
	}
	for i, e := range got {
		if e.ID != want[i].ID || e.Sum != Fingerprint(want[i]) {
			return fmt.Errorf("entry %d is %q, want %q", i, e.ID, want[i].ID)
		}
	}
	return nil
}

func TestEmptyAndOneItem(t *testing.T) {
	t.Parallel()
	data, p := write(t, nil, nil)
	if p.Len() != 0 || len(data) == 0 {
		t.Fatalf("empty store: %d items, %d bytes", p.Len(), len(data))
	}
	_, p = write(t, p, []Item{{ID: "one", Head: []byte("title: One\n")}})
	_, p = write(t, p, []Item{{ID: "one", Head: []byte("title: One\n"), Body: []byte("text\n")}})
	write(t, p, nil)
	write(t, nil, []Item{{ID: "a"}})
}

func TestEveryIDCharacter(t *testing.T) {
	t.Parallel()
	items := []Item{
		{ID: "abcdefghijklmnopqrstuvwxyz", Head: []byte("h")},
		{ID: "a0123456789", Head: []byte("h")},
		{ID: "a-b-c-d", Head: []byte("h")},
		{ID: "z9"},
		{ID: "x" + strings.Repeat("a-", 19) + "z"},
		{ID: "a-z0-9"},
	}
	_, p := write(t, nil, items)
	items = append(items, Item{ID: "a-new-0", Body: []byte("b")}, Item{ID: "a0", Head: []byte("x")})
	write(t, p, items)
}

func TestZeroBytesAndInvalidUTF8(t *testing.T) {
	t.Parallel()
	items := []Item{
		{ID: "zero", Head: []byte{0, 0, 0}, Body: []byte{0}},
		{ID: "bad", Head: []byte{0xff, 0xfe, 0x80}, Body: []byte("\xc3\x28 \xa0\xa1")},
		{ID: "id\x00with\xffbytes", Head: []byte("h"), Body: []byte("b")},
	}
	_, p := write(t, nil, items)
	items[0].Body = []byte{0, 0xff, 0}
	write(t, p, items)
}

func TestBodyLargerThanASegment(t *testing.T) {
	t.Parallel()
	rng := testutil.NewRng(1)
	items := randomItems(rng, 20)
	items[3].Body = randomText(rng, 2*SegmentSize+1000)
	items[9].Body = randomText(rng, SegmentSize)
	_, p := write(t, nil, items)
	if len(p.base.segs) < 3 {
		t.Fatalf("%d segments, want 3 or more", len(p.base.segs))
	}
	items[9].Body = append(items[9].Body, "more\n"...)
	items = append(items, Item{ID: "zz-large", Body: randomText(rng, SegmentSize+5)})
	write(t, p, items)
}

// TestKindsOfChange adds, changes, removes and adds again, and checks the
// entries that each version holds.
func TestKindsOfChange(t *testing.T) {
	t.Parallel()
	rng := testutil.NewRng(3)
	items := randomItems(rng, 50)
	slices.SortFunc(items, func(a, b Item) int { return strings.Compare(a.ID, b.ID) })
	_, p := write(t, nil, items)
	removed := items[10]
	v2 := slices.Clone(items)
	v2[1].Head = append(slices.Clone(v2[1].Head), "status: done\n"...)
	v2[2].Body = append(slices.Clone(v2[2].Body), "one more line\n"...)
	v2 = slices.Delete(v2, 10, 11)
	v2 = append(v2, Item{ID: "aaa-new", Head: []byte("title: New\n"), Body: []byte("new\n")})
	_, p2 := write(t, p, v2)
	if got := ops(p2); got != "10:removed 1:changed 2:changed aaa-new:added" {
		t.Fatalf("entries: %s", got)
	}
	v3 := slices.Clone(v2)
	v3[1] = items[1] // back as it is in the base
	v3 = append(v3, removed)
	_, p3 := write(t, p2, v3)
	if got := ops(p3); got != "2:changed aaa-new:added" {
		t.Fatalf("entries: %s", got)
	}
	removed.Head = []byte("title: Back, changed\n")
	v3[len(v3)-1] = removed
	_, p4 := write(t, p3, v3)
	if got := ops(p4); got != "10:changed 2:changed aaa-new:added" {
		t.Fatalf("entries: %s", got)
	}
}

// ops lists the change entries of p, an item of the base by its place.
func ops(p *Pack) string {
	names := []string{"removed", "changed", "added"}
	var out []string
	for _, ch := range p.changes {
		name := ch.id
		if ch.at >= 0 {
			name = fmt.Sprint(ch.at)
		}
		out = append(out, name+":"+names[ch.op])
	}
	slices.Sort(out)
	return strings.Join(out, " ")
}

// TestOrderDoesNotMatter writes the same items in several orders, on no
// file and on the same file, and gets the same bytes.
func TestOrderDoesNotMatter(t *testing.T) {
	t.Parallel()
	rng := testutil.NewRng(5)
	items := randomItems(rng, 300)
	first, prev := write(t, nil, items)
	next := slices.Clone(items)
	next[7].Body = append(slices.Clone(next[7].Body), "changed\n"...)
	next = append(next[:20], randomItems(rng, 5)...)
	want, _ := write(t, prev, next)
	for i := range 5 {
		baseItems := slices.Clone(items)
		nextItems := slices.Clone(next)
		shuffle(rng, baseItems)
		shuffle(rng, nextItems)
		t.Run(fmt.Sprintf("order-%d", i), func(t *testing.T) {
			t.Parallel()
			if got, _ := write(t, nil, baseItems); !bytes.Equal(got, first) {
				t.Fatal("a new base differs with the order of the items")
			}
			if got, _ := write(t, prev, nextItems); !bytes.Equal(got, want) {
				t.Fatal("the changes differ with the order of the items")
			}
		})
	}
}

// otherCompressor packs at another level, so that its bytes differ from
// those of the compressor the package uses.
func otherCompressor(src, dict []byte, _ zstd.EncoderLevel) []byte {
	if len(src) == 0 {
		return nil
	}
	opts := []zstd.EOption{zstd.WithEncoderLevel(zstd.SpeedFastest), zstd.WithEncoderCRC(false), zstd.WithSingleSegment(true)}
	if len(dict) > 0 {
		opts = append(opts, zstd.WithEncoderDictRaw(0, dict))
	}
	enc, err := zstd.NewWriter(nil, opts...)
	if err != nil {
		panic(err)
	}
	return enc.EncodeAll(src, nil)[len(frameMagic):]
}

// TestKeptBytes writes three versions on one base, the third with a
// compressor that gives other bytes, and checks that the base and the entry
// of an item that did not change since are the same bytes in all of them.
func TestKeptBytes(t *testing.T) {
	rng := testutil.NewRng(7)
	items := randomItems(rng, 200)
	v1, p1 := write(t, nil, items)
	items[5].Body = append(slices.Clone(items[5].Body), "first change\n"...)
	v2, p2 := write(t, p1, items)
	items[9].Head = append(slices.Clone(items[9].Head), "second change\n"...)
	compress = otherCompressor
	defer func() { compress = zstdCompress }()
	v3, p3 := write(t, p2, items)
	baseLen := len(p1.base.raw)
	if !bytes.Equal(v1[headerSize:headerSize+baseLen], v3[headerSize:headerSize+baseLen]) {
		t.Fatal("the base changed")
	}
	old, kept := entryData(t, p2, items[5].ID), entryData(t, p3, items[5].ID)
	if !bytes.Equal(old, kept) || !bytes.Contains(v2, old) || !bytes.Contains(v3, kept) {
		t.Fatal("the entry of an unchanged item was packed again")
	}
	fresh := entryData(t, p3, items[9].ID)
	if bytes.Equal(fresh, packedWith(t, p2, items[9], zstdCompress)) {
		t.Fatal("the other compressor gives the same bytes, so the test proves nothing")
	}
}

// entryData returns the data of the change entry of id.
func entryData(t *testing.T, p *Pack, id string) []byte {
	for _, ch := range p.changes {
		if ch.id == id {
			return append(slices.Clone(ch.head.data), ch.body.data...)
		}
	}
	t.Fatalf("no entry for %q", id)
	return nil
}

// packedWith packs the entry of it over the base of p with c.
func packedWith(t *testing.T, p *Pack, it Item, c compressor) []byte {
	saved := compress
	compress = c
	defer func() { compress = saved }()
	ch, err := packChange(p.base, it, Fingerprint(it), p.base.find(it.ID))
	if err != nil {
		t.Fatal(err)
	}
	return append(slices.Clone(ch.head.data), ch.body.data...)
}

// The last permitted byte is specified independently of needsNewBase.
func TestNeedsNewBaseBoundaries(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ share, min, base, last int }{
		{100, 8192, 0, 8192},
		{100, 8192, 100, 8192},
		{100, 8192, 8192, 8192},
		{100, 8192, 8193, 8193},
		{100, 8192, 20000, 20000},
		{150, 8192, 10000, 15000},
		{33, 0, 10001, 3300}, // 3300.33 bytes
		{1, 0, 150, 1},
		{100, 0, 0, 0},
	} {
		rule := baseRule{c.share, c.min}
		if rule.needsNewBase(c.base, 0) || rule.needsNewBase(c.base, c.last) || !rule.needsNewBase(c.base, c.last+1) {
			t.Errorf("share %d%%, minimum %d, base %d: expected a new base only above %d bytes",
				c.share, c.min, c.base, c.last)
		}
	}
}

// Measure the encoded change once and move the floor across it by one byte.
// write checks every read path after each real write.
func TestWriteNewBaseAtTheShare(t *testing.T) {
	t.Parallel()
	rng := testutil.NewRng(17)
	head := []byte("title: A\n")
	_, p := write(t, nil, []Item{{ID: "a", Head: head}})
	next := []Item{{ID: "a", Head: head, Body: randomText(rng, 2000)}}

	atFloor := func(floor int, prev *Pack, items []Item) ([]byte, *Pack) {
		t.Helper()
		data, err := (baseRule{100, floor}).write(prev, items)
		if err != nil {
			t.Fatal(err)
		}
		return readWritten(t, data, items)
	}
	data, kept := atFloor(1<<30, p, next)
	if !bytes.Equal(kept.base.raw, p.base.raw) {
		t.Fatal("a new base under a floor of 1 GB")
	}
	changesLen := len(data) - headerSize - len(p.base.raw)
	if changesLen <= len(p.base.raw) {
		t.Fatalf("changes of %d bytes on a base of %d: the base must be the smaller, so that the floor sets the limit",
			changesLen, len(p.base.raw))
	}

	if _, q := atFloor(changesLen, p, next); !bytes.Equal(q.base.raw, p.base.raw) || len(q.changes) != 1 {
		t.Fatalf("changes of %d bytes at a limit of %d: new base, %d changes", changesLen, changesLen, len(q.changes))
	}
	if _, q := atFloor(changesLen-1, p, next); bytes.Equal(q.base.raw, p.base.raw) || len(q.changes) != 0 {
		t.Fatalf("changes of %d bytes at a limit of %d: base kept, %d changes", changesLen, changesLen-1, len(q.changes))
	}

	// With no floor the actual encoded base must still absorb a small edit.
	_, large := write(t, nil, next)
	_, small := atFloor(0, large, append(next, Item{ID: "b", Head: head}))
	if !bytes.Equal(large.base.raw, small.base.raw) || len(small.changes) != 1 {
		t.Fatal("a small edit replaced the larger base")
	}
}

type newBaseCheck struct {
	k    int
	data []byte
	want []Item
	full bool
}

// TestNewBaseRule changes the 400 items of a store one by one, and checks
// over the whole sequence that a version has a new base exactly when its
// changes would pass the share, and that its content is the same either
// way. It is slow, so it runs only in the full suite; the two tests above
// check the rule fast.
func TestNewBaseRule(t *testing.T) {
	if testing.Short() {
		t.Skip("change 400 items one by one in the full suite")
	}
	t.Parallel()
	rng := testutil.NewRng(9)
	items := mustSort(t, randomItems(rng, 400))
	_, p := write(t, nil, items)
	rebased := 0
	checks := make([]newBaseCheck, 0, len(items))
	for k := range items {
		items[k].Body = randomText(rng, len(items[k].Body)+10)
		data, err := Write(p, items)
		if err != nil {
			t.Fatal(err)
		}
		next, err := Read(data)
		if err != nil {
			t.Fatal(err)
		}
		newBase := !bytes.Equal(next.base.raw, p.base.raw)
		changesLen := len(data) - headerSize - len(p.base.raw)
		if newBase {
			changesLen = rebasedChangesLen(t, k, p, next, items)
			rebased++
		} else {
			reuseUnpackedBase(next, p)
		}
		// allowed is the most bytes of changes the base may carry: RebaseShare
		// percent of it, counted as MinBase when smaller, rounded down. A whole
		// number of bytes passes a share exactly when it passes its floor.
		allowed := max(len(p.base.raw), MinBase) * RebaseShare / 100
		if newBase != (changesLen > allowed) {
			t.Fatalf("change %d: new base %v with %d bytes of changes, %d allowed", k, newBase, changesLen, allowed)
		}
		checks = append(checks, newBaseCheck{k: k, data: data, want: slices.Clone(items), full: newBase || k == len(items)-1})
		p = next
	}
	if rebased == 0 || rebased == len(items) {
		t.Fatalf("%d new bases in %d versions: the sequence must both keep and replace its base", rebased, len(items))
	}
	if err := verifyNewBaseChecks(checks); err != nil {
		t.Fatal(err)
	}
}

func rebasedChangesLen(t *testing.T, k int, prev, next *Pack, sorted []Item) int {
	t.Helper()
	if len(next.changes) != 0 {
		t.Fatalf("change %d: a new base with %d changes", k, len(next.changes))
	}
	// The changes this version would have put on the old base.
	changes, err := diff(prev, sorted, sumsOf(sorted))
	if err != nil {
		t.Fatal(err)
	}
	return len(appendChanges(nil, changes))
}

func verifyNewBaseChecks(checks []newBaseCheck) error {
	return parallel(len(checks), 1, func(lo, hi int) error {
		for _, c := range checks[lo:hi] {
			next, err := Read(c.data)
			if err != nil {
				return err
			}
			if c.full {
				if err := readsBack(next, c.want); err != nil {
					return fmt.Errorf("change %d: %w", c.k, err)
				}
				continue
			}
			got, err := next.Items()
			if err != nil {
				return fmt.Errorf("change %d: %w", c.k, err)
			}
			if !sameItems(got, c.want) {
				return fmt.Errorf("change %d does not read back", c.k)
			}
		}
		return nil
	})
}

// TestTinyStoreKeepsItsBase checks that a store of a few KB keeps its base
// over a change.
func TestTinyStoreKeepsItsBase(t *testing.T) {
	t.Parallel()
	rng := testutil.NewRng(11)
	items := randomItems(rng, 3)
	_, p := write(t, nil, items)
	items[0].Body = randomText(rng, 900)
	_, p2 := write(t, p, items)
	if !bytes.Equal(p.base.raw, p2.base.raw) {
		t.Fatalf("a store of %d bytes wrote a new base", len(p.base.raw))
	}
}

// TestTinyStoreTakesNewBase checks, with the shipped share, that a store
// smaller than MinBase writes a new base once its changes pass MinBase: a
// body of 9000 bytes that do not compress is stored as it is, so the
// changes take more than the 8192 bytes a small base counts as.
func TestTinyStoreTakesNewBase(t *testing.T) {
	t.Parallel()
	rng := testutil.NewRng(19)
	items := []Item{{ID: "a", Head: []byte("title: A\n")}, {ID: "b", Head: []byte("title: B\n")}}
	_, p := write(t, nil, items)
	if len(p.base.raw) >= MinBase {
		t.Fatalf("a base of %d bytes is not tiny", len(p.base.raw))
	}
	noise := make([]byte, 9000)
	for i := range noise {
		noise[i] = byte(rng.Intn(256) & 0xff)
	}
	items[1].Body = noise
	_, p2 := write(t, p, items)
	if bytes.Equal(p.base.raw, p2.base.raw) || len(p2.changes) != 0 {
		t.Fatalf("changes of over 9000 bytes kept a base of %d bytes", len(p.base.raw))
	}
}

func mustSort(t *testing.T, items []Item) []Item {
	sorted, err := sortItems(items)
	if err != nil {
		t.Fatal(err)
	}
	return sorted
}

func sumsOf(items []Item) []Sum {
	sums := make([]Sum, len(items))
	for i, it := range items {
		sums[i] = Fingerprint(it)
	}
	return sums
}

func TestWriteRefuses(t *testing.T) {
	t.Parallel()
	for _, items := range [][]Item{
		{{ID: ""}},
		{{ID: "a"}, {ID: "a"}},
		{{ID: strings.Repeat("a", maxIDLen+1)}},
	} {
		if _, err := Write(nil, items); err == nil {
			t.Errorf("%d items written", len(items))
		}
	}
}
