package merge

import (
	"bytes"
	"testing"

	"github.com/jinhuang712/pmo/internal/store"
)

// packedOf gives the packed form of a text store.
func packedOf(t *testing.T, text string) []byte {
	t.Helper()
	m, err := store.Parse([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	m.Pack()
	data, err := m.File()
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// mergeForms merges three files and gives the result in text form, and whether it was packed.
func mergeForms(t *testing.T, b, o, th []byte) (string, bool, []byte) {
	t.Helper()
	out, cs, err := Merge(b, o, th)
	if err != nil || len(cs) != 0 {
		t.Fatalf("%v %v", err, cs)
	}
	m, err := store.Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	return string(m.Bytes()), m.Form == store.PackedForm, out
}

// A merge of packed sides is packed, on the file of ours, and has the same content as the merge of their texts.
func TestPackedSidesMergePacked(t *testing.T) {
	b := file2(nil, base("ant"), base("bee"))
	o := file2(nil, base("ant", "priority: P1"), base("bee"))
	th := file2(nil, base("ant"), base("bee", "priority: P2"))
	want, _ := run(t, b, o, th)
	ours := packedOf(t, o)
	got, packed, out := mergeForms(t, packedOf(t, b), ours, packedOf(t, th))
	if got != want || !packed {
		t.Fatalf("packed %v:\n%s\nwant\n%s", packed, got, want)
	}
	if n := baseLen(ours); !bytes.Equal(out[17:17+n], ours[17:17+n]) {
		t.Fatal("the result is not written on the base of ours")
	}
}

// One side upgraded and packed, the other still of version 1: the result is packed, and a step the text side
// changed comes to the link.
func TestPackedAndVersion1Merge(t *testing.T) {
	cp := item("road", []string{"kind: checkpoint", "title: Road", "rank: a", "link: delivers ant"}, "")
	b := file(base("ant", "step: a"), cp)
	th := file(base("ant", "step: b"), cp)
	got, packed, _ := mergeForms(t, []byte(b), packedOf(t, b), []byte(th))
	want := file2(nil, base("ant"), road("delivers ant step=b"))
	if got != want || !packed {
		t.Fatalf("packed %v:\n%s\nwant\n%s", packed, got, want)
	}
	got, packed, _ = mergeForms(t, []byte(b), []byte(th), packedOf(t, b))
	if got != want || !packed {
		t.Fatalf("theirs packed: packed %v:\n%s", packed, got)
	}
}

// baseLen reads the length of the base from the header of a packed file.
func baseLen(data []byte) int {
	return int(data[5]) | int(data[6])<<8 | int(data[7])<<16 | int(data[8])<<24
}
