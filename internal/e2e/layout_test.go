package e2e

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// layoutChecks goes through the views of the page at its own size and says what stands wrong on them: a page or a pane
// that is wider than its window, a text over another, and a name pressed into a column of letters.
const layoutChecks = `<script>
(async () => {
  const bad = [], name = (e) => e.tagName.toLowerCase() + "." + String(e.className).trim().split(/\s+/).join(".");
  const views = ["panel=roadmap", "panel=roadmap&view=sequence", "panel=roadmap&module=app", "panel=features&module=app", "panel=features&view=stories&module=app", "panel=issues&view=board&module=app",
    "panel=goals", "panel=uiux&module=app", "panel=decisions", "panel=docs", "panel=roadmap&id=rel", "panel=roadmap&module=app&id=find", "panel=goals&id=speed", "panel=features&view=stories&module=app&id=tour", "panel=uiux&module=app&id=note"];
  const stuck = (e) => { for (; e; e = e.parentElement) { if (/sticky|fixed/.test(getComputedStyle(e).position)) { return e.className; } } return ""; };
  // What a box that scrolls leaves in sight of a piece of text.
  const inside = (e, r) => {
    const at = { left: r.left, right: r.right, top: r.top, bottom: r.bottom };
    for (; e; e = e.parentElement) {
      if (getComputedStyle(e).overflowX !== "visible") { const box = e.getBoundingClientRect(); at.left = Math.max(at.left, box.left); at.right = Math.min(at.right, box.right); }
    }
    return at;
  };
  const look = (view) => {
    const root = document.documentElement, pane = document.querySelector(".detail");
    if (root.scrollWidth > innerWidth + 1) { bad.push(view + ": the page is " + root.scrollWidth + " wide"); }
    if (pane.offsetParent !== null && pane.scrollWidth > pane.clientWidth + 1) { bad.push(view + ": the pane is " + pane.scrollWidth + " wide in " + pane.clientWidth); }
    const nav = document.querySelector(".top-nav"), now = nav.querySelector("[aria-current]");
    if (now && nav.clientWidth && (now.getBoundingClientRect().left < nav.getBoundingClientRect().left - 1 || now.getBoundingClientRect().right > nav.getBoundingClientRect().right + 1)) { bad.push(view + ": the name of the open panel is out of sight"); }
    // The search gives up its room before a name of the bar loses any.
    if (innerWidth > 900 && nav.scrollWidth > nav.clientWidth + 1 && document.querySelector(".search").offsetWidth > 121) { bad.push(view + ": the bar cuts the names of the panels beside a wide search"); }
    const lines = [], walk = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
    while (walk.nextNode()) {
      const n = walk.currentNode, e = n.parentElement;
      if (!n.data.trim() || e.closest("script, style, svg, output") || !e.checkVisibility()) { continue; }
      const range = document.createRange();
      range.selectNodeContents(n);
      const rects = Array.from(range.getClientRects()).map((r) => inside(e, r)).filter((r) => r.right - r.left > 1), place = stuck(e);
      rects.forEach((r) => lines.push({ e, r, place }));
      const width = Math.max(...rects.map((r) => r.right)) - Math.min(...rects.map((r) => r.left)), rows = new Set(rects.map((r) => Math.round(r.top))).size;
      if (rows >= 5 && width < 70) { bad.push(view + ": " + name(e) + " takes " + rows + " lines of " + Math.round(width) + ": " + n.data.slice(0, 40)); }
    }
    lines.sort((a, b) => a.r.top - b.r.top);
    lines.forEach((a, i) => {
      for (let j = i + 1; j < lines.length && lines[j].r.top < a.r.bottom - 4; j++) {
        const b = lines[j], over = Math.min(a.r.right, b.r.right) - Math.max(a.r.left, b.r.left);
        if (a.e !== b.e && a.place === b.place && !a.e.contains(b.e) && !b.e.contains(a.e) && over > 2) { bad.push(view + ": " + name(a.e) + " «" + a.e.textContent.slice(0, 40) + "» stands over «" + b.e.textContent.slice(0, 40) + "»"); }
      }
    });
  };
  for (const view of views) {
    location.hash = view;
    await new Promise((done) => setTimeout(done, 0));
    await new Promise((done) => setTimeout(done, 0));
    look(view);
  }
  const out = document.createElement("output");
  out.id = "layout-result";
  out.textContent = bad.length ? bad.slice(0, 12).join("\n") : "passed";
  document.body.appendChild(out);
})();
</script>`

