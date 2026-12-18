package e2e

import (
	"encoding/base64"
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

// dumpDOM runs the page in a headless browser, which shows no window, and returns the page as it stands once it has
// drawn.
func dumpDOM(t *testing.T, page, hash string) string {
	t.Helper()
	return dumpDOMWhen(t, page, hash, readyDrawn)
}

// dumpDOMWhen is dumpDOM for a page that has more to do than draw: ready is a JavaScript expression that holds when
// the page is done, such as the result that a script injected into it writes.
func dumpDOMWhen(t *testing.T, page, hash, ready string) string {
	t.Helper()
	skipIfPacked(t, "dashboard DOM behavior does not depend on packed store")
	return renderPage(t, page, hash, "1440,900", ready)
}

// runDashboardDOMSized runs the page in a window of the given width and height, such as "390,844" for a phone, once it
// has drawn and ready, if it is not empty, holds.
func runDashboardDOMSized(t *testing.T, page, hash, size, ready string) string {
	t.Helper()
	return renderPage(t, page, hash, size, "("+readyDrawn+") && ("+ready+")")
}

// ownLookFrame is the frame that fresh.js adds to the page to look at its own file: hidden, and of the same file.
var ownLookFrame = regexp.MustCompile(`<iframe hidden="" src="file://[^"]*\?look#stamp"></iframe>`)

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
	// The page's own hidden frame, in which it looks at its file when the window gets the focus, is its code and no tag of
	// the store, so it is taken out first: a focus event that comes late, as on a busy machine, puts it in the page.
	dom = ownLookFrame.ReplaceAllString(dom, "")
	if strings.Contains(dom, "<img") || strings.Contains(dom, "<iframe") || strings.Contains(dom, "<b onmouseover") || regexp.MustCompile(`<script>(document|fenced)`).MatchString(dom) {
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
	// the first commit brought the items in, and is no day of work on them; a later one is
	p.commitAt(day(1))
	p.pmoOK("set", "keep-the-context", "summary=all of it")
	p.commitAt(day(2))
	p.pmoOK("dashboard")
	page := filepath.Join(p.dir, "pmo.html")
	for hash, want := range map[string][]string{
		"":                          {`aria-label="MVP, not cleared yet"`, `!class="when"`},
		"panel=features":            {`<link rel="icon" href="data:image/png;base64,`},
		"panel=features&group=none": {`<time class="when" title="since the first commit, `, `<time class="when" title="changed `},
		"id=second-step":            {`aria-label="Status: implementation"`},
		"id=push-back":              {`<span class="proof">TestPushBack</span>`, `<dd class="fact-value">since the first commit, `, `!class="state-date"`, `!>Changed<`},
		"id=keep-the-context":       {`!class="when"`, `<dt class="fact-name">Changed</dt>`},
		"panel=decisions":           {`<div class="why-brief">a second level held features</div>`},
		"panel=designs":             {`data-id="open-comes-first"`},
		"panel=uiux":                {`<img class="cover-img" src="data:image/png;base64,iVBORw0KGgo="`},
		"panel=decisions&id=gone":   {"No item has the ID gone."},
	} {
		t.Run(hash, func(t *testing.T) {
			t.Parallel()
			dom := dumpDOM(t, page, hash)
			for _, w := range want {
				if absent, ok := strings.CutPrefix(w, "!"); ok == strings.Contains(dom, absent) {
					t.Errorf("#%s: %q should be present %v", hash, absent, !ok)
				}
			}
		})
	}
}

func dashboardB2Project(t *testing.T) *project {
	t.Helper()
	p := newProject(t)
	p.putStore("pmo 2\n")
	p.writeUIUXFiles("guide.md", "shots/home #1.html", "shots/settings.htm", "shots/notes.md")
	p.write("shots/a-prototype.png", "\x89PNG\r\n\x1a\nprototype")
	p.write("shots/b-built.png", "\x89PNG\r\n\x1a\nbuilt")
	p.write("shots/z-exploration.png", "\x89PNG\r\n\x1a\nexploration")
	p.pmoInOK(`
add module App --id app --path app
add module Tools --id tools --path tools
add story "Open preferences" --id prefs --in app --summary "Change a preference."
add feature "Saved preferences" --id saved --in app
add screen Home --id home --in app --class screen --tag entry
add screen Preferences --id settings --in app
add screen Welcome --id welcome --in app --tag entry
add screen "Overflow menu" --id menu --in home --class menu
add screen "Loading state" --id loading --in home --class state
add screen "Unreachable page" --id orphan --in app
add screen "Status bar" --id status-bar --in app --class part
add screen "Old settings" --id old --in app --status archived
add screen "Tools home" --id tools-home --in tools --class screen
link welcome leads-to home trigger=continue
link home leads-to settings trigger=open-preferences
link menu used-in home
link home used-in settings
link prefs covers settings step=b5
link prefs covers home step=a1
link prefs covers welcome
link prefs covers saved step=b1
attach home shots/b-built.png --role built
attach home "shots/home #1.html" shots/a-prototype.png --role prototype
attach home shots/z-exploration.png --role exploration
attach home shots/notes.md
attach settings shots/settings.htm
`, "batch")
	p.pmoOK("uiux", "--base", "guide.md", "--prototype-dir", "shots")
	p.pmoOK("dashboard")
	return p
}

func TestDashboardOptionB2(t *testing.T) {
	t.Parallel()
	p := dashboardB2Project(t)
	page := p.read("pmo.html")
	_, rest := splitPage(t, page)
	checkPageCode(t, rest)
	p.write("check-b2.html", strings.Replace(page, "</body>", b2DashboardChecks+"</body>", 1))
	dom := runDashboardDOMSized(t, filepath.Join(p.dir, "check-b2.html"), "panel=uiux&module=app", "1440,900", `!!document.getElementById("b2-result")`)
	mark := regexp.MustCompile(`<output id="b2-result">([^<]*)</output>`).FindStringSubmatch(dom)
	if len(mark) != 2 {
		t.Fatal("the browser did not finish the Option B2 checks")
	}
	if mark[1] != "passed" {
		t.Fatal(mark[1])
	}
	nested := filepath.Join(p.dir, "nested", "dash.html")
	p.pmoOK("dashboard", "--out", nested)
	if dom := dumpDOM(t, nested, "id=home"); !strings.Contains(dom, `href="../shots/home%20%231.html"`) || !strings.Contains(dom, `src="../shots/home%20%231.html"`) {
		t.Errorf("nested --out page missing relative prototype href/src:\n%s", dom)
	}
}

func TestDashboardFlatCoverAndHaltedStories(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.putStore("pmo 2\n")
	p.write("built.png", "\x89PNG\r\n\x1a\nbuilt")
	p.write("explore.png", "\x89PNG\r\n\x1a\nexplore")
	p.pmoInOK(`
add screen "Flat screen" --id flat
attach flat built.png --role built
attach flat explore.png --role exploration
add story "Active flow" --id s-active
add story "Blocked flow" --id s-halt --status halted
add story "Paused flow" --id s-hold --status on-hold
`, "batch")
	p.pmoOK("dashboard")
	page := filepath.Join(p.dir, "pmo.html")
	if dom := dumpDOM(t, page, "panel=features&view=stories"); !strings.Contains(dom, `<h2 class="head head-block st-halted">`) ||
		!strings.Contains(dom, `<span>1 halted</span>`) || !strings.Contains(dom, `<span>1 on hold</span>`) {
		t.Errorf("Stories view did not separate halted/on-hold blocks:\n%s", dom)
	}
	if !strings.Contains(p.read("pmo.html"), `"role":"built"`) {
		t.Error("expected role=built file in dashboard data")
	}
	// Flat grid mode (no stories) still prefers built over exploration.
	p2 := newProject(t)
	p2.putStore("pmo 2\n")
	p2.write("built.png", "\x89PNG\r\n\x1a\nbuilt")
	p2.write("z-explore.png", "\x89PNG\r\n\x1a\nexplore")
	p2.pmoInOK(`
add screen "Flat screen" --id flat
attach flat built.png --role built
attach flat z-explore.png --role exploration
`, "batch")
	p2.pmoOK("dashboard")
	dom := dumpDOM(t, filepath.Join(p2.dir, "pmo.html"), "panel=uiux")
	want := base64.StdEncoding.EncodeToString([]byte("\x89PNG\r\n\x1a\nbuilt"))
	if !strings.Contains(dom, want) {
		t.Errorf("flat screen grid did not prefer built cover (%s):\n%s", want, dom)
	}
}

const b2DashboardChecks = `<script>
(async () => {
  const one = (selector) => document.querySelector(selector);
  const all = (selector) => Array.from(document.querySelectorAll(selector));
  const check = (ok, message) => { if (!ok) throw new Error(message); };
  const eq = (actual, expected, name) => check(actual === expected, name + ": " + actual + " != " + expected);
  const click = async (selector) => {
    const node = one(selector);
    check(node, "missing " + selector);
    const changed = new Promise((resolve) => window.addEventListener("hashchange", resolve, { once: true }));
    node.click();
    await changed;
  };
  const filter = (name) => click('.b2-filter[data-filter="' + name + '"]');
  const cards = () => all(".b2-main .screen").map((a) => a.dataset.id).join(" ");
  const pins = (selector) => all(selector + " .b2-step-pin").map((pin) => pin.textContent).join(" ");
  const hash = (value) => new Promise((resolve) => {
    window.addEventListener("hashchange", resolve, { once: true });
    location.hash = value;
  });
  check(one(".b2-shell") && !one("#mid .contents"), "B2 takes the full list width");
  eq(getComputedStyle(one(".b2-shell")).gridTemplateColumns.split(" ")[0], "308px", "the rail is as wide as the contents of every panel");
  eq(all(".b2-rail h2").map((h) => h.textContent).join(", "), "Stories, Layers, Gaps, Design base", "rail sections");
  eq(one(".b2-base").textContent, "guide.md", "design base file");
  eq(one('.b2-filter[data-filter=""]').textContent, "All screens7", "all screens count");
  eq(one('.b2-filter[data-filter="layer:menu"]').textContent, "Menu1", "layer count includes nested screens");
  eq(one('.b2-filter[data-filter="gap:orphan"]').textContent, "Orphan screens1", "orphan count");
  check(one(".b2-away") && !one('.b2-main [data-id="menu"]'), "away block and folded children");
  check(atob(one('[data-id="home"] .cover-img').src.split(",")[1]).endsWith("built"), "built image is the cover");
  check(!one('[data-id="home"] .cover-frame'), "built image takes precedence over HTML cover");
  const settingsCover = one('[data-id="settings"] .cover-frame');
  check(settingsCover, "HTML cover iframe");
  eq(settingsCover.getAttribute("src"), "shots/settings.htm", "HTML cover src");
  eq(settingsCover.getAttribute("loading"), "lazy", "HTML cover lazy");
  eq(settingsCover.getAttribute("tabindex"), "-1", "HTML cover unfocusable");
  eq(one('[data-id="home"]').closest(".b2-card").querySelector(".b2-meta").textContent, "Entry+2", "unified meta row");
  const children = one(".b2-child-toggle");
  eq(children.textContent, "+2", "child count");
  children.click();
  eq(children.getAttribute("aria-expanded"), "true", "children expand");
  eq(all(".b2-children .screen").map((a) => a.dataset.id).join(" "), "menu loading", "nested mini-cards");
  children.click();
  eq(children.getAttribute("aria-expanded"), "false", "children collapse");
  await filter("story:prefs");
  eq(cards(), "home settings welcome", "story step order");
  eq(pins(".b2-main"), "1 2 3", "story step pins");
  await click(".b2-story a");
  eq(pins(".story-strip"), "1 2 3", "inspector step pins");
  eq(all(".story-strip a").map((a) => a.dataset.peek).join(" "), "home settings welcome", "inspector step order");
  await filter("story:prefs");
  eq(one('.b2-filter[data-filter=""]').getAttribute("aria-pressed"), "true", "story deselection");
  await filter("layer:menu");
  eq(cards(), "menu", "layer filter");
  await filter("gap:orphan");
  eq(cards(), "orphan", "entry screens and children are exempt from orphan gaps");
  await filter("gap:no-files");
  check(cards().includes("orphan") && !cards().includes("home"), "missing visuals filter");
  await filter("");
  await click('.b2-main [data-id="home"]');
  eq(getComputedStyle(one(".b2-rail")).display, "none", "rail hidden when inspector open");
  eq(all(".nav-column h2").map((h) => h.textContent).join(", "), "Upstream, Context, Downstream", "navigation columns");
  const navCols = all(".nav-column");
  eq(Array.from(navCols[0].querySelectorAll("a")).map((a) => a.dataset.relation).join(" "), "reached-from", "upstream links");
  eq(Array.from(navCols[1].querySelectorAll("a")).map((a) => a.dataset.relation).join(" "), "child child used-in uses", "context links");
  eq(Array.from(navCols[2].querySelectorAll("a")).map((a) => a.dataset.relation).join(" "), "leads-to", "downstream links");
  check(!navCols[0].querySelector(".nav-relation") && !navCols[2].querySelector(".nav-relation"), "no redundant upstream/downstream labels");
  eq(all(".nav-strip .edge-trigger").map((e) => e.textContent).join(" "), "continue open-preferences", "navigation triggers");
  check(!one("#side .ties").textContent.includes("a1"), "a step is a sort key and is not printed");
  eq(all(".role-slot h3").map((h) => h.textContent).join(", "), "Built, Prototype, Exploration, Other", "file roles");
  const protoFrame = one(".proto-frame"), protoStage = one(".proto-stage"), protoIframe = one(".proto-iframe"), scaleBtn = one(".proto-scale"), zoomInBtn = one(".proto-zoom-in"), zoomOutBtn = one(".proto-zoom-out"), expandBtn = one(".proto-expand"), backdrop = one(".proto-backdrop"), openProto = one(".proto-open");
  check(protoFrame && protoStage && protoIframe && scaleBtn && zoomInBtn && zoomOutBtn && expandBtn && backdrop && openProto, "embedded prototype preview controls");
  eq(protoIframe.getAttribute("src"), "shots/home%20%231.html", "embedded prototype src");
  check(protoStage.classList.contains("is-scaled") && scaleBtn.getAttribute("aria-pressed") === "true" && scaleBtn.textContent === "Fit", "prototype preview defaults to fit");
  scaleBtn.click();
  check(!protoStage.classList.contains("is-scaled") && scaleBtn.getAttribute("aria-pressed") === "false" && scaleBtn.textContent === "100%", "prototype preview toggles to 100%");
  zoomInBtn.click();
  check(protoStage.classList.contains("is-scaled") && protoStage.style.getPropertyValue("--proto-zoom") === "1.25" && scaleBtn.textContent === "125%", "prototype zoom in to 125%");
  zoomOutBtn.click();
  check(!protoStage.classList.contains("is-scaled") && scaleBtn.textContent === "100%", "prototype zoom out to 100%");
  expandBtn.click();
  check(protoFrame.classList.contains("is-expanded") && !backdrop.hidden && expandBtn.getAttribute("aria-expanded") === "true" && expandBtn.textContent === "Shrink", "prototype enlarges in overlay");
  document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true, cancelable: true }));
  check(!protoFrame.classList.contains("is-expanded") && backdrop.hidden && expandBtn.getAttribute("aria-expanded") === "false" && expandBtn.textContent === "Enlarge" && one("#app").hasAttribute("data-open"), "Escape shrinks prototype before closing inspector");
  expandBtn.click();
  check(protoFrame.classList.contains("is-expanded") && !backdrop.hidden, "prototype re-enlarges");
  backdrop.click();
  check(!protoFrame.classList.contains("is-expanded") && backdrop.hidden, "backdrop click shrinks prototype");
  eq(openProto.getAttribute("href"), "shots/home%20%231.html", "local prototype path");
  eq(openProto.getAttribute("target"), "_blank", "prototype opens in a new tab");
  eq(openProto.getAttribute("rel"), "noopener", "safe prototype opener");
  await click('.b2-main [data-id="welcome"]');
  eq(all(".nav-column h2").map((h) => h.textContent).join(", "), "Downstream", "empty nav columns omitted");
  await click('.b2-main [data-id="status-bar"]');
  check(!one(".nav-strip"), "nav strip omitted when screen has no links");
  await hash("panel=features&view=stories&module=app");
  check(one('.bar-view[aria-label="Stories"][aria-current]'), "stories toggle");
  check(one('.story-row [data-id="prefs"] .row-note').textContent === "Change a preference.", "story summary");
  eq(all(".story-targets a").map((a) => a.dataset.peek).join(" "), "home settings welcome saved", "covered screens in the order of the steps, then the feature");
  eq(all(".story-kind").map((e) => e.textContent).join(" "), "screens features", "each kind is said once");
  await hash("panel=uiux&module=tools");
  check(!one('[data-filter="gap:orphan"]') && !one(".b2-story"), "orphan detection stays in its module");
  return "passed";
})().catch((err) => err.message).then((result) => {
  const report = document.createElement("output");
  report.id = "b2-result";
  report.textContent = result;
  document.body.appendChild(report);
});
</script>`

// wholeChecks visits four panels, and lists with an item opened beside them. It names every title, summary, measure or
// name in the contents that is cut, every summary that is not under its title, and every title that what an item blocks
// leaves less than half of its row. It also names every mark that is not level with the first line of its name, and every
// name that touches the edge of its row, since names of one line and of three stand in one list.
const wholeChecks = `<script>
(async () => {
  const hash = (value) => new Promise((resolve) => {
    window.addEventListener("hashchange", () => setTimeout(resolve, 0), { once: true });
    location.hash = value;
  });
  const cut = [];
  for (const panel of ["roadmap", "issues", "goals", "features", "id=gate", "id=cp", "panel=issues&id=held", "panel=goals&id=ev"]) {
    await hash(panel.includes("=") ? panel : "panel=" + panel);
    document.querySelectorAll(".row-title, .row-note, .toc-name, .goal-name, .row-rel").forEach((el) => {
      if (el.offsetParent && el.scrollWidth > el.clientWidth + 1) { cut.push(panel + ": " + el.textContent); }
    });
    document.querySelectorAll(".row-rel").forEach((el) => {
      const row = el.closest(".row"), text = row.querySelector(".row-text");
      if (el.offsetParent && (!text || text.clientWidth < row.clientWidth / 2)) { cut.push(panel + " squeezed by what it blocks: " + row.textContent); }
    });
    document.querySelectorAll(".row-note").forEach((el) => {
      const title = el.parentElement.querySelector(".row-title");
      if (el.offsetParent && (!title || el.getBoundingClientRect().top < title.getBoundingClientRect().bottom - 1)) { cut.push(panel + " beside its title: " + el.textContent); }
    });
    document.querySelectorAll(".row, .twig, .tie, .toc").forEach((row) => {
      const title = row.querySelector(".row-title, .tie-title, .toc-name"), words = document.createRange();
      if (!row.offsetParent || !title) { return; }
      words.selectNodeContents(title);
      const middle = (box) => (box.top + box.bottom) / 2, lines = words.getClientRects(), line = middle(lines[0]), room = row.getBoundingClientRect();
      row.querySelectorAll(":scope > :is(.icon, .ring, .twig-node), :scope > .slot > svg").forEach((mark) => {
        const off = middle(mark.getBoundingClientRect()) - line;
        if (Math.abs(off) > 2) { cut.push(panel + " mark " + off.toFixed(1) + " px off the first line: " + row.textContent); }
      });
      if (lines[0].top - room.top < 2 || room.bottom - lines[lines.length - 1].bottom < 2) { cut.push(panel + " no room round the title: " + row.textContent); }
    });
  }
  return cut.length ? "cut " + cut.join(" | ") : "passed";
})().catch((error) => "failed " + error.message).then((said) => {
  const out = document.createElement("output");
  out.id = "whole-result";
  out.textContent = said;
  document.body.appendChild(out);
});
</script>`

// A title is never cut, and a summary stands whole under its title, on a phone and on a wide screen.
func TestDashboardKeepsEveryTitleAndSummaryWhole(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "dashboard DOM behavior does not depend on packed store")
	p := newProject(t)
	p.pmoInOK(`
add checkpoint "A checkpoint whose title runs well past the width of a phone screen" --id cp --priority P1 --summary "a summary that is long enough to be cut on one line beside its title, as it was before the owner chose to put it under the title"
add issue "An issue whose title runs well past the width of a phone screen as well" --id iss --class todo --priority P1 --summary "an issue summary that is long enough to be cut on one line beside its title, as it was before, on every panel"
plan iss --in cp
add issue "Another issue whose title runs well past the width of a phone screen, and which the first one holds back" --id held --class todo
link iss blocks held
add milestone "A milestone whose title runs well past the width of the list beside an opened item" --id gate
link gate waits-for cp
plan held --in cp
add objective "An objective whose title runs well past the width of a phone screen" --id obj
add taskset "A taskset whose title runs well past the width of its column" --id set
add eval "An eval whose title runs well past the width of a phone screen too" --id ev --in obj --class benchmark --value "a measured value that is long enough to push the title aside" --target "a target that is as long as the people who set it wanted it to be, which is rarely short"
link set serves ev
link cp must-pass ev
add feature "A feature whose title runs well past the width of a phone screen" --id feat --priority P1 --summary "a feature summary that is long enough to be cut on one line beside its title, as it was before the owner chose"
`, "batch")
	p.pmoOK("dashboard")
	page := p.read("pmo.html")
	p.write("check-whole.html", strings.Replace(page, "</body>", wholeChecks+"</body>", 1))
	for _, size := range []string{"390,844", "1440,900"} {
		dom := runDashboardDOMSized(t, filepath.Join(p.dir, "check-whole.html"), "", size, `!!document.getElementById("whole-result")`)
		mark := regexp.MustCompile(`<output id="whole-result">([^<]*)</output>`).FindStringSubmatch(dom)
		if len(mark) != 2 {
			t.Fatalf("at %s the browser did not finish the checks", size)
		}
		if mark[1] != "passed" {
			t.Errorf("at %s: %s", size, mark[1])
		}
	}
}

