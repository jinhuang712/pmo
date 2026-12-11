package render

import (
	"sort"
	"strings"
	"testing"
)

// item makes the text of one item: fields in the order of the format, then a body.
func item(id, kind, title string, fields []string, body string) string {
	s := "\n== " + id + "\nkind: " + kind + "\n\ntitle: " + title + "\n"
	for _, f := range fields {
		s += "\n" + f + "\n"
	}
	if body != "" {
		s += "\n---\n" + body + "\n"
	}
	return s
}

// modulesStore has two modules, items under none, issues, and a doc with sections.
func modulesStore() string {
	return "pmo 1\n" +
		item("app", "module", "App", []string{"rank: a", "path: docs/app"}, "") +
		item("lib", "module", "Lib", []string{"rank: b", "path: docs/lib"}, "") +
		item("f-root", "feature", "Root feature", []string{"status: idea", "rank: a"},
			"See [[notes-intro]], the doc [[notes]] and the module [[app]].") +
		item("f-app", "feature", "App feature [x]", []string{"status: building", "parent: app", "rank: a", "link: relates f-root"},
			"Same module [[f-app-2]], root [[f-root]], other module [[f-lib]].") +
		item("f-app-2", "feature", "App two", []string{"status: idea", "parent: app", "rank: b"}, "") +
		item("f-lib", "feature", "Lib feature", []string{"status: idea", "parent: lib", "rank: a"}, "Deep in a doc: [[notes-deep]], and a task [[a-task]].") +
		item("a-task", "task", "A task", []string{"status: idea", "rank: c"}, "") +
		item("c-root", "checkpoint", "Root checkpoint", []string{"status: idea", "rank: a", "link: delivers f-app", "link: delivers f-lib"}, "") +
		item("c-app", "checkpoint", "App checkpoint", []string{"status: idea", "parent: app", "rank: a", "link: delivers f-app-2"}, "") +
		item("i-app", "issue", "App issue", []string{"status: idea", "parent: app", "rank: a"}, "") +
		item("i-app-2", "issue", "Second issue", []string{"status: idea", "parent: app", "rank: b"}, "") +
		item("b-app", "bug", "App bug", []string{"status: building", "priority: P0", "parent: app", "rank: c"}, "Crashes, see [[f-app]].") +
		item("i-root", "issue", "Root issue", []string{"status: idea", "rank: b"}, "") +
		item("notes", "doc", "Notes: **the app**", []string{"parent: app", "rank: a", "path: docs/app/NOTES.md"},
			"Intro text with [[f-app]], [[f-root]], [[f-lib]], [[notes-intro]] and `[[nothing]]`.\n\n```\n[[nothing]]\n```") +
		item("notes-intro", "section", "Intro `code` here", []string{"parent: notes", "rank: a"}, "Body of intro, refers [[notes-deep]] and [[notes]].") +
		item("notes-deep", "section", "Deep", []string{"parent: notes-intro", "rank: a"}, "Deep body.") +
		item("notes-more", "section", "More", []string{"parent: notes", "rank: b"}, "More body.") +
		item("top", "doc", "Top", []string{"rank: c", "path: README.md"}, "Back to [[f-lib]].")
}

func TestModulesWriteTheirOwnDocsWithRestartingNumbers(t *testing.T) {
	docs := renderWith(t, modulesStore(), withPlanDocs())
	var names []string
	for name := range docs {
		names = append(names, name)
	}
	sort.Strings(names)
	want := "FEATURES.md ISSUES.md README.md ROADMAP.md docs/app/FEATURES.md docs/app/ISSUES.md docs/app/NOTES.md docs/app/ROADMAP.md docs/lib/FEATURES.md docs/lib/ROADMAP.md"
	// docs/lib has no checkpoint of its own, so it has no ROADMAP.md
	want = strings.Replace(want, " docs/lib/ROADMAP.md", "", 1)
	if strings.Join(names, " ") != want {
		t.Fatalf("files: %v\nwant:  %s", names, want)
	}
	app := docs["docs/app/FEATURES.md"]
	for _, w := range []string{"├── 🟨 1 App feature [x]  [f-app]", "└── 💭 2 App two  [f-app-2]", "## 1 App feature [x]"} {
		if !strings.Contains(app, w) {
			t.Errorf("docs/app/FEATURES.md lacks %q:\n%s", w, app)
		}
	}
	if !strings.Contains(docs["docs/lib/FEATURES.md"], "└── 💭 1 Lib feature  [f-lib]") || !strings.Contains(docs["FEATURES.md"], "└── 💭 1 Root feature  [f-root]") {
		t.Error("numbers must restart in each module and at the root")
	}
	if strings.Contains(docs["FEATURES.md"], `<a id="f-app"></a>`) {
		t.Error("an item of a module is not in the doc of the root")
	}
}

