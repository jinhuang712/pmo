package render

import (
	"slices"
	"strings"
	"testing"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
)

// kindsStore has a design and a screen that point at items of the plan, and a doc that does the same.
func kindsStore() string {
	return "pmo 1\n" +
		item("f-one", "feature", "One", []string{"status: building", "rank: a"}, "") +
		item("d-calm", "design", "Keep it calm", []string{"rank: a", "tag: look"}, "Applies to [[f-one]] and [[s-home]].") +
		item("s-home", "screen", "Home", []string{"status: idea", "rank: a", "link: draws f-one"}, "Shows [[f-one]].") +
		item("notes", "doc", "Notes", []string{"rank: a", "path: NOTES.md"}, "Read [[f-one]] and [[d-calm]].")
}

func TestDocsOfThePlanAreNotWritten(t *testing.T) {
	for name, text := range map[string]string{"sample": sample, "modules": modulesStore(), "kinds": kindsStore()} {
		for file := range renderAll(t, text) {
			for _, d := range preset.V1.Docs {
				if d.Plan && strings.HasSuffix(file, d.File) {
					t.Errorf("%s: %s is a doc of the plan and must not be written", name, file)
				}
			}
		}
	}
	docs := renderAll(t, modulesStore())
	var names []string
	for name := range docs {
		names = append(names, name)
	}
	slices.Sort(names)
	if got := strings.Join(names, " "); got != "README.md docs/app/NOTES.md" {
		t.Errorf("files: %s", got)
	}
}

func TestADocThatIsWrittenStaysWritten(t *testing.T) {
	docs := renderAll(t, kindsStore())
	var names []string
	for name := range docs {
		names = append(names, name)
	}
	slices.Sort(names)
	if got := strings.Join(names, " "); got != "DESIGNS.md NOTES.md UIUX.md" {
		t.Errorf("files: %s", got)
	}
}

func TestReferenceToAnItemOfThePlanHasNoLink(t *testing.T) {
	docs := renderAll(t, modulesStore())
	notes := docs["docs/app/NOTES.md"]
	for _, w := range []string{
		"App feature \\[x\\] (`f-app`), Root feature (`f-root`), Lib feature (`f-lib`)",
		"[Intro `code` here](#notes-intro)",
	} {
		if !strings.Contains(notes, w) {
			t.Errorf("NOTES.md lacks %q:\n%s", w, notes)
		}
	}
	if got := docs["README.md"]; !strings.Contains(got, "Back to Lib feature (`f-lib`).") {
		t.Errorf("README.md:\n%s", got)
	}
	for file, text := range docs {
		for _, dead := range []string{"FEATURES.md", "ROADMAP.md", "ISSUES.md", "RELEASES.md", "GOALS.md", "DECISIONS.md"} {
			if strings.Contains(text, dead) {
				t.Errorf("%s names %s, which is not written:\n%s", file, dead, text)
			}
		}
	}
}

func TestDesignsAndUIUXStillCarryTheirKinds(t *testing.T) {
	docs := renderAll(t, kindsStore())
	designs := docs["DESIGNS.md"]
	for _, w := range []string{"# Designs", "Applies to One (`f-one`) and [Home](UIUX.md#s-home).", "Keep it calm"} {
		if !strings.Contains(designs, w) {
			t.Errorf("DESIGNS.md lacks %q:\n%s", w, designs)
		}
	}
	uiux := docs["UIUX.md"]
	for _, w := range []string{"# UI and UX", "Shows One (`f-one`).", "<a id=\"s-home\"></a>", "**Draws** (1):\n\n- 🟨 One (`f-one`)"} {
		if !strings.Contains(uiux, w) {
			t.Errorf("UIUX.md lacks %q:\n%s", w, uiux)
		}
	}
	if !strings.Contains(docs["NOTES.md"], "Read One (`f-one`) and [Keep it calm](DESIGNS.md#d-calm).") {
		t.Errorf("NOTES.md:\n%s", docs["NOTES.md"])
	}
}

func TestUnwrittenNamesThePlanDocsOfTheRootAndOfEachModule(t *testing.T) {
	m, err := store.Parse([]byte(modulesStore()))
	if err != nil {
		t.Fatal(err)
	}
	x, err := index.Build(m, preset.V1)
	if err != nil {
		t.Fatal(err)
	}
	defer x.Close()
	got, err := Unwritten(x, preset.V1)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"FEATURES.md", "ROADMAP.md", "docs/app/ISSUES.md", "docs/lib/GOALS.md", "docs/app/DECISIONS.md", "RELEASES.md", "STORIES.md", "docs/app/STORIES.md"} {
		if !slices.Contains(got, want) {
			t.Errorf("Unwritten lacks %s: %v", want, got)
		}
	}
	for _, no := range []string{"DESIGNS.md", "UIUX.md", "docs/app/DESIGNS.md", "README.md"} {
		if slices.Contains(got, no) {
			t.Errorf("Unwritten names %s, which is written: %v", no, got)
		}
	}
}