// opensInPlace opens a checkpoint that a milestone far below waits for too, and says where the list then stands.
const opensInPlace = `<script>
setTimeout(() => {
  const rows = Array.from(document.querySelectorAll('#mid [data-id="cp"]')).filter((a) => a.offsetParent);
  const seen = rows.filter((a) => { const box = a.getBoundingClientRect(); return box.top >= 0 && box.bottom <= innerHeight; });
  const out = document.createElement("output");
  out.id = "place-result";
  out.textContent = seen.map((a) => (a.matches(".twig") ? "under the milestone" : "on the road")).join(", ") + "; " + document.querySelectorAll("#mid .twig").length + " twigs";
  document.body.appendChild(out);
}, 0);
</script>`

// A checkpoint that is opened stays at its own place on the road, over its open work. It neither moves the list to its copy
// under a milestone nor unfolds the milestones that wait for it.
func TestDashboardOpensACheckpointAtItsPlaceOnTheRoad(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "dashboard DOM behavior does not depend on packed store")
	p := newProject(t)
	plan := "add checkpoint \"First step\" --id first\nadd milestone \"Soon\" --id soon\nlink soon waits-for first\nadd checkpoint \"Second step\" --id cp\n"
	for i := range 40 {
		plan += fmt.Sprintf("add issue \"Trouble %d\" --id trouble-%d --class todo\nplan trouble-%d --in cp\n", i, i, i)
	}
	p.pmoInOK(plan+"add milestone \"Later\" --id later\nlink later waits-for cp\n", "batch")
	p.pmoOK("dashboard")
	p.write("check-place.html", strings.Replace(p.read("pmo.html"), "</body>", opensInPlace+"</body>", 1))
	dom := runDashboardDOMSized(t, filepath.Join(p.dir, "check-place.html"), "id=cp", "1440,900", `!!document.getElementById("place-result")`)
	if want := `<output id="place-result">on the road; 1 twigs</output>`; !strings.Contains(dom, want) {
		t.Errorf("want %s, got %v", want, regexp.MustCompile(`<output id="place-result">[^<]*`).FindString(dom))
	}
}