// longNames is a project with modules whose names are as long as people make them, with a wait, a story, a check and a doc.
const longNames = `
add module "Writing app for phones, tablets and the large screen in the hall" --id app --path docs/app
add module "Sync" --id sync --path docs/sync
add objective "Nobody loses a note, whatever happens to the device it was written on" --id safe
add checkpoint "Notes can be written with headings, pictures and a checklist" --id write --in app --status verified --proof "Trial"
add checkpoint "Notes can be found by any word that stands in them or in a picture" --id find --in app --status building --priority P1 --summary "a summary that runs past the width of a phone, so that it has to break"
add checkpoint "Notes reach every device that the person has signed in to" --id reach --in sync --status verified --proof "Trial"
add checkpoint "A second person can try the whole application without any help" --id try --status agreed --priority P1
add feature "Search inside pictures of receipts and of handwriting" --id receipts --in app --status building --priority P1 --class must-have --effort M
add issue "Search is slow in a long note on an old telephone" --id slow --in app --status agreed --priority P0 --class todo
add eval "A key answers within 50 ms" --id speed --in safe --target "50 ms" --value "120 ms" --result missed --proof "TestThatAKeyIsAnsweredWithinFiftyMillisecondsInANoteOfFourThousandWordsOnAnOldTelephone"
add screen "The list of the notes" --id home --in app --status agreed
add screen "One note with everything that belongs to it" --id note --in app --status agreed
add screen "A note that is still on its way to the other devices" --id sending --in note --status idea
add story "A person finds the receipt that they photographed last year" --id tour --in app --status agreed
add decision "The server decides which change is the newer one" --id newer
add release "April edition" --id rel
link find delivers receipts
link find delivers slow
link find waits-for write
link try waits-for find
link try waits-for reach
link rel waits-for try
link rel waits-for write
link rel waits-for reach
link rel must-pass speed
link tour covers home
link tour covers note
link tour covers receipts
link home leads-to note
`

// runChecks puts a script of checks into the page, opens it, and returns what the script left in the output of that ID.
func runChecks(t *testing.T, p *project, checks, id, size string) string {
	t.Helper()
	file := "check-" + id + ".html"
	p.write(file, strings.Replace(p.read("pmo.html"), "</body>", checks+"</body>", 1))
	dom := runDashboardDOMSized(t, filepath.Join(p.dir, file), "", size, `!!document.getElementById("`+id+`")`)
	mark := regexp.MustCompile(`<output id="` + id + `">([^<]*)</output>`).FindStringSubmatch(dom)
	if len(mark) != 2 {
		t.Fatalf("at %s the browser did not finish the checks", size)
	}
	return mark[1]
}

// A long name takes another line. It neither covers what stands beside it nor makes the page wider than its window, on a
// desk, on a small laptop and on a phone.
func TestNoTextOfTheDashboardCoversAnotherOrWidensThePage(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "dashboard DOM behavior does not depend on packed store")
	p := newProject(t)
	p.pmoInOK(longNames, "batch")
	p.pmoOK("dashboard")
	for _, size := range []string{"390,844", "1024,900", "1440,900"} {
		if got := runChecks(t, p, layoutChecks, "layout-result", size); got != "passed" {
			t.Errorf("at %s:\n%s", size, got)
		}
	}
}

// onceChecks reads what the page would otherwise say twice.
const onceChecks = `<script>
(async () => {
  const out = document.createElement("output"), said = [], all = (s) => Array.from(document.querySelectorAll(s)), text = (s) => all(s).map((e) => e.textContent.trim()).join(" | ");
  const go = async (view) => { location.hash = view; await new Promise((done) => setTimeout(done, 0)); await new Promise((done) => setTimeout(done, 0)); };
  await go("panel=roadmap");
  said.push("lanes: " + all(".lane-mod").map((e) => e.querySelector(".lane-mod-name").textContent.split(" ")[0] + " " + e.querySelector("svg").dataset.sym).join(", "));
  said.push("legend: " + text("#legend .means"));
  await go("panel=roadmap&id=rel");
  said.push("again: " + text(".ties-why") + "; rows end in: " + all(".tie-end").map((e) => e.textContent).filter(Boolean).join(" | "));
  await go("panel=uiux&module=app&id=note");
  said.push("screens: " + all(".detail [data-peek]").map((a) => a.dataset.peek).join(" "));
  await go("panel=features&id=receipts");
  said.push("modules: " + text(".detail .tie-title .kind"));
  await go("panel=features&view=stories&module=app&id=tour");
  said.push("story: " + all(".detail [data-peek]").map((a) => a.dataset.peek).join(" "));
  out.id = "once-result";
  out.textContent = said.join("\n");
  document.body.appendChild(out);
})();
</script>`

