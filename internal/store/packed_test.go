package store

import (
	"bytes"
	"errors"
	"testing"

	"github.com/jinhuang712/pmo/internal/pack"
)

const packedExample = `pmo 2

write: ROADMAP.md

later: yes

== engine-works
kind: checkpoint

title: The engine works

rank: a0

link: delivers push-back step=a3

link: delivers writing-the-docs

== push-back
kind: feature

title: Push back

rank: a1

---
A body.
\== not an item, but a line of the body
\\== the same, with a backslash
`

// packed parses text and gives the bytes of its packed form.
func packed(t *testing.T, text string) []byte {
	t.Helper()
	m, err := Parse([]byte(text))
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

func TestPackedRoundTrip(t *testing.T) {
	data := packed(t, packedExample)
	if !IsPacked(data) {
		t.Fatalf("not packed: %q", data[:8])
	}
	m, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if m.Form != PackedForm || m.Version != 2 {
		t.Fatalf("form %v, version %d", m.Form, m.Version)
	}
	if got := string(m.Bytes()); got != packedExample {
		t.Fatalf("the text form differs:\n%s\nwant:\n%s", got, packedExample)
	}
	if body := m.Items["push-back"].Body; body != "A body.\n== not an item, but a line of the body\n\\== the same, with a backslash" {
		t.Fatalf("body %q", body)
	}
	again, err := m.File()
	if err != nil || !bytes.Equal(again, data) {
		t.Fatalf("an unchanged store must give the same bytes: %v", err)
	}
}

func TestPackedUIUXHeadsAndRoundTrip(t *testing.T) {
	text := "pmo 2\n\ndesign-base: shots/style guide.html\n\nprototype-dir: shots\n" +
		"\n== home\nkind: screen\n\nfile: shots/a b.png role=prototype\n\nlink: leads-to menu trigger=open\n"
	data := packed(t, text)
	for _, read := range []func([]byte) (*Model, error){Parse, parseHeads} {
		m, err := read(data)
		if err != nil {
			t.Fatal(err)
		}
		if got := string(m.Bytes()); got != text {
			t.Errorf("packed form rewrote fields:\n%s", got)
		}
		if got := m.Items["home"].FileRole("shots/a b.png"); got != "prototype" {
			t.Errorf("packed role = %q", got)
		}
	}
}

func TestPackedFromVersion1(t *testing.T) {
	m, err := Parse(packed(t, example))
	if err != nil {
		t.Fatal(err)
	}
	want, _ := Parse([]byte(example))
	want.Upgrade()
	if string(m.Bytes()) != string(want.Bytes()) {
		t.Fatalf("got\n%s\nwant\n%s", m.Bytes(), want.Bytes())
	}
}

// A change written on the file keeps the bytes of its base.
func TestPackedKeepsBase(t *testing.T) {
	data := packed(t, packedExample)
	m, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	m.Items["push-back"].Status = "done"
	next, err := m.File()
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(next, data) {
		t.Fatal("a change must change the file")
	}
	baseLen := int(data[5]) | int(data[6])<<8 | int(data[7])<<16 | int(data[8])<<24
	if !bytes.Equal(next[17:17+baseLen], data[17:17+baseLen]) {
		t.Fatal("the base changed")
	}
	back, err := Parse(next)
	if err != nil || back.Items["push-back"].Status != "done" {
		t.Fatalf("%v %+v", err, back)
	}
}

func TestPackedDamage(t *testing.T) {
	data := packed(t, packedExample)
	bad := bytes.Clone(data)
	bad[len(bad)-3] ^= 0xff
	_, err := Parse(bad)
	var fe *pack.FormatError
	if !errors.As(err, &fe) || fe.Part == "" {
		t.Fatalf("want an error that names the part, got %v", err)
	}
}

func TestPackedRefusesABadHead(t *testing.T) {
	data, err := pack.Write(nil, []pack.Item{{ID: "a-b", Head: []byte("kind feature\n")}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = Parse(data)
	var pe *PackedError
	if !errors.As(err, &pe) || pe.ID != "a-b" {
		t.Fatalf("got %v", err)
	}
}