// What a list would repeat on every row stands once: the features outside every group have one line in the contents, a
// wait names its module only where there are modules, and what a checkpoint lacks is no row of the release that ships it.
func TestDashboardSaysWhatRepeatsOnce(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "dashboard DOM behavior does not depend on packed store")
	p := newProject(t)
	p.pmoInOK(`
add feature "Drawing" --id drawing --status verified --proof run
add feature "Edges" --id edges --in drawing --status verified --proof run
add feature "Alone and done" --id alone --status verified --proof run
add feature "Alone as well" --id alone-too --status verified --proof run
add feature "Alone and open" --id open-one
add checkpoint "First step" --id first
add checkpoint "Second step" --id second
link second waits-for first
add issue "One trouble" --id one --class todo
add issue "Two troubles" --id two --class todo
plan one two --in first
add release "Edition" --id edition
link edition ships first
`, "batch")
	p.pmoOK("dashboard")
	page := filepath.Join(p.dir, "pmo.html")

	features := dumpDOM(t, page, "panel=features")
	var names []string
	for _, m := range regexp.MustCompile(`<span class="toc-name">([^<]*)</span>`).FindAllStringSubmatch(features, -1) {
		names = append(names, m[1])
	}
	if got := strings.Join(names, ", "); got != "Drawing, No group" {
		t.Errorf("the contents of the features name %q", got)
	}
	if open, group := strings.Index(features, "Alone and open</span>"), strings.Index(features, ">Drawing</a>"); open < 0 || open > group {
		t.Errorf("an open feature outside every group stands at %d, after the first group at %d", open, group)
	}

	_, waits, _ := strings.Cut(dumpDOM(t, page, "id=second"), `class="ties-name">waits for`)
	waits, _, _ = strings.Cut(waits, "</dd>")
	if !strings.Contains(waits, "First step") || strings.Contains(waits, filepath.Base(p.dir)) || strings.Contains(waits, "checkpoint: ") {
		t.Errorf("the waits of a project with no modules name the project, or say the kind of a stop: %s", waits)
	}

	// what a checkpoint lacks is said where it is opened, and the release that waits for it names the checkpoint alone
	if rows := paneGroups(t, p, "edition"); !strings.Contains(rows, "waits for: 1 First step Needs agreement\n") || strings.Contains(rows, "trouble") {
		t.Errorf("the pane of a release lists what its checkpoints lack: %s", rows)
	}
}