func TestReferencesAreRelativeLinksBetweenFiles(t *testing.T) {
	docs := renderWith(t, modulesStore(), withPlanDocs())
	check := func(file string, wants ...string) {
		t.Helper()
		for _, w := range wants {
			if !strings.Contains(docs[file], w) {
				t.Errorf("%s lacks %q:\n%s", file, w, docs[file])
			}
		}
	}
	check("docs/app/NOTES.md",
		"[App feature \\[x\\]](FEATURES.md#f-app)",
		"[Root feature](../../FEATURES.md#f-root)",
		"[Lib feature](../lib/FEATURES.md#f-lib)",
		"[Intro `code` here](#notes-intro)",
		"`[[nothing]]`",
		"```\n[[nothing]]\n```",
		"refers [Deep](#notes-deep) and [Notes: **the app**](NOTES.md).")
	check("FEATURES.md",
		"See [Intro `code` here](docs/app/NOTES.md#notes-intro), the doc [Notes: **the app**](docs/app/NOTES.md) and the module App.")
	check("docs/app/FEATURES.md",
		"Same module [App two](#f-app-2), root [Root feature](../../FEATURES.md#f-root), other module [Lib feature](../lib/FEATURES.md#f-lib).",
		"- 💭 [Root feature](../../FEATURES.md#f-root)")
	check("docs/lib/FEATURES.md",
		"Deep in a doc: [Deep](../app/NOTES.md#notes-deep), and a task A task (`a-task`).")
	check("README.md", "Back to [Lib feature](docs/lib/FEATURES.md#f-lib).")
	// a delivers link across modules renders on both sides
	check("ROADMAP.md", "**Delivers** (2):", "- 🟨 [App feature \\[x\\]](docs/app/FEATURES.md#f-app)", "- 💭 [Lib feature](docs/lib/FEATURES.md#f-lib)")
	check("docs/app/FEATURES.md", "**Delivered by** (1):", "- 💭 [Root checkpoint](../../ROADMAP.md#c-root)", "- 💭 [App checkpoint](ROADMAP.md#c-app)")
	check("docs/lib/FEATURES.md", "**Delivered by** (1):", "- 💭 [Root checkpoint](../../ROADMAP.md#c-root)")
}

func TestDocItemIsWrittenAsItsPath(t *testing.T) {
	docs := renderAll(t, modulesStore())
	got := docs["docs/app/NOTES.md"]
	if !strings.HasPrefix(got, Banner+"\n\n# Notes: **the app**\n\nIntro text with ") {
		t.Errorf("head:\n%s", got)
	}
	want := "<a id=\"notes-intro\"></a>\n## Intro `code` here\n\nBody of intro, refers [Deep](#notes-deep) and [Notes: **the app**](NOTES.md).\n\n" +
		"<a id=\"notes-deep\"></a>\n### Deep\n\nDeep body.\n\n" +
		"<a id=\"notes-more\"></a>\n## More\n\nMore body.\n"
	if !strings.HasSuffix(got, want) {
		t.Errorf("sections:\n%s\nwant suffix:\n%s", got, want)
	}
	for _, no := range []string{"`notes`", "idea", "## Summary", "Status:"} {
		if strings.Contains(got, no) {
			t.Errorf("a doc item shows no %q:\n%s", no, got)
		}
	}
}

func TestIssuesDocHasPartsForIssuesAndBugs(t *testing.T) {
	docs := renderWith(t, modulesStore(), withPlanDocs())
	app := docs["docs/app/ISSUES.md"]
	for _, w := range []string{
		"# Issues\n\nStatus: ", "## Issues\n\n```\nIssues\n├── 💭 1 App issue  [i-app]\n└── 💭 2 Second issue  [i-app-2]\n```",
		"## Bugs\n\n```\nBugs\n└── 🟨 1 App bug  [b-app]\n```", "<a id=\"b-app\"></a>\n### 1 App bug\n\n`b-app` · 🟨 building · P0\n\nCrashes, see [App feature \\[x\\]](FEATURES.md#f-app).",
	} {
		if !strings.Contains(app, w) {
			t.Errorf("docs/app/ISSUES.md lacks %q:\n%s", w, app)
		}
	}
	root := docs["ISSUES.md"]
	if !strings.Contains(root, "## Issues") || strings.Contains(root, "## Bugs") {
		t.Errorf("only the parts that have items are written:\n%s", root)
	}
	if strings.Index(app, "## Issues") > strings.Index(app, "## Bugs") {
		t.Error("issues come before bugs")
	}
}
