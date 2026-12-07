package store

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/jinhuang712/pmo/internal/testutil"
)

// The example of specs/FORMAT.md, byte for byte.
const example = `pmo 1

== a48w8
kind: feature

title: Push back

summary: the agent says what does not fit and why

status: verified

priority: P1

parent: gp1xf

rank: a2

link: blocks k7f3q

---
The agent names the part of the idea that does not fit.
See [[k7f3q]] for how a rejected point is dropped.

== gp1xf
kind: feature

title: Writing the docs with you

status: building

rank: a0
`

func TestExampleRoundTrip(t *testing.T) {
	m, err := Parse([]byte(example))
	if err != nil {
		t.Fatal(err)
	}
	if got := string(m.Bytes()); got != example {
		t.Fatalf("round trip differs:\n%s\nwant:\n%s", got, example)
	}
	it := m.Items["a48w8"]
	if it.Title != "Push back" || it.Parent != "gp1xf" || it.Rank != "a2" || it.Priority != "P1" {
		t.Fatalf("fields wrong: %+v", it)
	}
	if len(it.Links) != 1 || it.Links[0] != (Link{"blocks", "k7f3q"}) {
		t.Fatalf("links wrong: %+v", it.Links)
	}
	if want := "The agent names the part of the idea that does not fit.\nSee [[k7f3q]] for how a rejected point is dropped."; it.Body != want {
		t.Fatalf("body %q", it.Body)
	}
}

func TestEmptyStore(t *testing.T) {
	m, err := Parse([]byte("pmo 1\n"))
	if err != nil || len(m.Items) != 0 {
		t.Fatal(err, m)
	}
	if string(m.Bytes()) != "pmo 1\n" {
		t.Fatalf("%q", m.Bytes())
	}
}

func TestVersionRefused(t *testing.T) {
	for _, in := range []string{"pmo 2\n", "pmo 0\n\n== a0000\nkind: x\n", "pmo 12\n"} {
		_, err := Parse([]byte(in))
		if !errors.Is(err, ErrVersion) {
			t.Errorf("%q: want ErrVersion, got %v", in, err)
		}
	}
	for _, in := range []string{"", "hello\n", "pmo\n", "pmo x\n", "== a0000\n", "pmo 01\n"} {
		if _, err := Parse([]byte(in)); err == nil {
			t.Errorf("%q: want an error", in)
		}
	}
}