// oneGrid reads where things stand on every panel. A column is 28 px: a symbol and the room after it.
const oneGrid = `<script>
(async () => {
  const hash = (value) => new Promise((resolve) => {
    window.addEventListener("hashchange", () => setTimeout(resolve, 0), { once: true });
    location.hash = value;
  });
  const COLUMN = 28, off = [], first = {};
  const all = (query) => Array.from(document.querySelectorAll(query)).filter((el) => el.getClientRects().length);
  const words = (el) => { const range = document.createRange(); range.selectNodeContents(el); return range.getClientRects()[0]; };
  const near = (a, b) => Math.abs(a - b) <= 1;
  // The drawing of the road opens with the stops of its highest row.
  const highest = (stops) => stops.toSorted((a, b) => a.getBoundingClientRect().top - b.getBoundingClientRect().top)[0];
  const same = (what, where, x) => {
    if (!(what in first)) { first[what] = x; }
    if (!near(first[what], x)) { off.push(where + ": " + what + " at " + x.toFixed(1) + ", and at " + first[what].toFixed(1) + " before"); }
  };
  const onColumn = (where, el, x, from) => {
    const step = (x - from) / COLUMN;
    if (Math.abs(step - Math.round(step)) * COLUMN > 1) { off.push(where + ": " + (x - from).toFixed(1) + " px from the edge: " + el.textContent.slice(0, 40)); }
  };
  for (const panel of ["roadmap", "goals", "features", "tasks", "issues", "decisions", "designs", "uiux", "docs"]) {
    await hash("panel=" + panel);
    all(".tab").forEach((tab) => same("the tab " + tab.textContent, panel, words(tab).left));
    const list = document.querySelector(".with-contents > .body, .b2-main, #side .paper"), edge = list.getBoundingClientRect().left;
    same("the list", panel, edge);
    all(".contents .toc-name, .folder-name, .folder > .toc:not(:has(.toc-num)) > .toc-name, .b2-filter-name").forEach((name) => onColumn(panel + " contents", name, words(name).left, 32));
    all(".contents .ties-count, .folder-name .ties-count, .b2-count").forEach((count) => same("the end of a count", panel, words(count).right));
    const top = all(".contents-label, .folder-name, .b2-filter-name")[0], opens = highest(all(".graph-stop")) || all(".line .run, .meter-bar, .tab-view, .why-head, .b2-main .b2-label, #side .d-top")[0];
    const middle = (box) => (box.top + box.bottom) / 2, gap = middle(opens.getBoundingClientRect()) - middle(top.getBoundingClientRect());
    if (Math.abs(gap - (opens.matches(".tab-view") ? 3.5 : 0)) > 1) { off.push(panel + ": opens " + gap.toFixed(1) + " px off the contents"); }
    all(".row, .tie").forEach((row) => {
      const lead = row.querySelector(":scope > :is(.icon, .ring, .twig-node)");
      if (!lead) { return; }
      for (const slot of row.querySelectorAll(":scope > .slot")) {
        if (slot.getClientRects().length && slot.getBoundingClientRect().left < lead.getBoundingClientRect().right) {
          off.push(panel + ": label before status in " + row.textContent);
        }
      }
    });
    if (panel === "roadmap") {
      all(".block.is-work").forEach((box) => {
        for (const name of ["prio", "type"]) {
          const slots = Array.from(box.querySelectorAll(".slot-" + name));
          if (slots.some((s) => s.offsetWidth) && !slots.some((s) => s.querySelector("svg"))) {
            off.push("unused " + name + " column in " + box.textContent);
          }
        }
      });
      all(".stop > .row.is-parent .row-title").forEach((title) => same("the name of a stop", panel, words(title).left));
      all(".stop > .row.is-parent .gate-count").forEach((count) => same("the count of a stop", panel, words(count).right));
      all(".stop > .row.is-parent .row-meta > .type").forEach((note) => same("the note of a stop", panel, note.getBoundingClientRect().left));
    } else {
      all("#mid .body .head > span:not(.twig-node, .icon), #mid .row .row-title, #mid .why-tie > span").forEach((name) => onColumn(panel, name, words(name).left, edge));
    }
  }
  return off.length ? "off " + off.join(" | ") : "passed";
})().catch((error) => "failed " + error.stack).then((said) => {
  const out = document.createElement("output");
  out.id = "grid-result";
  out.textContent = said;
  document.body.appendChild(out);
});
</script>`

