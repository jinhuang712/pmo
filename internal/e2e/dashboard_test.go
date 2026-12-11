package e2e

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const (
	dataOpen  = `<script id="pmo-data" type="application/json">`
	dataClose = "</script>"
)

// splitPage cuts a page into the embedded data and everything else.
func splitPage(t *testing.T, page string) (data, rest string) {
	t.Helper()
	i := strings.Index(page, dataOpen)
	if i < 0 {
		t.Fatal("the page has no data script")
	}
	j := strings.Index(page[i:], dataClose)
	if j < 0 {
		t.Fatal("the data script does not end")
	}
	return page[i+len(dataOpen) : i+j], page[:i] + page[i+j+len(dataClose):]
}

// evilProject is the project of the views with items whose text tries to run as code.
func evilProject(t *testing.T) *project {
	p := viewsProject(t)
	p.write("evil.md", "<script>document.title = 'pwned-body'</script>\n</script><img src=x onerror=\"document.title='pwned-img'\">\n\n"+
		"# A heading **bold** and `code <b>`\n\n- see [[push-back]]\n- [bad](javascript:document.title='pwned-link') and [good](https://example.com/page)\n\n```\n<script>fenced()</script>\n```\n")
	p.pmoOK("add", "feature", `<img src=x onerror="document.title='pwned-title'">`, "--id", "evil", "--summary", `<b onmouseover=alert(1)>sum</b>`, "--body", "@evil.md")
	return p
}

// checkPageCode looks at the page outside its data for what must never be there.
func checkPageCode(t *testing.T, rest string) {
	t.Helper()
	// it loads nothing from a network: no URL outside the data, no tag that fetches a file
	for _, bad := range []string{"http://", "https://", "//cdn", "<link", "@import", "url(", " src=", "<iframe", "<img"} {
		if strings.Contains(rest, bad) {
			t.Errorf("the page, outside its data, holds %q", bad)
		}
	}
	// a person reads the page and never runs pmo, so it names no command
	if m := regexp.MustCompile(`pmo (add|set|import|init|link|render|dashboard)\b`).FindString(rest); m != "" {
		t.Errorf("the page tells its reader to run %q", m)
	}
	// nothing in the code builds markup out of text
	for _, bad := range []string{"innerHTML", "outerHTML", "insertAdjacentHTML", "document.write", "eval(", "new Function", "setTimeout(\""} {
		if strings.Contains(rest, bad) {
			t.Errorf("the code uses %s", bad)
		}
	}
}

func TestDashboardPageIsOneSelfContainedFile(t *testing.T) {
	t.Parallel()
	p := evilProject(t)
	out := p.pmoOK("dashboard")
	want := filepath.Join(p.dir, "pmo.html")
	if resolved, _ := filepath.EvalSymlinks(p.dir); strings.TrimSpace(out) != want && strings.TrimSpace(out) != filepath.Join(resolved, "pmo.html") {
		t.Fatalf("dashboard printed %q, want %q", out, want)
	}
	page := p.read("pmo.html")
	data, rest := splitPage(t, page)
	checkPageCode(t, rest)
	// the data is one JSON value that holds every item, and no < can end the script
	if strings.Contains(data, "<") || strings.Contains(data, "</script") {
		t.Error("the data holds a <, which could end the script")
	}
	var d struct {
		Project string
		Items   []struct {
			ID, Title, Body string
			Tags            []string
		}
		Preset struct{ Statuses []struct{ Name string } }
	}
	if err := json.Unmarshal([]byte(data), &d); err != nil {
		t.Fatalf("the data is not JSON: %v", err)
	}
	if n := strings.Count(p.pmoOK("list"), "\n"); len(d.Items) != n {
		t.Errorf("the data holds %d items, the store %d", len(d.Items), n)
	}
	if len(d.Preset.Statuses) != 10 || d.Project != filepath.Base(p.dir) {
		t.Errorf("%d statuses, project %q", len(d.Preset.Statuses), d.Project)
	}
	for _, it := range d.Items {
		if it.ID == "evil" && (!strings.Contains(it.Body, "</script><img src=x onerror=") || !strings.HasPrefix(it.Title, "<img")) {
			t.Errorf("the evil item came back changed: %+v", it)
		}
	}
	// every script closes where the page says: the data and the code, and nothing a body wrote
	if got, want := strings.Count(page, "</script>"), strings.Count(page, "<script"); got != want {
		t.Errorf("%d script tags open and %d close", want, got)
	}
	if !strings.Contains(rest, "prefers-color-scheme: dark") || !strings.Contains(rest, "max-width: 900px") || !strings.Contains(rest, `"/": () => search.focus()`) || !strings.Contains(rest, `"Escape"`) {
		t.Error("the page lacks dark mode, the narrow layout or its keys")
	}
}

