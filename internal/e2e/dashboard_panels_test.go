package e2e

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// largePlanPage writes the dashboard of a road with three docs, two of them under one title, and returns its path.
func largePlanPage(t *testing.T) string {
	t.Helper()
	p := roadProject(t)
	if err := os.Mkdir(filepath.Join(p.dir, "docs"), 0o750); err != nil {
		t.Fatal(err)
	}
	p.write("docs/flow.png", "\x89PNG\r\n\x1a\n")
	p.write("docs/GUIDE.md", "# Guide\n\n![The flow](flow.png) and ![a badge](https://example.com/badge.png)\n\n## First part\n\nText.\n")
	p.write("docs/OTHER.md", "# Other\n\n## Second part\n\nText.\n")
	p.write("docs/OTHER_CN.md", "# Other\n\n## Second part in Chinese\n\nText.\n")
	p.pmoOK("import", "docs/GUIDE.md")
	p.pmoOK("import", "docs/OTHER.md")
	p.pmoOK("import", "docs/OTHER_CN.md")
	p.pmoInOK(`
add checkpoint "Far ahead" --id far-ahead
add task "A far task" --id far-task
link far-ahead delivers far-task
add task "An old task" --id old-task --status verified --proof TestOld
link first-step delivers old-task
add feature "Drawing" --id drawing
add feature "Edges" --id edges --in drawing
add decision "Facts over places" --id facts
link facts shapes edges
`, "batch")
	p.pmoOK("dashboard")
	return filepath.Join(p.dir, "pmo.html")
}

func TestDashboardOfALargePlanShowsOneThingAtATime(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "dashboard DOM behavior does not depend on packed store")
	page := largePlanPage(t)
	for i, c := range []struct{ hash, want, not string }{
		// every open checkpoint shows its work without a press, and a reached one is folded until something of it is opened
		{"", `data-id="far-task"`, `data-id="old-task"`},
		// the box says what its rows are, so no row repeats the word
		{"", `<span>2 features</span>`, `<span class="kind">feature: </span>Keep the context`},
		// the square with the number says checkpoint, so no row of this panel repeats the word
		{"", `>Second step</a>`, `<span class="kind">checkpoint: </span>`},
		// the drawing on top has the number of a checkpoint and not its name
		{"", `data-id="far-ahead"`, `>Far ahead</text>`},
		{"id=old-task", `data-id="old-task"`, ""},
		{"panel=decisions", `<h2 class="why-head"><span class="kind">feature group: </span>Drawing<span class="ties-count">1 decision</span>`, ""},
		{"panel=decisions", `<span class="kind">feature: </span>Edges`, `class="fold"`},
		{"panel=decisions", `<button class="toc toc-top" type="button" title="Drawing" aria-current="location"><span class="toc-name">Drawing</span>`, ""},
		// the contents name a checkpoint by the square with its number, as the line and the tree do
		{"", `title="Far ahead"><span class="twig-node" data-sym="checkpoint" data-word="checkpoint" role="img" aria-label="checkpoint 3">3</span>`, ""},
		{"panel=features", `<span class="toc-name">Drawing</span><span class="ties-count">1</span>`, ""},
		{"panel=features&view=board", "", `class="contents"`},
		{"panel=decisions&id=facts", `<span class="tie-title"><span class="kind">feature: </span>Edges</span>`, ""},
		{"panel=docs&id=guide", `<img class="figure" src="data:image/png;base64,iVBORw0KGgo=" alt="The flow">`, "Second part</"},
		{"panel=docs&id=guide", "<em>a badge</em>", `src="https:`},
		{"panel=docs", `<h2 class="folder-name">Docs<span class="ties-count">3</span></h2>`, ""},
		// two docs with one title are told apart by their files, and a doc whose title is its own needs no file
		{"panel=docs", `<span class="toc-name">Other</span><span class="toc-file">OTHER.md</span>`, `<span class="toc-name">Guide</span><span class="toc-file">`},
		{"panel=docs", `<span class="toc-name">Other</span><span class="toc-file">OTHER_CN.md</span>`, ""},
	} {
		t.Run(fmt.Sprintf("%d", i), func(t *testing.T) {
			t.Parallel()
			dom := dumpDOM(t, page, c.hash)
			if !strings.Contains(dom, c.want) || (c.not != "" && strings.Contains(dom, c.not)) {
				t.Errorf("#%s: want %q and not %q", c.hash, c.want, c.not)
			}
		})
	}
}