// gridItems gives every panel a list with rows of each shape: with and without a label, a summary, a count and a note.
const gridItems = `
add feature "Drawing" --id drawing
add feature "Edges" --id edges --in drawing --class must-have --priority P1
add feature "Corners" --id corners --in edges --status verified --proof run
add feature "Alone" --id alone --status verified --proof run
add checkpoint "Reached" --id reached --status verified --proof run
add milestone "Cleared" --id cleared --summary "what was shown"
add checkpoint "First step" --id first --priority P1 --note "read this"
add checkpoint "Second step with a name that is long enough to be read" --id second
add milestone "Soon" --id soon --priority P2
link cleared waits-for reached
link soon waits-for first
link soon waits-for second
add issue "One trouble" --id one --class todo --priority P2
add bug "Two troubles" --id two
add issue "Three troubles" --id three --class discussion --status verified --proof run
plan edges one two three --in first
plan corners --in reached
add task "Run it" --id run-it
plan run-it --in second
add objective "It is quick" --id quick
add eval "A page opens at once" --id opens --in quick --class benchmark --target "100 ms"
add eval "A person says so" --id says --in quick --class verdict
add taskset "Ten pages" --id ten
link ten serves opens
add decision "One file" --id one-file --summary "it can be sent"
link one-file shapes edges
add design "Quiet ink" --id ink --summary "colour means something"
link one-file shapes ink
add screen "The page" --id page
add story "Read a page" --id read
link read covers page
add doc "Guide" --id guide --path GUIDE.md
add section "Start" --id start --in guide
`