func TestDashboardGitignoreOutAndRepeat(t *testing.T) {
	t.Parallel()
	p := viewsProject(t)
	p.pmoOK("dashboard")
	p.pmoOK("dashboard")
	if got := p.read(".gitignore"); strings.Count(got, "pmo.html\n") != 1 {
		t.Errorf(".gitignore:\n%s", got)
	}
	// init puts the line there at once
	q := &project{t: t, dir: t.TempDir()}
	q.git("init", "-q")
	q.pmoOK("init")
	if !strings.Contains(q.read(".gitignore"), "pmo.html\n") {
		t.Errorf("init did not add pmo.html:\n%s", q.read(".gitignore"))
	}
	if st := q.git("status", "--porcelain"); strings.Contains(st, "pmo.html") {
		t.Errorf("the page shows in git status:\n%s", st)
	}
	// --out names the file, from the folder the command runs in, and does not touch .gitignore
	r := p.pmoOK("dashboard", "--out", "out/view.html")
	if _, err := os.Stat(filepath.Join(p.dir, "out", "view.html")); err != nil || !strings.HasSuffix(strings.TrimSpace(r), "out/view.html") {
		t.Errorf("--out: %v %q", err, r)
	}
	// outside git no .gitignore is made
	nogit := &project{t: t, dir: t.TempDir()}
	nogit.pmoOK("init")
	nogit.add("feature", "A feature")
	nogit.pmoOK("dashboard")
	if _, err := os.Stat(filepath.Join(nogit.dir, ".gitignore")); err == nil {
		t.Error("no .gitignore outside git")
	}
	if r := nogit.pmo("dashboard", "extra"); r.code != 2 {
		t.Errorf("dashboard with an argument: exit %d", r.code)
	}
}