// A count that is whole is drawn as finished, a reason that every row shares stands once under the name of the group, and
// an opened item repeats neither its own module nor the screens that are drawn over its references.
func TestAnOpenedItemSaysOnceWhatItsRowsShare(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "dashboard DOM behavior does not depend on packed store")
	p := newProject(t)
	p.pmoInOK(longNames, "batch")
	p.pmoOK("dashboard")
	got := runChecks(t, p, onceChecks, "once-result", "1440,900")
	for _, want := range []string{
		"lanes: " + filepath.Base(p.dir) + " ring, Writing ring, Sync s-verified",
		"again: Cannot verify; rows end in: \n",
		"screens: app home sending tour\n",
		"modules: user story:\n",
		"story: app home note receipts",
	} {
		if !strings.Contains(got+"\n", want) {
			t.Errorf("want %q in:\n%s", want, got)
		}
	}
	if strings.Contains(strings.SplitN(got, "\n", 3)[1], "3 of 3") {
		t.Errorf("the legend says a count in place of what the symbol means:\n%s", got)
	}
}

// A bar with a backslash before it is text of its cell, as GitHub reads it, so it neither ends the cell nor the code in it.
func TestATableOfADocKeepsAnEscapedBar(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "dashboard DOM behavior does not depend on packed store")
	p := newProject(t)
	p.write("guide.md", "# Guide\n\n| Flag | Says |\n|---|---|\n| `--why` | `moved\\|kept`, and then `why` |\n| a\\|b | c |\n")
	p.pmoOK("import", "guide.md")
	p.pmoOK("dashboard")
	dom := dumpDOM(t, filepath.Join(p.dir, "pmo.html"), "panel=docs&id=guide")
	_, table, _ := strings.Cut(dom, "<tbody>")
	table, _, _ = strings.Cut(table, "</tbody>")
	cells := regexp.MustCompile(`<td>(.*?)</td>`).FindAllStringSubmatch(table, -1)
	var got []string
	for _, c := range cells {
		got = append(got, regexp.MustCompile(`<[^>]*>`).ReplaceAllString(c[1], "'"))
	}
	if want := "'--why' / 'moved|kept', and then 'why' / a|b / c"; strings.Join(got, " / ") != want {
		t.Errorf("the cells are\n%s\nwant\n%s", strings.Join(got, " / "), want)
	}
}

// A checkpoint and the release that ships it are often accepted on one run. An opened eval then gives the words of that run
// once, and the second names them.
func TestASecondAcceptanceOnTheSameResultSaysSo(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "dashboard DOM behavior does not depend on packed store")
	p := newProject(t)
	p.git("init", "-q")
	p.pmoInOK(`
add eval "Fast" --id fast --target "50 ms" --value "40 ms" --result met --proof "Trial"
add checkpoint "Writing" --id writing --status building
add release "April" --id april --status agreed
link writing must-pass fast
link april must-pass fast
`, "batch")
	p.commitAt(day(1))
	p.pmoOK("set", "writing", "status=verified", "proof=Trial")
	p.pmoOK("set", "april", "status=verified", "proof=Trial")
	p.commitAt(day(2))
	p.pmoOK("set", "fast", "value=60 ms", "result=missed", "proof=Later trial")
	p.commitAt(day(3))
	p.pmoOK("dashboard")
	dom := dumpDOM(t, filepath.Join(p.dir, "pmo.html"), "panel=goals&id=fast")
	var got []string
	for _, m := range regexp.MustCompile(`class="tie-accepted">([^<]*)<`).FindAllStringSubmatch(dom, -1) {
		got = append(got, m[1])
	}
	if len(got) != 2 || !strings.HasPrefix(got[0], "accepted: 40 ms") || got[1] != "accepted on the result above" {
		t.Errorf("the acceptances read %q", got)
	}
}

