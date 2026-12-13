package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func uiuxProject(t *testing.T) *project {
	t.Helper()
	p := newProject(t)
	p.putStore("pmo 2\n")
	p.write("story.md", "As a user, I can open preferences.")
	p.pmoInOK(`
add module App --id app --path app
add checkpoint Launch --id launch --in app
add story "Open preferences" --id prefs --in app --body @story.md
add screen "Home" --id home --in app --class screen --tag entry
add screen "Preferences" --id settings --in app
add screen "Menu" --id menu --in home --class menu
add taskset "Navigation checks" --id navigation-tests --in app
add eval "Preferences are reachable" --id reachable --in app
`, "batch")
	return p
}

func TestUIUXWorkflow(t *testing.T) {
	t.Parallel()
	p := uiuxProject(t)
	p.writeUIUXFiles("shots/a b.png", "shots/home.html", "shots/exploration.png")
	p.pmoOK("attach", "home", "shots/a b.png")
	wantLines(t, p.pmoOK("attach", "--role", "prototype", "home", "shots/a b.png"), "home  shots/a b.png (prototype)")
	p.pmoOK("attach", "home", "shots/home.html", "--role", "built")
	p.pmoOK("attach", "home", "shots/exploration.png", "--role", "exploration")
	wantLines(t, p.pmoOK("show", "home"), "files:    shots/a b.png (prototype), shots/exploration.png (exploration), shots/home.html (built)")
	assertUIUXJSON(t, p.pmoOK("show", "home", "--json"), `"shots/a b.png":"prototype"`)
	p.pmoInOK(`
link home leads-to settings trigger=open-preferences
link menu used-in home
link home draws prefs
link prefs covers settings step=a2
link prefs must-pass navigation-tests result=met
link prefs watches reachable
plan prefs --in launch
`, "batch")
	assertUIUXJSON(t, p.pmoOK("show", "home", "--json"), `"trigger":"open-preferences"`)
	assertUIUXJSON(t, p.pmoOK("show", "settings", "--json"), `"trigger":"open-preferences"`, `"step":"a2"`)
	assertUIUXJSON(t, p.pmoOK("show", "prefs", "--json"), `"step":"a2"`, `"result":"met"`)
	p.pmoOK("link", "launch", "delivers", "prefs", "step=b8")
	assertUIUXJSON(t, p.pmoOK("show", "launch", "--json"), `"step":"b8"`)
	p.pmoOK("docs", "--write", "STORIES.md")
	wantLines(t, p.read("app/STORIES.md"), "# User stories", "**Covers** (1):")
	wantLines(t, p.read("app/UIUX.md"), "- ![a b.png](<../shots/a b.png>) (prototype)", "- 💭 [Preferences](#settings) (open-preferences)")
	p.pmoOK("render", "--check")
}

func TestUIUXClearsRoleTriggerAndStep(t *testing.T) {
	t.Parallel()
	p := uiuxProject(t)
	p.writeUIUXFiles("home.html")
	p.pmoOK("attach", "home", "home.html", "--role", "prototype")
	p.pmoOK("link", "home", "leads-to", "settings", "trigger=tap")
	p.pmoOK("link", "prefs", "covers", "home", "step=a")
	p.pmoOK("link", "home", "leads-to", "settings", "trigger=")
	p.pmoOK("link", "prefs", "covers", "home", "step=")
	p.pmoOK("detach", "home", "home.html")
	p.pmoOK("attach", "home", "home.html")
	got := p.storeText()
	for _, val := range []string{"role=", "trigger=", "step="} {
		if strings.Contains(got, val) {
			t.Errorf("cleared value %q remains in store:\n%s", val, got)
		}
	}
	wantLines(t, got, "file: home.html", "link: leads-to settings", "link: covers home")
}

func TestUIUXSettingsAndReminders(t *testing.T) {
	t.Parallel()
	p := uiuxProject(t)
	p.writeUIUXFiles("base.md", "shots/base.html", "shots/index.html", "shots/assets/skipped.html", "shots/copy.htm", "shots/login page.html")
	p.pmoOK("attach", "prefs", "shots/copy.htm")
	p.add("screen", "Orphan", "--in", "app")
	p.add("screen", "Untracked outside app")
	p.pmoOK("link", "home", "leads-to", "settings")
	wantLines(t, p.pmoOK("uiux", "--base", "base.md", "--base", "shots/base.html", "--prototype-dir", "shots"),
		"design-base: base.md", "design-base: shots/base.html", "prototype-dir: shots")
	assertUIUXJSON(t, p.pmoOK("uiux", "--json"), `"base":["base.md","shots/base.html"]`, `"prototype_dir":"shots"`)
	if err := os.Remove(filepath.Join(p.dir, "base.md")); err != nil {
		t.Fatal(err)
	}
	check := p.pmo("check")
	if check.code != 0 {
		t.Fatalf("check: exit %d, %s%s", check.code, check.out, check.err)
	}
	wantLines(t, check.err, "pmo: reminder: design-base file is missing (1): base.md",
		"pmo: reminder: unattached prototype file in prototype-dir (1): shots/login page.html",
		"pmo: reminder: screen has no incoming leads-to link (tag entry if it is an entry screen) (1): orphan")
	whole := p.pmoOK("check", "--reminders", "--json") // a file is named under files, and an item under ids
	wantAll(t, whole, `{"text":"design-base file is missing","files":["base.md"]}`, `"files":["shots/login page.html"]`, `"ids":["orphan"]`)
	if err := os.Rename(filepath.Join(p.dir, "shots"), filepath.Join(p.dir, "moved")); err != nil {
		t.Fatal(err)
	}
	wantLines(t, p.pmo("check").err, "pmo: reminder: prototype-dir directory is missing (1): shots")
	p.pmoOK("uiux", "--no-base", "base.md", "--no-base", "shots/base.html", "--no-prototype-dir")
	assertUIUXJSON(t, p.pmoOK("uiux", "--json"), `"base":[]`)
}