func TestEveryCommandKeepsTheDashboardUpToDate(t *testing.T) {
	t.Parallel()
	p := roadProject(t)
	has := func(step, text string, want bool) {
		t.Helper()
		if strings.Contains(p.read("pmo.html"), text) != want {
			t.Errorf("%s: the page holds %q: %v, want %v", step, text, !want, want)
		}
	}
	if _, err := os.Stat(filepath.Join(p.dir, "pmo.html")); err == nil {
		t.Fatal("a command made a page that nobody asked for")
	}
	p.write("pmo.html", "mine")
	p.add("feature", "Not for this file")
	if got := p.read("pmo.html"); got != "mine" {
		t.Fatalf("pmo wrote over a file that is not its page: %.40q", got)
	}
	p.pmoOK("dashboard")
	p.add("feature", "Seen at once")
	has("after a change", "Seen at once", true)
	before := p.read("pmo.html")
	p.pmoOK("list")
	if p.read("pmo.html") != before {
		t.Error("the page was written again with nothing new to show")
	}
	// git changes the store too, and the next command notices it
	p.git("add", "-A")
	p.git("commit", "-q", "-m", "x")
	p.git("checkout", "-q", "-b", "side")
	p.add("feature", "Only on the side")
	p.git("commit", "-q", "-a", "-m", "y")
	p.git("checkout", "-q", "-")
	has("before any command", "Only on the side", true)
	p.pmoOK("list")
	has("after a command that reads", "Only on the side", false)
}

func TestAnOpenDashboardCanAskItsFileWhenItWasWritten(t *testing.T) {
	t.Parallel()
	p := roadProject(t)
	p.pmoOK("dashboard")
	p.write("frame.html", `<body><iframe src="pmo.html?look#stamp"></iframe><script>addEventListener("message", (e) => { document.body.append("heard " + e.data); });</script>`)
	m := regexp.MustCompile(`<meta name="pmo-page" content="([0-9a-f]+ [0-9]+)">`).FindStringSubmatch(p.read("pmo.html"))
	if m == nil {
		t.Fatal("the page does not say when it was written")
	}
	if dom := dumpDOMWhen(t, filepath.Join(p.dir, "frame.html"), "", `document.body.textContent.includes("heard ")`); !strings.Contains(dom, "heard "+m[1]) {
		t.Errorf("the frame did not hear %q:\n%s", m[1], dom)
	}
}

// A window that gets the focus, which a busy machine may do at any time, puts one hidden frame into the page. That frame
// is what the tests of the store text leave out, and it is no more than that.
func TestAFocusedDashboardHoldsOnlyItsOwnLookFrame(t *testing.T) {
	t.Parallel()
	p := roadProject(t)
	p.pmoOK("dashboard")
	probe := `<script>window.dispatchEvent(new Event("focus")); document.documentElement.dataset.focused = "1"</script>`
	p.write("focus.html", strings.Replace(p.read("pmo.html"), "</body>", probe+"</body>", 1))
	dom := dumpDOMWhen(t, filepath.Join(p.dir, "focus.html"), "", `document.documentElement.dataset.focused`)
	if !ownLookFrame.MatchString(dom) {
		t.Fatal("a focus event did not put the look frame into the page, or it is not what the tests leave out")
	}
	if rest := ownLookFrame.ReplaceAllString(dom, ""); strings.Contains(rest, "<iframe") {
		t.Error("another frame is in the page")
	}
}