// chrome is the browser used to run the page, when this machine has one.
func chrome(t *testing.T) string {
	t.Helper()
	for _, c := range []string{"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"} {
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	if c, err := exec.LookPath("google-chrome"); err == nil {
		return c
	}
	t.Skip("no Chrome on this machine")
	return ""
}

var chromeSlots = make(chan struct{}, 4)

// dumpDOM runs the page in a headless browser, which shows no window, and returns the page as it stands after its code ran.
func dumpDOM(t *testing.T, page, hash string) string {
	t.Helper()
	skipIfPacked(t, "dashboard DOM behavior does not depend on packed store")
	chromeSlots <- struct{}{}
	defer func() { <-chromeSlots }()
	profile := t.TempDir()
	r := run(t.TempDir(), "", chrome(t), "--headless", "--disable-gpu", "--window-size=1440,900", "--user-data-dir="+profile, "--dump-dom", "--virtual-time-budget=500", "file://"+page+"#"+hash)
	if r.code != 0 || !strings.Contains(r.out, "<html") {
		t.Fatalf("chrome: exit %d\n%s", r.code, r.err)
	}
	return r.out
}

func TestDashboardPageRunsInABrowserAndRunsNothingFromTheStore(t *testing.T) {
	t.Parallel()
	p := evilProject(t)
	p.pmoOK("dashboard")
	page := filepath.Join(p.dir, "pmo.html")
	dom := dumpDOM(t, page, "id=evil")
	if !regexp.MustCompile(`data-ready="\d+"`).MatchString(dom) {
		t.Error("the page did not draw")
	}
	// the code of the store ran as nothing: the title is the page's, and no tag came out of the text
	if !strings.Contains(dom, "<title>"+filepath.Base(p.dir)+" · pmo</title>") || strings.Contains(dom, "pwned-title</title>") {
		t.Errorf("the title changed")
	}
	if strings.Contains(dom, "<img") || strings.Contains(dom, "<b onmouseover") || regexp.MustCompile(`<script>(document|fenced)`).MatchString(dom) {
		t.Error("a tag from the text of the store is in the page")
	}
	// the text itself is shown, as text
	for _, w := range []string{"&lt;img src=x onerror=", "&lt;script&gt;fenced()&lt;/script&gt;", "&lt;b onmouseover=alert(1)&gt;sum&lt;/b&gt;"} {
		if !strings.Contains(dom, w) {
			t.Errorf("the page lacks the text %q", w)
		}
	}
	// a link with a script in it goes nowhere, and a link to a page is kept
	if strings.Contains(dom, `href="javascript:`) || !strings.Contains(dom, `href="https://example.com/page"`) {
		t.Error("links in a body")
	}
	// each view draws, and a hash selects the filters
	for _, hash := range []string{"", "panel=features", "panel=features&view=board", "panel=features&view=matrix", "panel=tasks", "panel=issues", "panel=decisions", "panel=designs", "panel=uiux", "panel=docs", "panel=search&q=ux"} {
		t.Run("view/"+hash, func(t *testing.T) {
			t.Parallel()
			if dom := dumpDOM(t, page, hash); !regexp.MustCompile(`data-ready="\d+"`).MatchString(dom) {
				t.Errorf("view %q did not draw", hash)
			}
		})
	}
	t.Run("search-merge", func(t *testing.T) {
		t.Parallel()
		found := dumpDOM(t, page, "panel=search&q=merge")
		if !strings.Contains(found, `data-id="merge-docs"`) || strings.Contains(found, `data-id="push-back"`) {
			t.Error("the search in the hash was not made")
		}
	})
	t.Run("module-lib", func(t *testing.T) {
		t.Parallel()
		inLib := dumpDOM(t, page, "panel=features&module=lib")
		if !strings.Contains(inLib, `data-id="lib-feature"`) || strings.Contains(inLib, `data-id="push-back"`) {
			t.Error("the module in the hash was not applied")
		}
	})
}

func TestDashboardShowsTheNewKindsWithTheirPicturesAndTimes(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "dashboard DOM behavior does not depend on packed store")
	p := roadProject(t)
	p.write("look.png", "\x89PNG\r\n\x1a\n")
	p.pmoInOK(`
add decision "One level only" --summary "a second level held features"
add design "Open comes first"
add screen "The roadmap" --status specced
attach the-roadmap look.png
`, "batch")
	p.git("add", "-A")
	p.git("commit", "-q", "-m", "x")
	p.pmoOK("dashboard")
	page := filepath.Join(p.dir, "pmo.html")
	for hash, want := range map[string]string{
		"":                        `aria-label="MVP, not cleared yet"`,
		"panel=features":          `<link rel="icon" href="data:image/png;base64,`,
		"id=second-step":          `aria-label="Status: implementation"`,
		"id=push-back":            `<span class="proof">TestPushBack</span>`,
		"panel=decisions":         `<div class="why-brief">a second level held features</div>`,
		"panel=designs":           `data-id="open-comes-first"`,
		"panel=uiux":              `<img class="cover-img" src="data:image/png;base64,iVBORw0KGgo="`,
		"id=release-0-1-0":        `<time class="when" title="changed `,
		"panel=decisions&id=gone": "No item has the ID gone.",
	} {
		t.Run(hash, func(t *testing.T) {
			t.Parallel()
			if dom := dumpDOM(t, page, hash); !strings.Contains(dom, want) {
				t.Errorf("#%s lacks %q", hash, want)
			}
		})
	}
}