// Every panel stands on one grid: its list starts at one place, its names start on a column, what ends a row ends in one
// line, and nothing moves sideways when another panel is picked.
func TestDashboardStandsOnOneGrid(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "dashboard DOM behavior does not depend on packed store")
	p := newProject(t)
	p.pmoInOK(gridItems, "batch")
	p.pmoOK("dashboard")
	p.write("check-grid.html", strings.Replace(p.read("pmo.html"), "</body>", oneGrid+"</body>", 1))
	for _, size := range []string{"1440,900", "1200,800"} {
		dom := runDashboardDOMSized(t, filepath.Join(p.dir, "check-grid.html"), "panel=goals&view=tasksets", size, `!!document.getElementById("grid-result")`)
		mark := regexp.MustCompile(`<output id="grid-result">([^<]*)</output>`).FindStringSubmatch(dom)
		if len(mark) != 2 {
			t.Fatalf("at %s the browser did not finish the checks", size)
		}
		if mark[1] != "passed" {
			t.Errorf("at %s: %s", size, mark[1])
		}
	}
}

// On a phone the matrix scrolls by itself, and the page stays as wide as the screen.
func TestDashboardMatrixScrollsByItself(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "dashboard DOM behavior does not depend on packed store")
	p := newProject(t)
	p.pmoOK("add", "feature", "Weighed", "effort=M")
	p.pmoOK("dashboard")
	p.write("check-wide.html", strings.Replace(p.read("pmo.html"), "</body>", `<script>
setTimeout(() => {
  const out = document.createElement("output"), root = document.documentElement;
  out.id = "wide-result";
  out.textContent = !document.querySelector(".matrix") ? "no matrix" : root.scrollWidth > root.clientWidth ? "the page is " + root.scrollWidth + " px wide" : "passed";
  document.body.appendChild(out);
}, 50);
</script></body>`, 1))
	dom := runDashboardDOMSized(t, filepath.Join(p.dir, "check-wide.html"), "panel=features&view=matrix", "390,844", `!!document.getElementById("wide-result")`)
	if mark := regexp.MustCompile(`<output id="wide-result">([^<]*)</output>`).FindStringSubmatch(dom); len(mark) != 2 || mark[1] != "passed" {
		t.Errorf("the matrix on a phone: %v", mark)
	}
}