func TestUIUXLinksAndAttachments(t *testing.T) {
	text := "pmo 2\n\nwrite: STORIES.md\n" +
		item("visit", "story", "Visit a page", []string{"status: idea", "rank: a", "link: covers home step=b", "link: covers menu step=a"}, "") +
		item("home", "screen", "Home", []string{
			"status: idea", "rank: a",
			"file: shots/a b.png role=prototype", "file: shots/notes.txt",
			"link: leads-to menu trigger=open*", "link: draws visit",
		}, "") +
		item("menu", "screen", "Menu", []string{"status: idea", "rank: b", "link: used-in home"}, "")
	docs := renderAll(t, text)
	wants := map[string][]string{
		"STORIES.md": {"# User stories", "**Covers** (2):", "- 💭 [Menu](UIUX.md#menu)\n- 💭 [Home](UIUX.md#home)", "**Drawn by** (1):"},
		"UIUX.md": {
			"![a b.png](<shots/a b.png>) (prototype)\n", "[notes.txt](<shots/notes.txt>)\n",
			"**Covered by** (1):", "**Leads to** (1):", "**Reached from** (1):", "**Used in** (1):", "**Uses** (1):",
			"[Menu](#menu) (open\\*)", "[Home](#home) (open\\*)",
		},
	}
	for file, lines := range wants {
		for _, line := range lines {
			if !strings.Contains(docs[file], line) {
				t.Errorf("%s lacks %q:\n%s", file, line, docs[file])
			}
		}
	}
}

// The line under the heading of an item says the ID, the status, the priority, the class, the effort and the tags.
func TestFactsLineOfAnItem(t *testing.T) {
	text := "pmo 1\n" + item("f-one", "feature", "One", []string{"status: idea", "priority: P1", "class: magical", "effort: M", "tag: ux", "tag: api", "rank: a"}, "") +
		item("f-two", "feature", "Two", []string{"status: idea", "rank: b"}, "")
	doc := renderWith(t, text, withPlanDocs())["FEATURES.md"]
	for _, w := range []string{"`f-one` · 💭 idea · P1 · magical · M · #api #ux\n", "`f-two` · 💭 idea\n"} {
		if !strings.Contains(doc, w) {
			t.Errorf("FEATURES.md lacks %q:\n%s", w, doc)
		}
	}
}

// An eval says its target, its last value and its result in the doc of the goals.
func TestGoalsDocShowsTheEvals(t *testing.T) {
	text := "pmo 1\n" + item("cheap", "objective", "A change is cheap", []string{"rank: a"}, "") +
		item("speed", "eval", "Speed", []string{"class: threshold", "target: 50 ms", "value: 98 ms", "result: missed", "parent: cheap", "rank: a"}, "") +
		item("size", "eval", "Diff size", []string{"class: measure", "value: 17 lines", "parent: cheap", "rank: b"}, "") +
		item("brief", "taskset", "Public brief", []string{"rank: a"}, "")
	doc := renderWith(t, text, withPlanDocs())["GOALS.md"]
	for _, want := range []string{"Result: ✅ met", "├── ❌ Speed  [speed]", "└── 📊 Diff size  [size]", "| 50 ms | 98 ms | ❌ missed |", "## Task sets"} {
		if !strings.Contains(doc, want) {
			t.Errorf("GOALS.md lacks %q:\n%s", want, doc)
		}
	}
}

// The work of a checkpoint is in the order of its steps, and a milestone stands among the checkpoints.
func TestRoadmapDocFollowsTheOrderOfTheWork(t *testing.T) {
	text := "pmo 1\n" + item("near", "checkpoint", "Near", []string{"status: building", "rank: a", "link: delivers ant", "link: delivers bee", "link: delivers cat"}, "") +
		item("poc", "milestone", "POC", []string{"status: idea", "rank: b"}, "") +
		item("next", "checkpoint", "Next", []string{"status: idea", "rank: c"}, "") +
		item("ant", "feature", "Ant", []string{"status: idea", "rank: a"}, "") +
		item("bee", "feature", "Bee", []string{"status: idea", "rank: b", "step: a"}, "") +
		item("cat", "feature", "Cat", []string{"status: idea", "rank: c", "step: b"}, "")
	road := renderWith(t, text, withPlanDocs())["ROADMAP.md"]
	b, c, a := strings.Index(road, "[Bee]"), strings.Index(road, "[Cat]"), strings.Index(road, "[Ant]")
	if b < 0 || c < b || a < c {
		t.Errorf("ROADMAP.md is not in the order of the work:\n%s", road)
	}
	for _, want := range []string{"├── 🟨 1 Near  [near]\n├── 💭 POC  [poc]\n└── 💭 2 Next  [next]"} {
		if !strings.Contains(road, want) {
			t.Errorf("ROADMAP.md lacks %q:\n%s", want, road)
		}
	}
}

// A release shows what it ships, and a decision has no status, so its doc has no legend.
func TestReleasesAndDecisionsDocs(t *testing.T) {
	text := "pmo 1\n" + item("near", "checkpoint", "Near", []string{"status: verified", "rank: a"}, "") +
		item("v1", "release", "v1.0.0", []string{"status: verified", "rank: a", "link: ships near"}, "") +
		item("why", "decision", "No second level", []string{"rank: a"}, "")
	docs := renderWith(t, text, withPlanDocs())
	for _, want := range []string{"└── ✅ v1.0.0  [v1]", "- ✅ [Near](ROADMAP.md#near)"} {
		if !strings.Contains(docs["RELEASES.md"], want) {
			t.Errorf("RELEASES.md lacks %q:\n%s", want, docs["RELEASES.md"])
		}
	}
	if d := docs["DECISIONS.md"]; strings.Contains(d, "Status:") || !strings.Contains(d, "└── 1 No second level  [why]") {
		t.Errorf("DECISIONS.md:\n%s", d)
	}
}