func TestAWorktreeHasTheNameOfItsRepository(t *testing.T) {
	t.Parallel()
	p := roadProject(t)
	p.git("add", "-A")
	p.git("commit", "-q", "-m", "x")
	tree := &project{t: t, dir: filepath.Join(t.TempDir(), "some-branch")}
	p.git("worktree", "add", "-q", tree.dir)
	if want, got := filepath.Base(p.dir)+"\n", tree.pmoOK("summary"); !strings.HasPrefix(got, want) {
		t.Errorf("summary starts with %.30q, want %q", got, want)
	}
}

// A project with modules is read one level at a time, and a milestone of the project shows the checkpoints it waits for, by module.
func TestDashboardReadsAProjectWithModulesOneLevelAtATime(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add module "The harness" --id harness --path docs/harness
add module "The desktop app" --id desktop --path docs/desktop
add module "The models" --id models --path docs/models
add checkpoint "Tools" --id tools --in harness --status verified --proof "TestTools"
add checkpoint "Sessions" --id sessions --in harness
add checkpoint "Composer" --id composer --in desktop
add feature "A text box" --id text-box --in desktop
add milestone "MVP" --id mvp
link mvp waits-for tools
link mvp waits-for composer
link composer delivers text-box
`, "batch")
	p.pmoOK("dashboard")
	page := filepath.Join(p.dir, "pmo.html")
	has := func(dom, what string, want ...string) {
		t.Helper()
		for _, w := range want {
			if !strings.Contains(dom, w) {
				t.Errorf("%s lacks %q", what, w)
			}
		}
	}
	lacks := func(dom, what string, bad ...string) {
		t.Helper()
		for _, w := range bad {
			if strings.Contains(dom, w) {
				t.Errorf("%s has %q", what, w)
			}
		}
	}
	whole := dumpDOM(t, page, "")
	// the milestone with what it waits for, by module, and a row that leads into each module
	has(whole, "the page of the project", `class="level"`, `data-id="mvp"`, `class="gate-count">1/2<`, `class="cp-line" href="#id=tools"`, `class="cp-line" href="#id=composer"`,
		`class="mod-drill-btn" href="#module=harness"`, `class="row module-row" href="#module=models"`, ">Milestones<")
	// the road of a module is not on the page of the project
	lacks(whole, "the page of the project", `data-id="sessions"`, `class="row module-row" href="#module=harness"`, "<p>This project has no checkpoint yet.</p>")
	features := dumpDOM(t, page, "panel=features")
	has(features, "the features of the project", `class="row module-row" href="#panel=features&amp;module=desktop"`)
	lacks(features, "the features of the project", `data-id="text-box"`, "<p>This project has no feature yet.</p>")
	inside := dumpDOM(t, page, "module=harness&id=tools")
	has(inside, "the page of a module", `class="level-at">The harness<`, `data-id="sessions"`, "awaited by", `class="kind">`+filepath.Base(p.dir)+` · <`)
	lacks(inside, "the page of a module", `data-id="composer"`, `class="row module-row"`)
	has(dumpDOM(t, page, "module=models"), "a module with no road", "<p>This module has no checkpoint yet.</p>")
}

//go:embed testdata/project.test.js
var projectRoadChecks string

func checkProjectPage(t *testing.T, p *project, mode string) {
	t.Helper()
	p.pmoOK("dashboard")
	script := `<script data-mode="` + mode + `">` + projectRoadChecks + "</script>"
	p.write("road-check.html", strings.Replace(p.read("pmo.html"), "</body>", script+"</body>", 1))
	dom := dumpDOMWhen(t, filepath.Join(p.dir, "road-check.html"), "", `document.getElementById("project-result") && document.getElementById("project-result").textContent !== ""`)
	if report := regexp.MustCompile(`<output id="project-result">(.*?)</output>`).FindStringSubmatch(dom); len(report) < 2 || report[1] != "passed" {
		t.Fatalf("%s browser checks: %v", mode, report)
	}
}

func assertProjectRoadDOM(t *testing.T, plan, mode, after string) {
	t.Helper()
	p := newProject(t)
	p.pmoInOK(plan, "batch")
	checkProjectPage(t, p, mode)
	if after != "" {
		p.pmoInOK(after, "batch")
		checkProjectPage(t, p, "fallback")
	}
}

func TestDashboardCrossModuleRoadmapBPlus(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "dashboard DOM behavior does not depend on packed store")
	assertProjectRoadDOM(t, projectRoadPlan, "waves", projectRoadFallbackPatch)
	assertProjectRoadDOM(t, projectRoadEdgesPlan, "edges", "")
	assertProjectRoadDOM(t, projectRoadClassicPlan, "classic", "")
}

const projectRoadFallbackPatch = `
set desktop-wave status=archived
set runtime-wave status=archived
set next-wave status=archived
set done-wave status=archived
link cycle-one waits-for cycle-two
link cycle-two waits-for cycle-one
`

const projectRoadEdgesPlan = `
add module "Runtime" --id runtime --path docs/runtime
add module "Desktop" --id desktop --path docs/desktop
add checkpoint "Base" --id base-cp --in runtime
add checkpoint "Mid" --id mid-cp --in desktop
add checkpoint "Top" --id top-cp --in desktop
add release "Inner train" --id inner-wave
add milestone "Bridge gate" --id bridge-gate --in desktop
add release "Outer wave" --id outer-wave --in desktop
link inner-wave waits-for base-cp
link mid-cp waits-for inner-wave
link bridge-gate waits-for mid-cp
link top-cp waits-for bridge-gate
link outer-wave waits-for top-cp
`

const projectRoadClassicPlan = `
add module "Runtime" --id runtime --path docs/runtime
add checkpoint "Module stop" --id mod-cp --in runtime
add checkpoint "Root stop" --id root-cp
add milestone "Root bar" --id root-bar
add release "Cross rel" --id cross-rel
link cross-rel waits-for mod-cp
`

const projectRoadPlan = `
add module "Models" --id models --path docs/models
add module "Runtime" --id runtime --path docs/runtime
add module "Desktop" --id desktop --path docs/desktop
add module "Eval" --id eval --path docs/eval
add module "Empty module" --id empty --path docs/empty
add checkpoint "Known" --id known --in runtime --status verified
add checkpoint "Core" --id core --in runtime
add feature "Implementation" --id implementation --in runtime --status building
add checkpoint "Model wire" --id model-wire --in models
add checkpoint "Eval run" --id eval-run --in eval
add checkpoint "Interface" --id interface --in desktop
add checkpoint "After" --id after --in desktop
add checkpoint "Old" --id old --in desktop --status archived
add checkpoint "Later" --id later --in desktop
add checkpoint "Legacy root" --id legacy-root --status archived
add checkpoint "Cycle one" --id cycle-one --in runtime
add checkpoint "Cycle two" --id cycle-two --in runtime
add milestone "Local milestone" --id local --in runtime
add release "Runtime v0.4.0" --id runtime-wave --in runtime
add release "Desktop v0.1.0" --id desktop-wave --in desktop --summary "The first desktop release"
add release "Next wave" --id next-wave
add release "Done wave" --id done-wave --status verified
link local waits-for known
link core delivers implementation
link core waits-for model-wire
link runtime-wave waits-for core
link desktop-wave waits-for runtime-wave
link desktop-wave waits-for after
link desktop-wave waits-for old
link after waits-for interface
link interface waits-for core
link interface waits-for model-wire
link interface waits-for eval-run
link interface waits-for known
link next-wave waits-for later
link done-wave waits-for known
`

// A doc that is also read on a code host carries a little HTML. The page draws the tags on its short list, and any other stays text.
// ownFrame is the hidden frame in which the dashboard opens its own file to see whether it was written again.
var ownFrame = regexp.MustCompile(`<iframe hidden="" src="file://[^"]*/pmo\.html\?look#stamp"></iframe>`)