func TestDashboardOfALargePlanShowsOneThingAtATime(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "dashboard DOM behavior does not depend on packed store")
	p := roadProject(t)
	if err := os.Mkdir(filepath.Join(p.dir, "docs"), 0o750); err != nil {
		t.Fatal(err)
	}
	p.write("docs/flow.png", "\x89PNG\r\n\x1a\n")
	p.write("docs/GUIDE.md", "# Guide\n\n![The flow](flow.png) and ![a badge](https://example.com/badge.png)\n\n## First part\n\nText.\n")
	p.write("docs/OTHER.md", "# Other\n\n## Second part\n\nText.\n")
	p.pmoOK("import", "docs/GUIDE.md")
	p.pmoOK("import", "docs/OTHER.md")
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
	page := filepath.Join(p.dir, "pmo.html")
	for i, c := range []struct{ hash, want, not string }{
		// every open checkpoint shows its work without a press, and a reached one is folded until something of it is opened
		{"", `data-id="far-task"`, `data-id="old-task"`},
		{"", `data-id="far-ahead"`, `class="leg-name" href="#id=far-ahead"`},
		{"id=old-task", `data-id="old-task"`, ""},
		{"panel=decisions", `<h2 class="why-head"><span class="kind">feature group: </span>Drawing<span class="ties-count">1 decision</span>`, ""},
		{"panel=decisions", `<span class="kind">feature: </span>Edges`, `class="fold"`},
		{"panel=decisions", `<button class="toc toc-top" type="button" title="Drawing" aria-current="location"><span class="toc-name">Drawing</span>`, ""},
		{"", `title="Far ahead"><svg`, ""},
		{"panel=features", `<span class="toc-name">Drawing</span><span class="ties-count">1</span>`, ""},
		{"panel=features&view=board", "", `class="contents"`},
		{"panel=decisions&id=facts", `<span class="tie-title"><span class="kind">feature: </span>Edges</span>`, ""},
		{"panel=docs&id=guide", `<img class="figure" src="data:image/png;base64,iVBORw0KGgo=" alt="The flow">`, "Second part</"},
		{"panel=docs&id=guide", "<em>a badge</em>", `src="https:`},
		{"panel=docs", `<h2 class="folder-name">Docs<span class="ties-count">2</span></h2>`, ""},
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
	if dom := dumpDOM(t, filepath.Join(p.dir, "frame.html"), ""); !strings.Contains(dom, "heard "+m[1]) {
		t.Errorf("the frame did not hear %q:\n%s", m[1], dom)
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
	has(whole, "the page of the project", `class="level"`, `data-id="mvp"`, `class="gate-count">1 of 2<`, `class="twig is-done" href="#id=tools"`, `class="twig" href="#id=composer"`,
		`class="row module-row" href="#module=harness"`, `class="row module-row" href="#module=models"`, ">Milestones<")
	// the road of a module is not on the page of the project
	lacks(whole, "the page of the project", `data-id="sessions"`, "<p>This project has no checkpoint yet.</p>")
	features := dumpDOM(t, page, "panel=features")
	has(features, "the features of the project", `class="row module-row" href="#panel=features&amp;module=desktop"`)
	lacks(features, "the features of the project", `data-id="text-box"`, "<p>This project has no feature yet.</p>")
	inside := dumpDOM(t, page, "module=harness&id=tools")
	has(inside, "the page of a module", `class="level-at">The harness<`, `data-id="sessions"`, "awaited by", `class="kind">`+filepath.Base(p.dir)+` · <`)
	lacks(inside, "the page of a module", `data-id="composer"`, `class="row module-row"`)
	has(dumpDOM(t, page, "module=models"), "a module with no road", "<p>This module has no checkpoint yet.</p>")
}

// A doc that is also read on a code host carries a little HTML. The page draws the tags on its short list, and any other stays text.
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
	for _, w := range []string{`<div class="md-center">`, `<img class="figure" src="data:image/png;base64,`, `alt="The look" width="120">`, `<strong>Bold</strong> in the middle.`,
		`<sub>Built with <a class="ref" href="https://example.com/tool"`, `<kbd>j</kbd>`, `<br>A second line`, `<em>a picture that is not here</em>`, `<details><summary>More</summary><p>Hidden words.</p></details>`} {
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
	if strings.Contains(dom, "&lt;!-- a note for the writer") || strings.Contains(dom, "<title>pwned") || strings.Contains(dom, "<iframe") || strings.Contains(dom, "<div onclick") {
		t.Error("the page drew what it must not")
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

func longRoadWithArchivedProject(t *testing.T) *project {
	t.Helper()
	p := newProject(t)
	var batch strings.Builder
	for i := 1; i <= 20; i++ {
		fmt.Fprintf(&batch, "add checkpoint \"Done %d\" --id cp-%d --status verified\n", i, i)
	}
	batch.WriteString("add milestone \"Legacy 1.0\" --id legacy-gate --status archived\n")
	batch.WriteString("add checkpoint \"Current work\" --id cp-21 --status agreed\n")
	batch.WriteString("add task \"First part\" --id part-1 --status verified --proof TestOne\n")
	batch.WriteString("add task \"Second part\" --id part-2 --status building\n")
	batch.WriteString("link cp-21 delivers part-1\nlink cp-21 delivers part-2\n")
	for i := 22; i <= 24; i++ {
		fmt.Fprintf(&batch, "add checkpoint \"Ahead %d\" --id cp-%d --status agreed\n", i, i)
	}
	batch.WriteString("add milestone \"Next release\" --id next-gate --status agreed\n")
	p.pmoInOK(batch.String(), "batch")
	return p
}

func TestDashboardRoadmapLineScrollsAndSkipsArchived(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "dashboard DOM behavior does not depend on packed store")
	p := longRoadWithArchivedProject(t)
	p.pmoOK("dashboard")
	dom := dumpDOM(t, filepath.Join(p.dir, "pmo.html"), "")

	lineStart := strings.Index(dom, `<div class="line-wrap`)
	lineEnd := strings.Index(dom, `<div class="road">`)
	scriptStart := strings.Index(dom, `<script id="pmo-data"`)
	if lineStart < 0 || lineEnd <= lineStart || scriptStart <= lineEnd {
		t.Fatalf("could not locate .line-wrap / .road boundaries in DOM:\n%s", dom)
	}
	lineDOM, roadDOM := dom[lineStart:lineEnd], dom[lineEnd:scriptStart]
	if strings.Contains(lineDOM, `legacy-gate`) || strings.Contains(lineDOM, `Legacy 1.0`) || strings.Contains(lineDOM, `way-done`) {
		t.Errorf("top line still holds archived stop or split rail fill:\n%s", lineDOM)
	}
	for _, want := range []string{`class="node is-aim"`, `class="node-ring"`, `stroke="var(--verified)"`, `class="node-ring-rest"`, `<span class="node-num">21</span>`, `class="leg-name leg-count"`, `<span class="st-verified">1</span>/2`} {
		if !strings.Contains(lineDOM, want) {
			t.Errorf("top roadmap line lacks %q:\n%s", want, lineDOM)
		}
	}
	if !regexp.MustCompile(`<button type="button" class="line-cue is-left" aria-label="Show earlier stops">‹ \d+</button>`).MatchString(lineDOM) {
		t.Errorf("long roadmap line lacks visible left jump cue:\n%s", lineDOM)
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
