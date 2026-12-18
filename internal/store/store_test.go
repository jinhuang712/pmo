package store

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	"github.com/jinhuang712/pmo/internal/testutil"
)

// The example of specs/FORMAT.md, byte for byte.
const example = `pmo 1

== push-back
kind: feature

title: Push back

summary: the agent says what does not fit and why

status: verified

priority: P1

parent: writing-the-docs

rank: a2

link: blocks drop-a-point

---
The agent names the part of the idea that does not fit.
See [[drop-a-point]] for how a rejected point is dropped.

== writing-the-docs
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
	it := m.Items["push-back"]
	if it.Title != "Push back" || it.Parent != "writing-the-docs" || it.Rank != "a2" || it.Priority != "P1" {
		t.Fatalf("fields wrong: %+v", it)
	}
	if len(it.Links) != 1 || it.Links[0] != (Link{"blocks", "drop-a-point"}) {
		t.Fatalf("links wrong: %+v", it.Links)
	}
	if want := "The agent names the part of the idea that does not fit.\nSee [[drop-a-point]] for how a rejected point is dropped."; it.Body != want {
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
	for _, in := range []string{"pmo 3\n", "pmo 0\n\n== a0000\nkind: x\n", "pmo 12\n"} {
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
		"bad id":          "pmo 1\n\n== z\nkind: a\n",
		"id with capital": "pmo 1\n\n== Abcde\nkind: a\n",
		"double hyphen":   "pmo 1\n\n== a--b\nkind: a\n",
		"bad was":         "pmo 1\n\n== abcde\nwas: A_b\n",
		"digit first":     "pmo 1\n\n== 0abcd\nkind: a\n",
		"trailing hyphen": "pmo 1\n\n== abcd-\nkind: a\n",
		"duplicate item":  "pmo 1\n\n== abcde\nkind: a\n\n== abcde\nkind: a\n",
		"duplicate key":   "pmo 1\n\n== abcde\ntitle: a\n\ntitle: b\n",
		"empty value":     "pmo 1\n\n== abcde\ntitle: \n",
		"no colon":        "pmo 1\n\n== abcde\nhello\n",
		"bad key":         "pmo 1\n\n== abcde\nTitle: a\n",
		"bad link":        "pmo 1\n\n== abcde\nlink: blocks\n",
		"bad rank":        "pmo 1\n\n== abcde\nrank: A!\n",
		"stray text":      "pmo 1\n\nhello\n== abcde\n",
	}
	for name, in := range cases {
		if _, err := Parse([]byte(in)); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestIDRules(t *testing.T) {
	good := []string{"ab", "push-back", "writing-the-docs", "a0000", "gp1xf", "x1", "a-b-c", "abcde", "i", "文档", "文档-英文", "readme-文档-1", "привет", strings.Repeat("a", 40), strings.Repeat("文", 40)}
	for _, id := range good {
		if utf8.RuneCountInString(id) >= 2 && !ValidID(id) {
			t.Errorf("%q should be valid", id)
		}
	}
	bad := []string{"", "i", "a", "文", "-ab", "ab-", "a--b", "1ab", "1文档", "Ab", "a_b", "a b", "é1", "Привет", "a.b", strings.Repeat("a", 41), strings.Repeat("文", 41)}
	for _, id := range bad {
		if ValidID(id) {
			t.Errorf("%q should be invalid", id)
		}
	}
	if !ValidID("erwmv") || !ValidID("a48w8") {
		t.Error("the 5-character IDs of earlier stores stay valid")
	}
}

func TestSlug(t *testing.T) {
	cases := []struct {
		title, want string
		ok          bool
	}{
		{"Push back", "push-back", true},
		{"  Writing the docs, with you!  ", "writing-the-docs-with-you", true},
		{"What's this -- really? (v2)", "what-s-this-really-v2", true},
		{"UPPER Case", "upper-case", true},
		{"a very long title that goes on and on and on forever", "a-very-long-title-that-goes", true},
		{strings.Repeat("x", 50), strings.Repeat("x", 40), true},
		{"exactly forty characters long title okay", "exactly-forty-characters-long-title-okay", true},
		{"文档", "文档", true},
		{"文档（英文）", "文档-英文", true},
		{"它做什么", "它做什么", true},
		{"Привет мир", "привет-мир", true},
		{strings.Repeat("文", 45), strings.Repeat("文", 40), true},
		{"文", "文", false},
		{"2nd pass", "2nd-pass", false},
		{"  3 things", "3-things", false},
		{"A", "a", false},
		{"", "", false},
		{"!!!", "", false},
		{"Café menu", "cafe-menu", true},
		{"Cafe\u0301 menu", "cafe-menu", true},
		{"Straße nach Łódź", "strasse-nach-lodz", true},
		{"İstanbul Œuvre", "istanbul-oeuvre", true},
	}
	for _, c := range cases {
		got, ok := Slug(c.title)
		if ok != c.ok || (c.ok && got != c.want) {
			t.Errorf("Slug(%q) = %q, %v; want %q, %v", c.title, got, ok, c.want, c.ok)
		}
		if ok && !ValidID(got) {
			t.Errorf("Slug(%q) = %q is not a valid ID", c.title, got)
		}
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
	got := Refs("see [[a0000]], [[文档-英文]] and [[b1111]], again [[a0000]], not [[Has Space]] nor [[]]")
	if len(got) != 3 || got[0] != "a0000" || got[1] != "文档-英文" || got[2] != "b1111" {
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
}

func TestRejectedUpdateDoesNotPublish(t *testing.T) {
	for _, form := range []string{"text", "packed"} {
		t.Run(form, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), FileName)
			m := New()
			if form == "packed" {
				m.Pack()
			}
			before, err := m.File()
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, before, 0o600); err != nil {
				t.Fatal(err)
			}
			rejected := errors.New("rejected")
			err = Update(path, func(m *Model) error {
				m.Put(&Item{ID: "new", Kind: "task", Title: "Never published", Rank: "a"})
				return rejected
			}, func(*Model) error {
				t.Error("reported a rejected update as saved")
				return nil
			})
			if !errors.Is(err, rejected) {
				t.Fatalf("got %v, want the original rejection", err)
			}
			if after, err := os.ReadFile(filepath.Clean(path)); err != nil || !bytes.Equal(before, after) {
				t.Fatalf("rejection did not preserve the original file: %v", err)
			}
		})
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
				m.Put(&Item{ID: "item" + strings.Repeat("x", i+1), Kind: "k", Title: fmt.Sprint(i), Status: "s", Rank: "a"})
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

func TestWasIsKnownRepeatableAndSorted(t *testing.T) {
	in := "pmo 1\n\n== new-name\nkind: feature\n\ntitle: T\n\nstatus: idea\n\nrank: a\n\nwas: zeta\n\nwas: alpha-one\n\nzz: 1\n\nlink: blocks other\n"
	m, err := Parse([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	it := m.Items["new-name"]
	if len(it.Was) != 2 || len(it.Extra) != 1 {
		t.Fatalf("was %v extra %v", it.Was, it.Extra)
	}
	want := "pmo 1\n\n== new-name\nkind: feature\n\ntitle: T\n\nstatus: idea\n\nrank: a\n\nwas: alpha-one\n\nwas: zeta\n\nzz: 1\n\nlink: blocks other\n"
	if got := string(m.Bytes()); got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestFormerIDsResolvePointers(t *testing.T) {
	text := "pmo 1\n" +
		"\n== new-name\nkind: k\n\ntitle: T\n\nstatus: s\n\nrank: a\n\nwas: old-name\n" +
		"\n== other\nkind: k\n\ntitle: O\n\nstatus: s\n\nparent: old-name\n\nrank: a\n\nlink: blocks old-name\n\nlink: blocks gone\n\n---\n" +
		"see [[old-name]] and `[[old-name]]` and [[gone]]\n" +
		"\n== old-id-taken\nkind: k\n\ntitle: X\n\nstatus: s\n\nrank: a\n\nwas: other\n"
	m, err := Parse([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	n := m.Normalized()
	o := n.Items["other"]
	if o.Parent != "new-name" || o.Links[0].Target != "gone" || o.Links[1].Target != "new-name" {
		t.Fatalf("pointers: %+v", o)
	}
	if want := "see [[new-name]] and `[[old-name]]` and [[gone]]"; o.Body != want {
		t.Fatalf("body %q", o.Body)
	}
	// the model itself is not changed, and an ID always wins over a former ID of another item
	if m.Items["other"].Parent != "old-name" {
		t.Fatal("Normalized changed the model")
	}
	r := m.Resolver()
	if id, ok := r.Resolve("other"); id != "other" || !ok {
		t.Errorf("an ID wins over a former ID: %q %v", id, ok)
	}
	if id, ok := r.Resolve("nothing"); id != "nothing" || ok {
		t.Errorf("unknown: %q %v", id, ok)
	}
}

func TestPathField(t *testing.T) {
	in := "pmo 1\n\n== docs-app\nkind: doc\n\ntitle: App\n\nrank: a\n\npath: docs/app/NOTES.md\n\nzz: 1\n"
	m, err := Parse([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	if m.Items["docs-app"].Path != "docs/app/NOTES.md" || string(m.Bytes()) != in {
		t.Fatalf("path round trip:\n%s", m.Bytes())
	}
	for _, bad := range []string{"/abs", "../x", "a/../b", "a//b", "a/", "./a", "a\\b", "a/./b"} {
		if _, err := Parse([]byte("pmo 1\n\n== docs-app\npath: " + bad + "\n")); err == nil {
			t.Errorf("path %q should be refused", bad)
		}
		if ValidPath(bad) {
			t.Errorf("ValidPath(%q)", bad)
		}
	}
	// a status is not required by the parser
	if _, err := Parse([]byte("pmo 1\n\n== note\nkind: doc\n\ntitle: T\n\nrank: a\n")); err != nil {
		t.Errorf("an item without status loads: %v", err)
	}
	for in, want := range map[string]string{"./docs//app/": "docs/app", "a/b": "a/b", "a/./b": "a/b"} {
		if got, ok := CleanPath(in); !ok || got != want {
			t.Errorf("CleanPath(%q) = %q, %v", in, got, ok)
		}
	}
	for _, bad := range []string{"", "/x", "../x", "a/../../b", "."} {
		if _, ok := CleanPath(bad); ok {
			t.Errorf("CleanPath(%q) should fail", bad)
		}
	}
}

func TestClassEffortAndTagsKeepTheCanonicalOrder(t *testing.T) {
	in := "pmo 1\n\n== a-feature\nkind: feature\n\ntitle: T\n\nstatus: idea\n\npriority: P1\n\nclass: magical\n\neffort: M\n\nrank: a\n\nwas: old\n\ntag: zeta\n\ntag: alpha\n\nzz: 1\n\nlink: blocks other\n"
	m, err := Parse([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	it := m.Items["a-feature"]
	if it.Class != "magical" || it.Effort != "M" || len(it.Tags) != 2 {
		t.Fatalf("%+v", it)
	}
	want := strings.Replace(in, "tag: zeta\n\ntag: alpha\n", "tag: alpha\n\ntag: zeta\n", 1)
	if got := string(m.Bytes()); got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
	for _, bad := range []string{"Bad_Tag", "x", "-x", "a--b"} {
		if _, err := Parse([]byte("pmo 1\n\n== abc\ntag: " + bad + "\n")); err == nil {
			t.Errorf("tag %q should be refused", bad)
		}
	}
}

// A carriage return at the end of a body line belongs to the line end, and one inside a line stays. The canonical
// form of such a body reads back as itself.
func TestACarriageReturnAtTheEndOfABodyLineIsALineEnd(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"\r": "", "a\r": "a", "a\r\r\nb": "a\nb", "a\r\nb\r\n": "a\nb", "\r\na": "a", "a\rb": "a\rb", "\ra": "\ra", "a\n\r\nb": "a\n\nb",
	} {
		if got := NormalizeBody(in); got != want {
			t.Errorf("NormalizeBody(%q) = %q, want %q", in, got, want)
		}
	}
	m, err := Parse([]byte("pmo 1\n== a0\n---\nx\ry\r\r\n\r"))
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Items["a0"].Body; got != "x\ry" {
		t.Errorf("the body is %q, want %q", got, "x\ry")
	}
	again, err := Parse(m.Bytes())
	if err != nil || !bytes.Equal(again.Bytes(), m.Bytes()) {
		t.Errorf("the canonical form is not stable: %v\n%q\n%q", err, m.Bytes(), again.Bytes())
	}
}

func TestScopesSortAndValidatePaths(t *testing.T) {
	in := "pmo 1\n\n== rule-one\nkind: design\n\ntitle: Rule\n\nrank: a\n\nscope: internal/views/\n\nscope: ./cmd/pmo\n"
	m, err := Parse([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	want := "pmo 1\n\n== rule-one\nkind: design\n\ntitle: Rule\n\nrank: a\n\nscope: cmd/pmo\n\nscope: internal/views\n"
	if got := string(m.Bytes()); got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
	for _, bad := range []string{"/abs/path", "../up", "."} {
		if _, err := Parse([]byte("pmo 1\n\n== rule-bad\nscope: " + bad + "\n")); err == nil {
			t.Errorf("scope %q should fail", bad)
		}
	}
}

func TestOnFieldAndLinkResultRoundTrip(t *testing.T) {
	in := "pmo 2\n\n== ship-1\nkind: checkpoint\n\ntitle: Ship 1\n\nstatus: agreed\n\nrank: a\n\nlink: must-pass check-readme result=met\n\n== check-readme\nkind: taskset\n\ntitle: Check README\n\nrank: b\n\non: release\n\non: checkpoint\n"
	m, err := Parse([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	want := "pmo 2\n\n== check-readme\nkind: taskset\n\ntitle: Check README\n\nrank: b\n\non: checkpoint\n\non: release\n\n== ship-1\nkind: checkpoint\n\ntitle: Ship 1\n\nstatus: agreed\n\nrank: a\n\nlink: must-pass check-readme result=met\n"
	if got := string(m.Bytes()); got != want {
		t.Fatalf("text round-trip mismatch:\ngot:\n%s\nwant:\n%s", got, want)
	}
	cp := m.Copy()
	cp.Items["check-readme"].On = append(cp.Items["check-readme"].On, "feature")
	if slices.Contains(m.Items["check-readme"].On, "feature") {
		t.Fatal("Copy aliased On slice")
	}
	m.Pack()
	packed, err := m.File()
	if err != nil {
		t.Fatal(err)
	}
	back, err := Parse(packed)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(back.Bytes()); got != want {
		t.Fatalf("packed round-trip mismatch:\ngot:\n%s\nwant:\n%s", got, want)
	}
	if _, err := Parse([]byte("pmo 2\n\n== bad\nkind: taskset\n\non: Bad Kind\n")); err == nil {
		t.Error("expected invalid on ID to fail")
	}
}

func TestRefSpansAreTheReferencesOutsideCode(t *testing.T) {
	body := "See [[a]] and `[[b]]`, then [[c-d]]."
	got := RefSpans(body)
	if len(got) != 2 || body[got[0].Start:got[0].End] != "[[a]]" || got[0].ID != "a" || got[1].ID != "c-d" || body[got[1].Start:got[1].End] != "[[c-d]]" {
		t.Errorf("RefSpans = %+v", got)
	}
	if RefSpans("no references") != nil {
		t.Error("a body with no reference has no spans")
	}
}