// onceInPane reads the pane of an opened checkpoint: what it says, in which order, and where its names stand.
const onceInPane = `<script>
setTimeout(() => {
  const off = [], side = document.getElementById("side"), all = (query) => Array.from(side.querySelectorAll(query));
  const check = (good, what) => { if (!good) { off.push(what); } };
  const before = (a, b) => Boolean(a && b && a.compareDocumentPosition(b) & Node.DOCUMENT_POSITION_FOLLOWING);
  const left = (el) => (el ? el.getBoundingClientRect().left : NaN), tie = (id) => side.querySelector('.tie[data-peek="' + id + '"]');
  const title = side.querySelector(".d-title").textContent;
  check(side.textContent.split(title).length === 2, "the title is said " + (side.textContent.split(title).length - 1) + " times");
  const ids = all("a[data-peek]").map((a) => a.dataset.peek), twice = ids.filter((id, i) => ids.indexOf(id) !== i);
  check(!twice.length, "named twice: " + twice.join(", "));
  const text = side.querySelector(".prose");
  ["holds-it", "soon", "later", "not-yet", "reads-well", "opens"].forEach((id) => check(before(tie(id), text), id + " stands after the text"));
  ["finished", "before-it", "after-it", "builds"].forEach((id) => check(before(text, tie(id)), id + " stands before the text"));
  check(before(tie("holds-it"), tie("soon")) && before(tie("soon"), tie("later")) && before(tie("later"), tie("not-yet")), "what is left is not in order: what blocks it, the soonest, then what it waits for");
  check(before(text, side.querySelector(".note-fact")), "the note stands before the text");
  const names = all(".fact:not(.in-lines)").map((f) => f.querySelector(".fact-name").textContent).join(", ");
  check(names === "Status, Verified, Priority, Tags", "the facts are " + names);
  const column = left(all(".fact")[1]);
  all(".ties-items").forEach((dd) => check(Math.abs(left(dd) - column) <= 1, "a list starts " + (left(dd) - column) + " px from the second fact"));
  const starts = new Set(all(".ties-owed .tie-title").map((el) => Math.round(left(el))));
  check(starts.size === 1, "the names of what is left start at " + Array.from(starts).join(", "));
  const ruled = all("*").filter((el) => {
    const look = getComputedStyle(el);
    return el.offsetWidth > side.offsetWidth / 2 && ["Top", "Bottom"].some((at) => parseFloat(look["border" + at + "Width"]) > 0);
  });
  check(!ruled.length, ruled.length + " lines run across the pane");
  const out = document.createElement("output");
  out.id = "pane-result";
  out.textContent = off.length ? off.join(" | ") : "passed";
  document.body.appendChild(out);
}, 50);
</script>`

