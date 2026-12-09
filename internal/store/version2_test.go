package store

import (
	"bytes"
	"strings"
	"testing"
)

// An example of version 2 in canonical form: settings, a link with values, and a body.
const example2 = `pmo 2

write: FEATURES.md

write: ROADMAP.md

colour: blue

== engine-works
kind: checkpoint

title: The engine works

rank: a0

link: delivers push-back step=a3

link: delivers writing-the-docs

link: relates push-back note=x weight=2

== push-back
kind: feature

title: Push back

rank: a2

---
The body.
`

func TestVersion2RoundTrip(t *testing.T) {
	m, err := Parse([]byte(example2))
	if err != nil {
		t.Fatal(err)
	}
	if m.Version != 2 {
		t.Fatalf("version %d", m.Version)
	}
	if got := string(m.Bytes()); got != example2 {
		t.Fatalf("round trip differs:\n%s\nwant:\n%s", got, example2)
	}
	cp := m.Items["engine-works"]
	if v := cp.LinkValue(Link{"delivers", "push-back"}, "step"); v != "a3" {
		t.Errorf("step %q", v)
	}
	if v := cp.LinkValue(Link{"delivers", "writing-the-docs"}, "step"); v != "" {
		t.Errorf("step of a link with none %q", v)
	}
	if got := m.Setting("write"); strings.Join(got, ",") != "FEATURES.md,ROADMAP.md" {
		t.Errorf("write %v", got)
	}
	if got := m.Setting("colour"); len(got) != 1 || got[0] != "blue" {
		t.Errorf("an unknown setting is kept: %v", got)
	}
}

func TestVersion2IsCanonical(t *testing.T) {
	// the same content in another order, with more empty lines: settings, links and values out of order
	messy := `pmo 2


colour: blue
write: ROADMAP.md

write: FEATURES.md
== push-back
title: Push back
kind: feature
rank: a2
---

The body.

== engine-works
link: relates push-back weight=2 note=x
link: delivers writing-the-docs
title: The engine works
link: delivers push-back step=a3
kind: checkpoint
rank: a0
`
	m, err := Parse([]byte(messy))
	if err != nil {
		t.Fatal(err)
	}
	if got := string(m.Bytes()); got != example2 {
		t.Fatalf("not canonical:\n%s", got)
	}
}

func TestVersion2ModelBuiltInAnyOrder(t *testing.T) {
	m := New()
	m.Version = 2
	m.AddSetting("write", "ROADMAP.md")
	m.AddSetting("colour", "blue")
	m.AddSetting("write", "FEATURES.md")
	m.AddSetting("write", "FEATURES.md")
	p := &Item{ID: "push-back", Kind: "feature", Title: "Push back", Rank: "a2", Body: "The body."}
	cp := &Item{ID: "engine-works", Kind: "checkpoint", Title: "The engine works", Rank: "a0"}
	cp.AddLink(Link{"relates", "push-back"})
	cp.SetLinkValue(Link{"relates", "push-back"}, "weight", "2")
	cp.AddLink(Link{"delivers", "push-back"})
	cp.AddLink(Link{"delivers", "writing-the-docs"})
	m.SetStep(cp, Link{"delivers", "push-back"}, p, "a3")
	cp.SetLinkValue(Link{"relates", "push-back"}, "note", "x")
	m.Put(cp)
	m.Put(p)
	if got := string(m.Bytes()); got != example2 {
		t.Fatalf("built:\n%s", got)
	}
}

func TestVersion2EmptyStore(t *testing.T) {
	m, err := Parse([]byte("pmo 2\n"))
	if err != nil || len(m.Items) != 0 || m.Version != 2 {
		t.Fatal(err, m)
	}
	if string(m.Bytes()) != "pmo 2\n" {
		t.Fatalf("%q", m.Bytes())
	}
}

