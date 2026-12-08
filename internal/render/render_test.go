package render

import (
	"bytes"
	"strings"
	"testing"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
)

// The items of the skeleton in the task: two features, one checkpoint that delivers one of them.
const sample = `pmo 1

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
See [[k7f3q]] for how a rejected point is dropped, and [[c1111]] for the date.
Also [[m2222]], a task, and [[zzzzz]], which is gone.

== c1111
kind: checkpoint

title: First [beta]

status: building

rank: a

link: delivers a48w8

link: delivers k7f3q

== gp1xf
kind: feature

title: Writing the docs with you

summary: the first thing

status: verified

priority: P1

rank: a0

== k7f3q
kind: feature

title: Keeping the context

status: agreed

rank: a5

link: relates a48w8

== m2222
kind: task

title: Write it

status: idea

parent: a48w8

rank: a
`

func renderAll(t *testing.T, text string) map[string]string {
	t.Helper()
	m, err := store.Parse([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	x, err := index.Build(m, preset.V1)
	if err != nil {
		t.Fatal(err)
	}
	defer x.Close()
	files, err := Render(x, preset.V1)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, f := range files {
		out[f.Name] = string(f.Data)
	}
	return out
}

func TestFeaturesDoc(t *testing.T) {
	docs := renderAll(t, sample)
	got := docs["FEATURES.md"]
	want := Banner + `

# Features

Status: 💭 idea · ⬜ agreed · 📐 specced · 🟨 building · ❔ claimed · ⏸️ on hold · 🟥 halted · ✅ verified · 🚫 not planned · 📦 archived.

## Summary

` + "```" + `
Features
├── ✅ 1 Writing the docs with you — the first thing  [gp1xf]
│   └── ✅ 1.1 Push back — the agent says what does not fit and why  [a48w8]
└── ⬜ 2 Keeping the context  [k7f3q]
` + "```" + `

---

## 1 Writing the docs with you
<a id="gp1xf"></a>

` + "`gp1xf` · ✅ verified · P1" + `

the first thing

### 1.1 Push back
<a id="a48w8"></a>

` + "`a48w8` · ✅ verified · P1" + `

the agent says what does not fit and why

The agent names the part of the idea that does not fit.
See [2 Keeping the context](#k7f3q) for how a rejected point is dropped, and [1 First \[beta\]](ROADMAP.md#c1111) for the date.
Also 1.1.1 Write it (` + "`m2222`" + `), a task, and ` + "`zzzzz` (missing)" + `, which is gone.

**Delivered by** (1):

- 🟨 [1 First \[beta\]](ROADMAP.md#c1111)

**Blocks** (1):

- ⬜ [2 Keeping the context](#k7f3q)

**Relates** (1):

- ⬜ [2 Keeping the context](#k7f3q)

---

## 2 Keeping the context
<a id="k7f3q"></a>

` + "`k7f3q` · ⬜ agreed" + `

**Delivered by** (1):

- 🟨 [1 First \[beta\]](ROADMAP.md#c1111)

**Blocked by** (1):

- ✅ [1.1 Push back](#a48w8)

**Relates** (1):

- ✅ [1.1 Push back](#a48w8)
`
	if got != want {
		t.Fatalf("got:\n%s\n--- want:\n%s", got, want)
	}
}

func TestRoadmapDoc(t *testing.T) {
	got := renderAll(t, sample)["ROADMAP.md"]
	for _, want := range []string{
		"# Roadmap",
		"└── 🟨 1 First [beta]  [c1111]",
		"## 1 First [beta]\n<a id=\"c1111\"></a>",
		"**Delivers** (2):\n\n- ✅ [1.1 Push back](FEATURES.md#a48w8)\n- ⬜ [2 Keeping the context](FEATURES.md#k7f3q)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("ROADMAP.md lacks %q:\n%s", want, got)
		}
	}
}

func TestDeterministic(t *testing.T) {
	a, b := renderAll(t, sample), renderAll(t, sample)
	for name := range a {
		if !bytes.Equal([]byte(a[name]), []byte(b[name])) {
			t.Errorf("%s differs between two renders", name)
		}
		if !strings.HasSuffix(a[name], "\n") || strings.HasSuffix(a[name], "\n\n") {
			t.Errorf("%s must end with exactly one newline", name)
		}
	}
}

func TestEmptyStoreWritesNoDoc(t *testing.T) {
	if docs := renderAll(t, "pmo 1\n"); len(docs) != 0 {
		t.Fatalf("a doc with no item is not written: %v", docs)
	}
}

func TestIsGeneratedAndFrontMatter(t *testing.T) {
	for text, want := range map[string]bool{
		Banner + "\n\n# Title\n":                      true,
		"\n\n" + Banner:                               true,
		"---\ntitle: x\n---\n" + Banner + "\n\n# T\n": true,
		"\n---\ntitle: x\n---\n\n" + Banner:           true,
		"---\ntitle: x\n---\n# T\n" + Banner:          false,
		"---\ntitle: x\n" + Banner:                    false,
		"# Title\n" + Banner:                          false,
		"":                                            false,
		"---\n---\n" + BannerStart + " and more":      true,
	} {
		if got := IsGenerated([]byte(text)); got != want {
			t.Errorf("IsGenerated(%q) = %v, want %v", text, got, want)
		}
	}
	block, rest, ok := frontMatter("\n---\na: b\n---\nrest\nmore")
	if !ok || block != "---\na: b\n---" || rest != "rest\nmore" {
		t.Errorf("frontMatter: %q %q %v", block, rest, ok)
	}
	if _, _, ok := frontMatter("text\n---\na\n---"); ok {
		t.Error("front matter starts the file")
	}
}