func TestDashboardDrawsTheHTMLOfADocAndNothingElse(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.write("look.png", "\x89PNG\r\n\x1a\n")
	p.write("body.md", "<!-- a note for the writer -->\n<div align=\"center\">\n\n<img src=\"look.png\" alt=\"The look\" width=\"120\">\n\n**Bold** in the middle.\n\n"+
		"<sub>Built with [a tool](https://example.com/tool).</sub>\n\n</div>\n\nPress <kbd>j</kbd> to move.<br>A second line, and <img src=\"gone.png\" alt=\"a picture that is not here\">.\n\n"+
		"<details>\n<summary>More</summary>\n\nHidden words.\n\n</details>\n\n"+
		"<img src=\"look.png\" onerror=\"document.title='pwned'\">\n\n<div onclick=\"document.title='pwned'\">\n\nstill text\n\n</div>\n\n<a href=\"javascript:document.title='pwned'\">a bad link</a> and <iframe src=\"look.png\"></iframe>\n")
	p.pmoOK("add", "feature", "A doc with tags", "--id", "tags", "--body", "@body.md")
	p.pmoOK("dashboard")
	dom := dumpDOM(t, filepath.Join(p.dir, "pmo.html"), "panel=features&id=tags")
	for _, w := range []string{
		`<div class="md-center">`, `<img class="figure" src="data:image/png;base64,`, `alt="The look" width="120">`, `<strong>Bold</strong> in the middle.`,
		`<sub>Built with <a class="ref" href="https://example.com/tool"`, `<kbd>j</kbd>`, `<br>A second line`, `<em>a picture that is not here</em>`, `<details><summary>More</summary><p>Hidden words.</p></details>`,
	} {
		if !strings.Contains(dom, w) {
			t.Errorf("the page lacks %q", w)
		}
	}
	// a tag with an attribute that is not on the list stays text, and a link with a script in it goes nowhere
	for _, w := range []string{`&lt;img src="look.png" onerror=`, `&lt;div onclick=`, `&lt;iframe src="look.png"&gt;`, `<a class="ref" href="#" rel="noopener">a bad link</a>`} {
		if !strings.Contains(dom, w) {
			t.Errorf("the page lacks the text %q", w)
		}
	}
	// The page draws one frame of its own: while it has no focus, as in a browser with no window, it opens itself in a
	// hidden frame every few seconds to see whether its file was written again. That frame is no part of the doc, so it
	// is taken out before the check, and any other frame still fails it.
	drawn := ownFrame.ReplaceAllString(dom, "")
	for _, w := range []string{"&lt;!-- a note for the writer", "<title>pwned", "<iframe", "<div onclick"} {
		if at := strings.Index(drawn, w); at >= 0 {
			t.Errorf("the page drew what it must not, %q: …%s…", w, drawn[max(0, at-300):min(len(drawn), at+300)])
		}
	}
}