func TestBadFilesRefused(t *testing.T) {
	cases := map[string]string{
		"bad id":         "pmo 1\n\n== zz\nkind: a\n",
		"id with i":      "pmo 1\n\n== a0i00\nkind: a\n",
		"digit first":    "pmo 1\n\n== 0abcd\nkind: a\n",
		"duplicate item": "pmo 1\n\n== abcde\nkind: a\n\n== abcde\nkind: a\n",
		"duplicate key":  "pmo 1\n\n== abcde\ntitle: a\n\ntitle: b\n",
		"empty value":    "pmo 1\n\n== abcde\ntitle: \n",
		"no colon":       "pmo 1\n\n== abcde\nhello\n",
		"bad key":        "pmo 1\n\n== abcde\nTitle: a\n",
		"bad link":       "pmo 1\n\n== abcde\nlink: blocks\n",
		"bad rank":       "pmo 1\n\n== abcde\nrank: A!\n",
		"stray text":     "pmo 1\n\nhello\n== abcde\n",
	}
	for name, in := range cases {
		if _, err := Parse([]byte(in)); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestIDAlphabetAndFirstLetter(t *testing.T) {
	re := regexp.MustCompile(`^[abcdefghjkmnpqrstvwxyz][0-9abcdefghjkmnpqrstvwxyz]{4}$`)
	seenFirst := map[byte]bool{}
	for range 20000 {
		id := RandomID()
		if !re.MatchString(id) || !ValidID(id) {
			t.Fatalf("bad id %q", id)
		}
		seenFirst[id[0]] = true
	}
	if len(seenFirst) != len(IDLetters) {
		t.Errorf("first letters seen: %d of %d", len(seenFirst), len(IDLetters))
	}
	for _, bad := range []string{"", "abcd", "abcdef", "0abcd", "aiabc", "alabc", "aoabc", "auabc", "Aabcd", "a-bcd"} {
		if ValidID(bad) {
			t.Errorf("%q should be invalid", bad)
		}
	}
	if !ValidID("a48w8") || !ValidID("gp1xf") || !ValidID("k7f3q") {
		t.Error("ids of the example must be valid")
	}
}

func TestNewIDDrawsAgainOnCollision(t *testing.T) {
	calls := 0
	id := newID(func(string) bool { calls++; return calls < 5 })
	if calls != 5 || !ValidID(id) {
		t.Fatalf("calls=%d id=%q", calls, id)
	}
}

func TestBodyEscapeBothWays(t *testing.T) {
	bodies := []string{
		"== looks like an item",
		"\\== one backslash",
		"\\\\== two backslashes",
		"text\n== x\n\\== y\n\\\\\\== z\nmore",
		"== ",
		"=== not an item start",
		"==not",
		"a\n\n\nb",
		"---\nstill body\n---",
		"  indented\n\ttabbed  ",
	}
	for _, body := range bodies {
		m := New()
		m.Put(&Item{ID: "a0000", Kind: "k", Title: "t", Status: "s", Rank: "a", Body: body})
		m.Put(&Item{ID: "b0000", Kind: "k", Title: "t", Status: "s", Rank: "b", Body: "second"})
		raw := m.Bytes()
		// No body line may read as the start of an item.
		for _, line := range strings.Split(string(raw), "\n")[1:] {
			if strings.HasPrefix(line, "== ") && !regexp.MustCompile(`^== [0-9a-z]{5}$`).MatchString(line) {
				t.Fatalf("body %q leaked an item line %q", body, line)
			}
		}
		back, err := Parse(raw)
		if err != nil {
			t.Fatalf("body %q: %v", body, err)
		}
		if len(back.Items) != 2 {
			t.Fatalf("body %q: %d items", body, len(back.Items))
		}
		if got := back.Items["a0000"].Body; got != body {
			t.Fatalf("body %q came back as %q", body, got)
		}
		if !bytes.Equal(back.Bytes(), raw) {
			t.Fatalf("body %q: second write differs", body)
		}
	}
	// the written form has exactly one more backslash
	m := New()
	m.Put(&Item{ID: "a0000", Body: "\\\\== x"})
	if !strings.Contains(string(m.Bytes()), "\n\\\\\\== x\n") {
		t.Fatalf("expected three backslashes: %q", m.Bytes())
	}
}

func TestBodyTrimsEmptyLinesOnly(t *testing.T) {
	in := "pmo 1\n\n== a0000\nkind: k\n\n---\n\n\nfirst\n\nlast\n\n\n\n== b0000\nkind: k\n"
	m, err := Parse([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Items["a0000"].Body; got != "first\n\nlast" {
		t.Fatalf("%q", got)
	}
}

func TestUnknownKeysSurvive(t *testing.T) {
	in := "pmo 1\n\n== a0000\nkind: feature\n\ntitle: T\n\nstatus: idea\n\nrank: a\n\nzeta: 2\n\nalpha: b\n\nalpha: a\n\nowner-name: me\n\nlink: relates b0000\n\nlink: blocks b0000\n\n---\nbody\n"
	m, err := Parse([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	out := string(m.Bytes())
	// unknown keys sorted by key and value, after rank, before links
	want := "pmo 1\n\n== a0000\nkind: feature\n\ntitle: T\n\nstatus: idea\n\nrank: a\n\nalpha: a\n\nalpha: b\n\nowner-name: me\n\nzeta: 2\n\nlink: blocks b0000\n\nlink: relates b0000\n\n---\nbody\n"
	if out != want {
		t.Fatalf("got:\n%s\nwant:\n%s", out, want)
	}
	back, _ := Parse([]byte(out))
	if string(back.Bytes()) != out {
		t.Fatal("not stable")
	}
	if len(back.Items["a0000"].Extra) != 4 {
		t.Fatalf("%+v", back.Items["a0000"].Extra)
	}
}

func TestCRLFAndMissingFinalNewline(t *testing.T) {
	m, err := Parse([]byte("pmo 1\r\n\r\n== a0000\r\nkind: k\r\n\r\n---\r\nline"))
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Items["a0000"].Body; got != "line" {
		t.Fatalf("%q", got)
	}
	if !strings.HasSuffix(string(m.Bytes()), "line\n") || strings.Contains(string(m.Bytes()), "\r") {
		t.Fatalf("%q", m.Bytes())
	}
}

type itemSpec struct {
	id, kind, title, summary, status, prio, parent, rank, body string
	links                                                      []Link
	extra                                                      []KV
}

func canonicalSpecs() []itemSpec {
	ids := []string{"a0000", "b1234", "c9z9z", "d5555", "ejkmn", "f0f0f", "gxyz1", "h7h7h"}
	var specs []itemSpec
	for i, id := range ids {
		s := itemSpec{id: id, kind: "feature", title: fmt.Sprintf("Item %d", i), status: "idea", rank: fmt.Sprintf("a%d", i)}
		if i%2 == 0 {
			s.summary = "sum " + id
		}
		if i%3 == 0 {
			s.prio = "P1"
		}
		if i > 0 {
			s.parent = ids[i/2]
		}
		if i%2 == 1 {
			s.body = "body of " + id + "\n== tricky\nand [[a0000]]"
		}
		for j := range i % 4 {
			s.links = append(s.links, Link{[]string{"blocks", "relates", "delivers"}[j%3], ids[(i+j+1)%len(ids)]})
		}
		if i%3 == 1 {
			s.extra = []KV{{"zz", "1"}, {"aa", "2"}, {"aa", "1"}}
		}
		specs = append(specs, s)
	}
	return specs
}

type buildOp struct {
	id     string
	create bool
	run    func(it *Item)
}

func opsOf(specs []itemSpec) []buildOp {
	var ops []buildOp
	for _, s := range specs {
		ops = append(ops, buildOp{id: s.id, create: true})
		set := func(f func(it *Item)) { ops = append(ops, buildOp{id: s.id, run: f}) }
		set(func(it *Item) { it.Kind = s.kind })
		set(func(it *Item) { it.Title = s.title })
		set(func(it *Item) { it.Summary = s.summary })
		set(func(it *Item) { it.Status = s.status })
		set(func(it *Item) { it.Priority = s.prio })
		set(func(it *Item) { it.Parent = s.parent })
		set(func(it *Item) { it.Rank = s.rank })
		set(func(it *Item) { it.Body = s.body })
		for _, l := range s.links {
			set(func(it *Item) { it.AddLink(l) })
		}
		for _, kv := range s.extra {
			set(func(it *Item) { it.Extra = append(it.Extra, kv) })
		}
	}
	return ops
}

// buildInRandomOrder runs every operation once, in a random order in which an item exists before its fields are set.
func buildInRandomOrder(ops []buildOp, rng *testutil.Rng) *Model {
	m := New()
	for len(ops) > 0 {
		j := rng.Intn(len(ops))
		o := ops[j]
		if !o.create && !m.Exists(o.id) {
			continue
		}
		if o.create {
			m.Put(&Item{ID: o.id})
		} else {
			o.run(m.Items[o.id])
		}
		ops = append(ops[:j:j], ops[j+1:]...)
	}
	return m
}

// Build the same set of items through random orders of operations: the bytes must not differ.
func TestCanonicalProperty(t *testing.T) {
	ops := opsOf(canonicalSpecs())
	first := buildInRandomOrder(ops, testutil.NewRng(1)).Bytes()
	for seed := uint64(2); seed < 60; seed++ {
		got := buildInRandomOrder(ops, testutil.NewRng(seed)).Bytes()
		if !bytes.Equal(got, first) {
			t.Fatalf("seed %d gave different bytes:\n%s\n---\n%s", seed, got, first)
		}
	}
	back, err := Parse(first)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(back.Bytes(), first) {
		t.Fatal("parse then write changed the bytes")
	}
}

func TestRefs(t *testing.T) {
	got := Refs("see [[a0000]] and [[b1111]], again [[a0000]], not [[Has Space]] nor [[]]")
	if len(got) != 2 || got[0] != "a0000" || got[1] != "b1111" {
		t.Fatalf("%v", got)
	}
}

func TestFindLoadUpdate(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "a", "b")
	if err := os.MkdirAll(sub, 0o750); err != nil {
		t.Fatal(err)
	}
	if _, err := Find(sub); !errors.Is(err, ErrNoStore) {
		// a project.pmo above the temp dir would be a surprise, but not our bug
		t.Logf("Find without a store: %v", err)
	}
	path := filepath.Join(dir, FileName)
	if err := os.WriteFile(path, []byte("pmo 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := Find(sub)
	if err != nil {
		t.Fatal(err)
	}
	if rp, _ := filepath.EvalSymlinks(got); rp != mustEval(t, path) {
		t.Fatalf("Find gave %s want %s", got, path)
	}
	// a failing fn leaves the file alone
	boom := errors.New("boom")
	if err := Update(path, func(m *Model) error { m.Put(&Item{ID: "a0000"}); return boom }, nil); !errors.Is(err, boom) {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Clean(path)); string(b) != "pmo 1\n" {
		t.Fatalf("file changed: %q", b)
	}
}

func mustEval(t *testing.T, p string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestUpdateConcurrent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, FileName)
	if err := os.WriteFile(path, []byte("pmo 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Go(func() {
			err := Update(path, func(m *Model) error {
				m.Put(&Item{ID: m.NewID(), Kind: "k", Title: fmt.Sprint(i), Status: "s", Rank: "a"})
				return nil
			}, nil)
			if err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	m, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Items) != 20 {
		t.Fatalf("%d items landed, want 20", len(m.Items))
	}
}

func TestRefsInsideCodeAreNotRefs(t *testing.T) {
	body := "real [[a0000]] here\n" +
		"inline `[[b0000]]` and ``[[c0000]] with ` inside`` and \\`[[d0000]]\\` escaped\n" +
		"```go\n[[e0000]]\n```\n" +
		"~~~\n[[f0000]]\n```\nstill inside\n~~~\n" +
		"after [[g0000]]\n" +
		"```\nunclosed [[h0000]]\n"
	got := Refs(body)
	want := []string{"a0000", "d0000", "g0000"}
	if len(got) != len(want) {
		t.Fatalf("Refs = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("Refs = %v, want %v", got, want)
		}
	}
	out := MapRefs(body, func(id string) string { return "<" + id + ">" })
	for _, keep := range []string{"`[[b0000]]`", "``[[c0000]] with ` inside``", "[[e0000]]", "[[f0000]]", "[[h0000]]"} {
		if !strings.Contains(out, keep) {
			t.Errorf("%s should be untouched in:\n%s", keep, out)
		}
	}
	if !strings.Contains(out, "real <a0000> here") || !strings.Contains(out, "after <g0000>") {
		t.Errorf("real references not mapped:\n%s", out)
	}
	if MapRefs("no refs", func(string) string { return "x" }) != "no refs" {
		t.Error("a body without references must not change")
	}
}