// deskChecks reads where things stand on a wide screen, and what a group of references is called.
const deskChecks = `<script>
(async () => {
  const out = document.createElement("output"), said = [], all = (s) => Array.from(document.querySelectorAll(s)), at = (s) => document.querySelector(s).getBoundingClientRect();
  const go = async (view) => { location.hash = view; await new Promise((done) => setTimeout(done, 0)); await new Promise((done) => setTimeout(done, 0)); };
  const tops = [];
  for (const id of ["now", "gate", "slow", "why"]) { await go("panel=roadmap&id=" + id); tops.push(Math.round(at(".d-title").top)); }
  said.push("titles start at " + new Set(tops).size + " height");
  const widths = [];
  for (const view of ["panel=features", "panel=features&view=stories", "panel=issues&group=none", "panel=tasks"]) { await go(view); widths.push(Math.round(at("#mid .body").width)); }
  said.push("lists are " + [...new Set(widths)].join(" and ") + " wide");
  const body = at("#mid .body").right;
  said.push("counts of modules end " + [...new Set(all(".module-row > .row-meta").map((e) => Math.round(body - e.getBoundingClientRect().right)))].join(" and ") + " from the edge");
  for (const panel of ["issues", "features"]) { await go("panel=" + panel); said.push("the bar of the " + panel + ": " + all(".part").map((e) => e.title).join(", ")); }
  await go("panel=issues&view=board");
  const cols = all(".col"), shut = cols.at(-1), open = cols.find((c) => c.querySelector(".tile"));
  said.push("a shut column is " + (shut.offsetWidth < open.offsetWidth / 3 ? "narrow" : shut.offsetWidth + " beside " + open.offsetWidth));
  for (const id of ["safe", "notes", "mixed"]) {
    await go("id=" + id);
    said.push(id + ": " + all(".detail dt").map((dt) => dt.textContent + " = " + Array.from(dt.nextSibling.querySelectorAll(".tie-title")).map((e) => e.textContent).join(" / ")).filter((line) => /^(holds|relates)/.test(line)).join(" | "));
  }
  await go("panel=issues&open=1");
  said.push("hidden parts of the bar: " + all(".part").map((e) => e.style.getPropertyValue("--full")).join(" "));
  said.push("capitals: " + all(".row-note").filter((e) => getComputedStyle(e, "::first-letter").textTransform === "uppercase").map((e) => e.textContent).join(" / "));
  await go("panel=uiux&screenFilter=story:tour");
  said.push("the screens of a story: " + all(".b2-card").map((e) => Array.from(e.querySelectorAll("span:not(:has(*))"), (x) => x.textContent).filter(Boolean).join(" ")).join(" / "));
  await go("panel=issues&group=status");
  said.push("put away: " + all(".contents .is-quiet > .toc-name").map((e) => e.textContent).join(" | "));
  out.id = "desk-result";
  out.textContent = said.join("\n");
  document.body.appendChild(out);
})();
</script>`

// deskProject has an item of each kind that the page lists, some of them finished and one not planned.
const deskProject = `
add module "Sync" --id sync --path docs/sync
add objective "Nobody loses a note" --id safe
add eval "A note is saved" --id saved --in safe --target "always" --value "always" --result met --proof "Trial"
add eval "A key is fast" --id fast --in safe --target "50 ms"
add feature "Notes" --id notes --status building
add feature "Write" --id write --in notes --status verified --proof "Trial"
add feature "Find" --id find --in notes --status agreed
add feature "Share" --id share --in sync --status agreed
add story "A person finds a note" --id tour --status agreed
add task "Try it" --id trial --status agreed
add checkpoint "Notes can be found" --id now --status building
add milestone "The first trial" --id gate
add issue "Search is slow" --id slow --status agreed --priority P1 --summary "a plain word gets one"
add issue "Search is blind" --id blind --status verified --proof "Trial"
add bug "Search is deaf" --id deaf --status verified --proof "Trial"
add issue "Search is loud" --id loud --status not-planned
add issue "Mixed" --id mixed --status agreed --summary "--dry-run keeps its letters"
add screen "The list" --id list --status agreed --summary "macOS keeps its letters"
add screen "One note" --id note --status agreed
add decision "Notes are files" --id why
link tour covers find
link tour covers list
link tour covers note
link mixed relates slow
link mixed relates write
`

// On a wide screen every list has one width, every opened item starts at one height, what is folded away takes no room and
// the bar over a list starts with what is open. A
// group whose rows are all of one kind is named for it, so that the word stands once, and an eval that is not met comes first.
func TestAWideScreenKeepsOneGridAndNamesAKindOnce(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "dashboard DOM behavior does not depend on packed store")
	p := newProject(t)
	p.pmoInOK(deskProject, "batch")
	p.pmoOK("dashboard")
	want := strings.Join([]string{
		"titles start at 1 height",
		"lists are 880 wide",
		"counts of modules end 0 from the edge",
		"the bar of the issues: 1 open at P1, 1 open at no priority, 2 at verified, 1 at not planned",
		"the bar of the features: 1 at agreed, 1 at building, 1 at verified",
		"a shut column is narrow",
		"safe: holds2 evals = A key is fast / A note is saved",
		"notes: holds2 features = Find / Write",
		"mixed: relates2 = issue: Search is slow / feature: Write",
		"hidden parts of the bar: 100% 100% 0% 0%",
		"capitals: a plain word gets one",
		"the screens of a story: 1 The list No files or visuals / 2 One note No files or visuals",
		"put away: Not planned",
	}, "\n")
	if got := runChecks(t, p, deskChecks, "desk-result", "1920,1000"); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}