// What blocks a checkpoint and what is halted name their block in the colour of a halt. What is on hold has no colour.
func TestDashboardNamesWhatStopsACheckpointInTheColourOfAHalt(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add checkpoint "The step" --id the-step
add issue "A wall" --id wall --status agreed
add feature "Stuck" --id stuck --status halted
add feature "Waiting" --id waiting --status on-hold
link wall blocks the-step
link the-step delivers stuck
link the-step delivers waiting
`, "batch")
	p.pmoOK("dashboard")
	dom := dumpDOM(t, filepath.Join(p.dir, "pmo.html"), "")
	for _, w := range []string{`<span>1 blocker</span>`, `<span>1 halted</span>`, `<span>1 on hold</span>`} {
		if !strings.Contains(dom, w) {
			t.Fatalf("the page lacks the block %q", w)
		}
	}
	if n := strings.Count(dom, `<h2 class="head head-block st-halted">`); n != 2 {
		t.Errorf("%d blocks are named in the colour of a halt, want the blockers and the halted", n)
	}
	if !strings.Contains(dom, `<h2 class="head head-block"><svg viewBox="0 0 16 16" width="16" height="16" class="icon st-on-hold"`) {
		t.Error("what is on hold must have no colour")
	}
}

func TestDashboardI18n(t *testing.T) {
	t.Parallel()
	p := roadProject(t)
	rawCatalog := p.pmoOK("dashboard", "--i18n-keys")
	var cat struct {
		Lang    string            `json:"lang"`
		Strings map[string]string `json:"strings"`
	}
	if err := json.Unmarshal([]byte(rawCatalog), &cat); err != nil || cat.Lang != "en" || cat.Strings["panel.roadmap"] != "Roadmap" {
		t.Fatalf("--i18n-keys: %v %+v", err, cat)
	}
	if err := os.MkdirAll(filepath.Join(p.dir, "docs"), 0o750); err != nil {
		t.Fatal(err)
	}
	p.write("docs/zh-CN.json", `{"lang": "zh-CN", "strings": {"panel.roadmap": "路线图", "panel.features": "功能", "foot.keys": "快捷键提示"}}`)
	if !packedRun() {
		if r := p.pmo("dashboard", "--i18n", "docs/zh-CN.json"); r.code != 1 || !strings.Contains(r.err, "pmo upgrade") {
			t.Fatalf("expected v1 upgrade error, got exit %d %q", r.code, r.err)
		}
		p.pmoOK("upgrade")
	}
	p.pmoOK("dashboard", "--i18n", "docs/zh-CN.json")
	page := p.read("pmo.html")
	_, rest := splitPage(t, page)
	checkPageCode(t, rest)
	if !strings.Contains(page, `<html lang="zh-CN">`) {
		t.Errorf("page lacks zh-CN html lang")
	}
	if st := p.storeText(); !strings.Contains(st, "translations: docs/zh-CN.json") {
		t.Errorf("store missing translations setting:\n%s", st)
	}
	dom := dumpDOM(t, filepath.Join(p.dir, "pmo.html"), "")
	for _, want := range []string{"路线图", "功能", "快捷键提示", "Goals"} {
		if !strings.Contains(dom, want) {
			t.Errorf("rendered DOM lacks %q", want)
		}
	}
	if r := p.pmo("check"); r.code != 0 || r.err != "" {
		t.Errorf("check failed: exit %d %q %q", r.code, r.out, r.err)
	}
	// missing translation file triggers a reminder on check and fails dashboard loudly
	checkMissingDashboardI18n(t, p)
	p.pmoOK("dashboard", "--no-i18n")
	if !strings.Contains(p.read("pmo.html"), `<html lang="en">`) || strings.Contains(p.storeText(), "translations:") {
		t.Error("--no-i18n did not restore English")
	}
}

func TestDashboardI18nWarnsAboutUnknownCatalogKeys(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoOK("upgrade")
	p.write("labels.json", `{"lang":"zh-CN","strings":{"panel.roadmapp":"typo","panel.roadmap":"路线图","future.key":"for a newer version"}}`)
	r := p.pmo("dashboard", "--i18n", "labels.json", "--json")
	var output struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal([]byte(r.out), &output); r.code != 0 || err != nil || filepath.Base(output.Path) != "pmo.html" {
		t.Fatalf("dashboard: exit %d stdout %q stderr %q", r.code, r.out, r.err)
	}
	const warn = "dashboard translation \"labels.json\" has unknown keys [\"future.key\" \"panel.roadmapp\"]"
	if !strings.Contains(r.err, warn) {
		t.Errorf("dashboard stderr %q, want %q", r.err, warn)
	}

	// Rebuilding uses the saved translation file without repeating the import warning.
	if r := p.pmo("dashboard"); r.code != 0 || strings.Contains(r.err, "unknown keys") {
		t.Fatalf("dashboard rebuild: exit %d stdout %q stderr %q", r.code, r.out, r.err)
	}
	data, _ := splitPage(t, p.read("pmo.html"))
	for _, want := range []string{`"panel.roadmap":"路线图"`, `"panel.roadmapp":"typo"`, `"future.key":"for a newer version"`} {
		if !strings.Contains(data, want) {
			t.Errorf("dashboard data missing %s", want)
		}
	}
}

func checkMissingDashboardI18n(t *testing.T, p *project) {
	t.Helper()
	if err := os.Remove(filepath.Join(p.dir, "docs", "zh-CN.json")); err != nil {
		t.Fatal(err)
	}
	if r := p.pmo("check"); r.code != 0 || !strings.Contains(r.err, "translation file is missing") {
		t.Errorf("missing i18n check: exit %d stderr %q", r.code, r.err)
	}
	if r := p.pmo("dashboard"); r.code != 1 || !strings.Contains(r.err, "i18n") {
		t.Errorf("missing i18n dashboard: exit %d stderr %q", r.code, r.err)
	}
	for _, bad := range [][]string{{"dashboard", "--i18n-keys", "--out", "x.html"}, {"dashboard", "--i18n", "a.json", "--no-i18n"}} {
		if r := p.pmo(bad...); r.code != 2 {
			t.Errorf("%v: exit %d, want 2", bad, r.code)
		}
	}
}

func TestDashboardReadOnlyNotesScopesAndCJKSnippet(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "dashboard DOM behavior does not depend on packed store")
	p := roadProject(t)
	cjkBody := strings.Repeat("前面背景说明文字", 10) + "这里是离线面板关键词后续解释文字"
	p.pmoInOK(`
add design "Keep paths scoped" --id keep-paths-scoped --scope internal/views,internal/cli
add issue "Review trade-off" --id review-trade-off --note "cross-session check against TestFoo"
`, "batch")
	p.pmoInOK(cjkBody, "add", "issue", "中文长正文条目", "--id", "cjk-body-item", "--body", "-")
	p.pmoOK("dashboard")
	page := filepath.Join(p.dir, "pmo.html")
	for hash, wants := range map[string][]string{
		"panel=issues":           {`title="Has model note"`, `data-id="review-trade-off"`},
		"id=review-trade-off":    {`<dt class="fact-name">Note</dt>`, `cross-session check against TestFoo`},
		"id=keep-paths-scoped":   {`<dt class="fact-name">Scope</dt>`, `<code>internal/cli</code>`, `<code>internal/views</code>`},
		"panel=search&q=TestFoo": {`data-id="review-trade-off"`, `cross-session check`},
		"panel=search&q=离线面板关键词": {`data-id="cjk-body-item"`, `…`, `离线面板关键词`},
	} {
		t.Run(hash, func(t *testing.T) {
			t.Parallel()
			dom := dumpDOM(t, page, hash)
			for _, want := range wants {
				if !strings.Contains(dom, want) {
					t.Errorf("#%s lacks %q\n%s", hash, want, dom)
				}
			}
		})
	}
}

// longRoad is a road with one checkpoint reached, a milestone that was archived, and twenty open checkpoints that wait for
// one another in turn.
func longRoad(t *testing.T) *project {
	t.Helper()
	p := newProject(t)
	var batch strings.Builder
	batch.WriteString("add checkpoint \"Done\" --id done --status verified --proof run\n")
	batch.WriteString("add milestone \"Legacy 1.0\" --id legacy-gate --status archived\n")
	for i := 1; i <= 20; i++ {
		fmt.Fprintf(&batch, "add checkpoint \"Ahead %d\" --id cp-%d --status agreed\n", i, i)
		if i > 1 {
			fmt.Fprintf(&batch, "link cp-%d waits-for cp-%d\n", i, i-1)
		}
	}
	p.pmoInOK(batch.String(), "batch")
	return p
}

// The drawing of a road that is wider than its room starts at the stop that is open, and a cue at each end counts the
// stops out of sight, every one of which is hidden whole. What was archived is not drawn.
func TestDashboardRoadmapLineScrollsAndSkipsArchived(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "dashboard DOM behavior does not depend on packed store")
	p := longRoad(t)
	p.pmoOK("dashboard")
	// The probe runs right after the first draw and before any frame, so the drawing must be placed by then and not one frame later.
	probe := `<script>document.documentElement.dataset.cueAtDraw = String(!!document.querySelector(".line-cue.is-left:not([hidden])"))</script>`
	p.write("line-check.html", strings.Replace(p.read("pmo.html"), "</body>", probe+"</body>", 1))
	dom := dumpDOMWhen(t, filepath.Join(p.dir, "line-check.html"), "id=cp-14", `document.documentElement.dataset.cueAtDraw !== undefined`)
	if !strings.Contains(dom, `data-cue-at-draw="true"`) {
		t.Error("the long road has no left cue when the page is first drawn")
	}

	start, end, script := strings.Index(dom, `<div class="line-wrap`), strings.Index(dom, `<div class="road">`), strings.Index(dom, `<script id="pmo-data"`)
	if start < 0 || end <= start || script <= end {
		t.Fatalf("could not locate .line-wrap / .road boundaries in DOM:\n%s", dom)
	}
	drawing, roadDOM := dom[start:end], dom[end:script]
	if strings.Contains(drawing, `legacy-gate`) || strings.Contains(drawing, `Legacy 1.0`) {
		t.Errorf("the drawing holds an archived milestone:\n%s", drawing)
	}
	cue := func(side, label, text string) int {
		m := regexp.MustCompile(`<button type="button" class="line-cue is-` + side + `" aria-label="` + label + `">` + text + `</button>`).FindStringSubmatch(drawing)
		if m == nil {
			t.Fatalf("the drawing has no cue on the %s:\n%s", side, drawing)
		}
		n, _ := strconv.Atoi(m[1])
		return n
	}
	before, after := cue("left", "Show earlier stops", `‹ (\d+)`), cue("right", "Show later stops", `(\d+) ›`)
	stops := regexp.MustCompile(`class="graph-stop[^"]*" href="#id=([^"]*)"`).FindAllStringSubmatch(drawing, -1)
	if len(stops) != 20 || before == 0 || after == 0 || before+after >= 20 {
		t.Fatalf("%d stops, %d hidden before and %d after", len(stops), before, after)
	}
	for i, stop := range stops {
		hidden := i < before || i >= len(stops)-after
		if cut := strings.Contains(stop[0], "is-cut"); cut != hidden || (hidden && stop[1] == "cp-14") {
			t.Errorf("stop %s: is-cut is %v, want %v, since the cues say %d and %d are hidden", stop[1], cut, hidden, before, after)
		}
	}
	if strings.Contains(roadDOM, `data-id="legacy-gate"`) || !strings.Contains(roadDOM, `<span>1 archived</span>`) || !strings.Contains(roadDOM, `class="icon st-archived"`) {
		t.Errorf("archived milestone did not move into folded archived block:\n%s", roadDOM)
	}
}

func TestDashboardMatrixExcludesParentFeatureGroups(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "dashboard DOM behavior does not depend on packed store")
	p := newProject(t)
	p.pmoInOK(`
add feature "Group" --id grp
add feature "Leaf A" --id leaf-a --in grp --effort S
add feature "Leaf B" --id leaf-b --in grp --effort M
`, "batch")
	p.pmoOK("dashboard")
	dom := dumpDOM(t, filepath.Join(p.dir, "pmo.html"), "panel=features&view=matrix")
	bodyDOM, _, _ := strings.Cut(dom, `<script id="pmo-data"`)
	if strings.Contains(bodyDOM, `data-id="grp"`) || strings.Contains(bodyDOM, "left out") {
		t.Errorf("dashboard matrix must exclude parent feature groups:\n%s", bodyDOM)
	}
	if !strings.Contains(bodyDOM, `data-id="leaf-a"`) || !strings.Contains(bodyDOM, `data-id="leaf-b"`) {
		t.Errorf("dashboard matrix missing leaf features:\n%s", bodyDOM)
	}
}