func TestUIUXValidation(t *testing.T) {
	t.Parallel()
	p := uiuxProject(t)
	p.writeUIUXFiles("home.html", "notes role=built")
	for _, tt := range []struct {
		args []string
		want string
	}{
		{[]string{"attach", "home", "notes role=built"}, "ends with reserved role suffix"},
		{[]string{"attach", "home", "home.html", "--role", "unknown"}, "unknown file role"},
		{[]string{"link", "menu", "used-in", "home", "trigger=tap"}, "takes no trigger"},
		{[]string{"link", "home", "leads-to", "settings", "trigger=two words"}, "trigger must be one word"},
		{[]string{"link", "home", "leads-to", "settings", "trigger=two\u00a0words"}, "trigger must be one word"},
		{[]string{"link", "home", "leads-to", "settings", "step="}, "takes no step"},
		{[]string{"link", "prefs", "covers", "home", "step=A1"}, "must use digits and lowercase letters"},
		{[]string{"add", "screen", "Nested too deeply", "--in", "menu"}, "to 2 levels"},
		{[]string{"uiux", "--base", "home.html", "--no-base", "./home.html"}, "may be given only once"},
		{[]string{"uiux", "--prototype-dir", "shots", "--no-prototype-dir"}, "contradict"},
	} {
		r := p.pmo(tt.args...)
		if r.code == 0 || !strings.Contains(r.err, tt.want) {
			t.Errorf("%v: exit %d, stderr %q", tt.args, r.code, r.err)
		}
	}
}

func TestStoriesPlanDocDoesNotTakeAnExistingDocPath(t *testing.T) {
	t.Parallel()
	p := uiuxProject(t)
	p.add("doc", "Existing stories", "--path", "STORIES.md")
	p.pmoOK("check")
	if r := p.pmo("docs", "--write", "STORIES.md"); r.code != 1 || !strings.Contains(r.err, "where a doc of the preset is written") {
		t.Errorf("enable story doc: exit %d, stderr %q", r.code, r.err)
	}
	wantLines(t, p.read("STORIES.md"), "# Existing stories")
}

func TestUIUXHintsAndFormat1Compatibility(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	screen := p.pmo("add", "screen", "Home")
	for _, want := range []string{"--role prototype|built|exploration", "draws/leads-to/used-in", "rejected options"} {
		if screen.code != 0 || !strings.Contains(screen.err, want) {
			t.Errorf("screen hint lacks %q: %s", want, screen.err)
		}
	}
	story := p.pmo("add", "story", "Open preferences")
	if story.code != 0 || strings.Count(story.err, "pmo: hint:") != 1 ||
		!strings.Contains(story.err, "covers") || !strings.Contains(story.err, "pmo plan") {
		t.Errorf("story hint: %s", story.err)
	}
	if packedRun() {
		return
	}
	p.writeUIUXFiles("home.html")
	for _, args := range [][]string{
		{"attach", "home", "home.html", "--role", "built"},
		{"link", "open-preferences", "covers", "home", "step=a"},
		{"link", "home", "leads-to", "home", "trigger=tap"},
		{"uiux", "--base", "home.html"},
	} {
		if r := p.pmo(args...); r.code != 1 || !strings.Contains(r.err, "require format 2") {
			t.Errorf("%v: exit %d, stderr %q", args, r.code, r.err)
		}
	}
	wantLines(t, p.pmoOK("attach", "home", "home.html"), "home  home.html")
	assertUIUXJSON(t, p.pmoOK("uiux", "--json"), `"base":[]`)
}

func (p *project) writeUIUXFiles(names ...string) {
	p.t.Helper()
	for _, name := range names {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(p.dir, name)), 0o750); err != nil {
			p.t.Fatal(err)
		}
		p.write(name, "fixture")
	}
}

func assertUIUXJSON(t *testing.T, out string, want ...string) {
	t.Helper()
	data, err := json.Marshal(json.RawMessage(out))
	if err != nil {
		t.Fatal(err)
	}
	compact := string(data)
	for _, val := range want {
		if !strings.Contains(compact, val) {
			t.Errorf("JSON lacks %s:\n%s", val, out)
		}
	}
}