// An opened checkpoint says each thing once. What is left of it comes before its text, what it waits for among it, and
// what is behind it after. Room parts the groups, and no line does.
func TestDashboardOpensACheckpointWithWhatIsLeftFirst(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "dashboard DOM behavior does not depend on packed store")
	p := newProject(t)
	p.pmoInOK(`
add checkpoint "Before it" --id before-it --status verified --proof run
add checkpoint "The middle step" --id middle --priority P1 --tag work --note "read this first"
add checkpoint "After it" --id after-it
add checkpoint "Not there yet" --id not-yet
link middle waits-for before-it
link middle waits-for not-yet
link after-it waits-for middle
add bug "It stops all" --id holds-it
link holds-it blocks middle
add issue "Can wait" --id later --priority P3
add issue "Comes first" --id soon --priority P1
add issue "Is finished" --id finished --status verified --proof run
plan later soon finished --in middle
add eval "It reads well" --id reads-well --class verdict
add eval "It builds" --id builds --class constraint --value yes --result met --proof run
add taskset "Opened by hand" --id opens
link middle must-pass reads-well
link middle must-pass builds
link middle must-pass opens
`, "batch")
	p.pmoInOK("What it is for.", "set", "middle", "--body", "-")
	p.pmoOK("dashboard")
	p.write("check-pane.html", strings.Replace(p.read("pmo.html"), "</body>", onceInPane+"</body>", 1))
	for _, size := range []string{"1440,900", "1200,800"} {
		dom := runDashboardDOMSized(t, filepath.Join(p.dir, "check-pane.html"), "id=middle", size, `!!document.getElementById("pane-result")`)
		mark := regexp.MustCompile(`<output id="pane-result">([^<]*)</output>`).FindStringSubmatch(dom)
		if len(mark) != 2 || mark[1] != "passed" {
			t.Errorf("at %s: %v", size, mark)
		}
	}
}