func TestVersion2BadFilesRefused(t *testing.T) {
	item := "\n== abcde\nkind: a\n"
	cases := map[string]string{
		"value with a space":         "pmo 2\n" + item + "\nlink: delivers xy step=a b\n",
		"empty value":                "pmo 2\n" + item + "\nlink: delivers xy step=\n",
		"value with no key":          "pmo 2\n" + item + "\nlink: delivers xy =a3\n",
		"value with no equals":       "pmo 2\n" + item + "\nlink: delivers xy step\n",
		"bad key":                    "pmo 2\n" + item + "\nlink: delivers xy Step=a3\n",
		"key with an underscore":     "pmo 2\n" + item + "\nlink: delivers xy the_step=a3\n",
		"key twice":                  "pmo 2\n" + item + "\nlink: delivers xy step=a3 step=a4\n",
		"link twice, other values":   "pmo 2\n" + item + "\nlink: delivers xy step=a3\n\nlink: delivers xy step=a4\n",
		"link with no target":        "pmo 2\n" + item + "\nlink: delivers\n",
		"step on an item":            "pmo 2\n" + item + "\nstep: a3\n",
		"a setting after an item":    "pmo 2\n" + item + "\nwrite: ROADMAP.md\n",
		"setting with no colon":      "pmo 2\n\nwrite ROADMAP.md\n",
		"setting with a bad key":     "pmo 2\n\nWrite: ROADMAP.md\n",
		"setting with an empty one":  "pmo 2\n\nwrite: \n",
		"write that is not a path":   "pmo 2\n\nwrite: ../ROADMAP.md\n",
		"version 1 with a value":     "pmo 1\n" + item + "\nlink: delivers xy step=a3\n",
		"version 1 with settings":    "pmo 1\n\nwrite: ROADMAP.md\n" + item,
		"version 1 with stray words": "pmo 1\n\nhello\n" + item,
	}
	for name, in := range cases {
		if _, err := Parse([]byte(in)); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestVersion1KeepsWriteAsAnUnknownField(t *testing.T) {
	in := "pmo 1\n\n== abcde\nkind: a\n\nwrite: ROADMAP.md\n"
	m, err := Parse([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	if got := string(m.Bytes()); got != in {
		t.Fatalf("%q", got)
	}
}

func TestSameLinkTwiceWithTheSameValuesIsOne(t *testing.T) {
	in := "pmo 2\n\n== abcde\nkind: a\n\nlink: delivers xy step=a3\n\nlink: delivers xy step=a3\n"
	m, err := Parse([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	if got := string(m.Bytes()); got != "pmo 2\n\n== abcde\nkind: a\n\nlink: delivers xy step=a3\n" {
		t.Fatalf("%q", got)
	}
}

func TestRemovingALinkRemovesItsValues(t *testing.T) {
	m, err := Parse([]byte(example2))
	if err != nil {
		t.Fatal(err)
	}
	cp := m.Items["engine-works"]
	l := Link{"delivers", "push-back"}
	cp.RemoveLink(l)
	cp.AddLink(l)
	if v := cp.LinkValue(l, "step"); v != "" {
		t.Fatalf("a link that came back kept its old value %q", v)
	}
}

func TestStepIsOnTheItemInVersion1AndOnTheLinkInVersion2(t *testing.T) {
	one := mustParse(t, "pmo 1\n\n== cp-a\nkind: checkpoint\n\nlink: delivers it\n\n== cp-b\nkind: checkpoint\n\nlink: delivers it\n\n== it\nkind: feature\n\nstep: a5\n")
	l := Link{"delivers", "it"}
	if one.Step(one.Items["cp-a"], l, one.Items["it"]) != "a5" || one.Step(one.Items["cp-b"], l, one.Items["it"]) != "a5" {
		t.Fatal("version 1 reads the item's step for each checkpoint")
	}
	one.SetStep(one.Items["cp-a"], l, one.Items["it"], "b")
	if one.Items["it"].Step != "b" || one.Step(one.Items["cp-b"], l, one.Items["it"]) != "b" {
		t.Fatal("version 1 sets the item's step, which both checkpoints share")
	}
	two := mustParse(t, "pmo 2\n\n== cp-a\nkind: checkpoint\n\nlink: delivers it step=a5\n\n== cp-b\nkind: checkpoint\n\nlink: delivers it step=c\n\n== it\nkind: feature\n")
	two.SetStep(two.Items["cp-a"], l, two.Items["it"], "b")
	if two.Step(two.Items["cp-a"], l, two.Items["it"]) != "b" || two.Step(two.Items["cp-b"], l, two.Items["it"]) != "c" {
		t.Fatal("version 2 keeps a place on each link")
	}
}

func TestUpgradeMovesTheStepToEveryLinkThatDeliversTheItem(t *testing.T) {
	in := "pmo 1\n\n== cp-a\nkind: checkpoint\n\nlink: delivers it\n\nlink: relates it\n\n" +
		"== cp-b\nkind: checkpoint\n\nlink: delivers old-name\n\n" +
		"== it\nkind: feature\n\nrank: a1\n\nstep: a5\n\nwas: old-name\n\n== other\nkind: feature\n\nstep: zz\n"
	m := mustParse(t, in)
	if !m.Upgrade() {
		t.Fatal("a store of version 1 is upgraded")
	}
	want := "pmo 2\n\n== cp-a\nkind: checkpoint\n\nlink: delivers it step=a5\n\nlink: relates it\n\n" +
		"== cp-b\nkind: checkpoint\n\nlink: delivers old-name step=a5\n\n" +
		"== it\nkind: feature\n\nrank: a1\n\nwas: old-name\n\n== other\nkind: feature\n"
	if got := string(m.Bytes()); got != want {
		t.Fatalf("upgraded:\n%s\nwant:\n%s", got, want)
	}
	if m.Upgrade() {
		t.Fatal("a store of version 2 is not upgraded again")
	}
	if _, err := Parse(m.Bytes()); err != nil {
		t.Fatal(err)
	}
}

func TestCopyKeepsTheVersionTheSettingsAndTheValues(t *testing.T) {
	m := mustParse(t, example2)
	c := m.Copy()
	if !bytes.Equal(c.Bytes(), m.Bytes()) {
		t.Fatalf("copy differs:\n%s", c.Bytes())
	}
	c.Items["engine-works"].SetLinkValue(Link{"delivers", "push-back"}, "step", "zz")
	if m.Items["engine-works"].LinkValue(Link{"delivers", "push-back"}, "step") != "a3" {
		t.Fatal("the copy shares the values of the original")
	}
}

func TestRewriteMovesTheValuesWithTheTarget(t *testing.T) {
	m := mustParse(t, example2)
	m.Rewrite(func(ptr string) string {
		if ptr == "push-back" {
			return "pushing-back"
		}
		return ptr
	})
	if v := m.Items["engine-works"].LinkValue(Link{"delivers", "pushing-back"}, "step"); v != "a3" {
		t.Fatalf("value after a rename %q", v)
	}
}

func mustParse(t *testing.T, in string) *Model {
	t.Helper()
	m, err := Parse([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// FuzzParseVersion2 holds that the parser never panics, and that what it reads it writes in a form it reads back
// to the same bytes.
func FuzzParseVersion2(f *testing.F) {
	for _, s := range []string{example2, example, "pmo 2\n", "pmo 2\n\nwrite: A.md\n\n== ab\nkind: x\n\nlink: delivers cd step=a k=v\n",
		"pmo 2\n\n== ab\nlink: a b c=d=e\n---\n\\== x\n"} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		m, err := Parse(data)
		if err != nil {
			return
		}
		out := m.Bytes()
		again, err := Parse(out)
		if err != nil {
			t.Fatalf("the canonical form does not parse: %v\n%q", err, out)
		}
		if !bytes.Equal(again.Bytes(), out) {
			t.Fatalf("the canonical form is not stable:\n%q\n%q", out, again.Bytes())
		}
	})
}
