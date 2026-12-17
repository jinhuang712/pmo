"use strict";

const find = (selector, root = document) => root.querySelector(selector);
const list = (selector, root = document) => Array.from(root.querySelectorAll(selector));
const ids = (selector, root) => list(selector, root).map((el) => el.dataset.id).join(" ");
const textOf = (selector, root) => list(selector, root).map((el) => el.textContent).join(" | ");
const checkpoint = (id) => '.cp-line[data-id="' + id + '"]';
// The rows of the pane under one name, such as "waits for".
const paneGroup = (name) => list("#side .ties-name").find((el) => el.firstChild.textContent === name)?.nextElementSibling;
const peeks = (root) => list(".tie", root).map((el) => el.dataset.peek);
const wave = (id) => find('.wave-title-btn[data-id="' + id + '"]').closest(".wave-sec");
const rowFor = (id) => find(checkpoint(id)).closest(".cp-row");

function check(ok, message) {
  if (!ok) { throw new Error(message); }
}
function eq(actual, expected, name) {
  check(actual === expected, name + ": " + actual + " != " + expected);
}
function click(selector) {
  const link = find(selector);
  check(link, "missing link " + selector);
  return new Promise((resolve) => {
    window.addEventListener("hashchange", resolve, { once: true });
    link.click();
  });
}
function hover(el, type) {
  el.dispatchEvent(new MouseEvent(type, { bubbles: type === "mouseover" || type === "mouseout" }));
}
function checkChips() {
  const compact = find(".wait-chip", rowFor("interface"));
  eq(compact.textContent, "← 3 waits", "collapsed chip ignores a verified wait");
  eq(compact.getAttribute("href"), "#id=interface", "collapsed chip opens its checkpoint");
  check(!find(".wait-chip", rowFor("known")), "verified checkpoints have no chips");
  eq(textOf(".wait-chip", rowFor("core")), "← Models 1", "single upstream chip");
  eq(find(".wait-chip", rowFor("core")).getAttribute("href"), "#id=model-wire", "single chip opens its wait");
  hover(rowFor("interface"), "mouseenter");
  eq(ids(".is-target-hit"), "", "row hover does not highlight a dependency");
  hover(compact, "mouseenter");
  eq(ids(".is-target-hit"), "model-wire core eval-run", "chip highlights only open upstream checkpoints");
  if (window.matchMedia("(hover: hover)").matches) {
    hover(compact, "mouseover");
    eq(textOf(".peek-title"), "Open upstream waits", "collapsed chip tooltip title");
    eq(list(".peek-list-item").length, 3, "tooltip lists every wait");
    check(textOf(".peek-list-title").includes("Runtime · Core"), "tooltip names module and checkpoint");
    hover(compact, "mouseout");
    check(find(".peek").hidden, "tooltip goes away when the pointer leaves");
  }
  hover(compact, "mouseleave");
  eq(ids(".is-target-hit"), "", "chip removes highlights on leave");
}
function checkWaves() {
  check(find(".line") && find(".wave-sec") && find(".proj-road .head-block .fold"), "archived project checkpoint stays out of classic mode");
  find(".proj-road .head-block .fold").click();
  check(find('[data-id="legacy-root"]'), "archived project checkpoint unfolds in waves view");
  find(".proj-road .head-block .fold").click();
  eq(ids(".wave-title-btn"), "desktop-wave next-wave done-wave", "top-level releases in store order, closed last");
  eq(textOf(".contents-label"), "Releases", "release contents");
  eq(textOf(".toc-name", find(".contents")), "Desktop v0.1.0 | Next wave | Done wave", "contents lists waves only");
  eq(list(".line .held").length, 3, "stage rail draws the wave stops");
  eq(list(".line .pip").length, 0, "stage rail has no phase pips");
  eq(textOf(".leg-frac"), "1/6 | 0/1 | 1/1", "stage rail counts unique transitive checkpoints");
  eq(textOf(".gate-count", wave("desktop-wave")), "1/6", "wave count includes checkpoints under nested releases");
  check(find(".wave-summary", wave("desktop-wave")).textContent === "The first desktop release", "wave summary");
  eq(list(".wave-head .pip.is-on", wave("desktop-wave")).length, 2, "mixed wave phase");
  eq(list(".wave-head .pip.is-on", wave("done-wave")).length, 4, "closed wave phase");
  eq(
    ids(".cp-line", wave("desktop-wave")),
    "model-wire core known interface after eval-run",
    "module lanes show open checkpoints first",
  );
  eq(
    textOf(".cp-line .cp-title .kind"),
    "",
    "the number squares of the project roadmap say checkpoint, and no row repeats it",
  );
  check(!find(".cp-right", rowFor("known")), "verified checkpoint has no ratio or phase");
  eq(textOf(".ratio-num", rowFor("core")), "0/1", "delivered-work ratio");
  check(find(".wave-folded-row", wave("next-wave")) && find(".wave-folded-row", wave("done-wave")), "later waves start folded");
  eq(textOf(".module-row .row-title"), "Empty module", "only unrepresented modules have standalone rows");
  eq(find(".module-row").getAttribute("href"), "#module=empty", "unrepresented module route");
  find(".level-open").click();
  eq(textOf(".level-menu [role=menuitem]:first-child .ties-count"), "3", "scope menu counts project waves");
  find(".level-open").click();
  checkChips();
}
async function checkSequence() {
  await click('.tab-view[href="#view=sequence"]');
  const active = wave("desktop-wave");
  eq(textOf(".step-label", active), "Planned step 1 | Planned step 2 | Planned step 3 | Planned step 4 | Verified", "planned steps before verified group");
  eq(textOf(".step-sub", active), "1 verified", "planned position does not add a wait");
  eq(textOf(".cp-start", active), "Needs agreement | Needs agreement | Waiting | Waiting | Waiting", "actual waits for each open checkpoint");
  eq(list(".lane", active).map((lane) => ids(".cp-line", lane)).join(" | "),
    "model-wire eval-run | core | interface | after | known", "topological batches");
  eq(find(".cp-mod-lead", rowFor("interface")).getAttribute("href"), "#module=desktop", "sequence module route clears view");
  await click(checkpoint("interface"));
  check(find(".app").hasAttribute("data-open"), "checkpoint opens the inspector");
  const open = paneGroup("waits for"), reached = paneGroup("reached");
  eq(peeks(open).concat(peeks(reached)).length, 4, "inspector includes verified waits");
  check(list(".tie", reached).every((a) => a.classList.contains("is-done")), "what is reached stands apart from what is open");
  eq(find(".tie", paneGroup("awaited by")).hash, "#view=sequence&id=after", "inspector links downstream");
  eq(getComputedStyle(find(".cp-right", rowFor("interface"))).display, "none", "inspector hides ratios and phase in list");
  eq(getComputedStyle(find(".wait-chips", rowFor("interface"))).display, "none", "inspector hides chips in list");
  eq(getComputedStyle(find(".cp-mod-lead", rowFor("interface"))).display, "none", "inspector hides module leads in list");
  check(/^Status: (planning|implementation|testing|delivery|delivered)$/.test(find("#side .life").getAttribute("aria-label")), "the map of a checkpoint says its phase");
  check(!textOf(".fact-name").includes("Phase"), "the facts of a checkpoint say its phase once more");
  await click('.trail-up[href="#module=desktop"]');
  check(find(".road") && !find(".proj-road"), "breadcrumb drills down to the module roadmap");
  check(find('.stop .wait-chip[data-peek-list]'), "single-module road keeps its wait chips");
  const own = find('.stop .wait-chip[data-peek="interface"]');
  check(own.querySelector(".twig-node") && /^← \d+$/.test(own.textContent), "a wait in its own module is an arrow and a square, with no module name: " + own.textContent);
  await click('.stop .wait-chip[data-peek="interface"]');
  eq(textOf(".d-title"), "Interface", "single wait chip navigates to its upstream checkpoint");
}
async function checkSelection() {
  await click('.top-name[href="#"]');
  await click('.wave-title-btn[data-id="next-wave"]');
  check(find(checkpoint("later")), "selected wave expands");
  const later = wave("next-wave");
  find(".fold", later).click();
  check(find(".wave-folded-row", wave("next-wave")), "wave fold button works even when the wave is selected");
  await click(".d-back");
  check(find(".wave-folded-row", wave("next-wave")), "fold choice survives navigation");
  find('.toc[title="Next wave"]').click();
  check(find(checkpoint("later")), "contents opens a folded wave and navigates to it");
  await click('.wave-title-btn[data-id="desktop-wave"]');
  check(find('.facts [data-sym="implementation"]'), "cross-module release phase fact");
  check(find('#side .tie[data-peek="runtime-wave"]'), "nested release remains linked in inspector");
}
async function checkFallback() {
  check(!find(".line") && !find(".wave-sec") && !find(".contents"), "fallback has lanes and no rail, waves or contents");
  eq(textOf(".lane-mod-name"), "Models | Runtime | Desktop | Eval | Empty module", "fallback shows all modules");
  eq(textOf(".lane-cps .empty"), "No checkpoints yet", "empty module in fallback");
  check(!find('[data-id="old"]'), "archived checkpoints stay off the project roadmap");
  await click('.tab-view[href="#view=sequence"]');
  const unresolved = list(".lane").find((lane) => textOf(".step-label", lane) === "Unresolved order");
  eq(ids(".cp-line", unresolved), "cycle-one cycle-two", "cycles remain visible without a false topological step");
  eq(textOf(".step-label").split(" | ").at(-1), "Verified", "verified group stays last");
}
async function checkEdges() {
  eq(ids(".wave-title-btn"), "outer-wave", "release nested only through a checkpoint rolls into top wave");
  eq(textOf(".gate-count", wave("outer-wave")), "0/3", "nested checkpoint chain does not double count");
  eq(textOf(".wait-chip", rowFor("mid-cp")), "← Runtime 1", "wait chip resolves checkpoint through nested release");
  await click('.tab-view[href="#view=sequence"]');
  eq(list(".lane", wave("outer-wave")).map((lane) => ids(".cp-line", lane)).join(" | "),
    "base-cp | mid-cp | top-cp", "sequence orders dependencies that pass through gates");
}
async function checkClassicMenu() {
  const project = document.title.split(" · ")[0];
  check(find(".proj-road") && !find(".road"), "checkpoints of the project and of its modules read as one road");
  check(find(checkpoint("root-cp")), "the project's own checkpoint outside every wave stays on the page");
  find(".level-open").click();
  eq(textOf(".level-menu [role=menuitem]:first-child .ties-count"), "2", "the menu counts the project's waves");
  find(".level-open").click();
  await click('.tab-view[href="#view=sequence"]');
  eq(textOf(".cp-mod-lead", rowFor("root-cp")), project, "the project's own checkpoint is named by the project");
}
async function checkPlannedSteps() {
  const release = wave("april");
  eq(textOf(".gate-count", release), "0/5", "all shipments and no duplicate through Test");
  await click('.tab-view[href="#view=sequence"]');
  eq(ids(".cp-line"), "export help-page test-export choice translate", "module plan order");
  eq(textOf(".cp-start", rowFor("help-page")), "Can start", "independent second step");
  eq(textOf(".cp-start", rowFor("test-export")), "Waiting", "real wait");
  eq(textOf(".cp-start", rowFor("translate")), "Blocked", "unplanned issue");
  await click('.wave-title-btn[data-id="april"]');
  const waits = paneGroup("waits for"), ends = list(".tie", waits).map((a) => a.dataset.peek + ":" + find(".tie-end", a).textContent);
  eq(ends.toSorted().join(" | "), "choice:on hold | export:Can start | help-page:Can start | test-export: | translate:Blocked", "actionable starts, holds and blockers");
}
async function checkProjectRoad(mode) {
  const output = document.body.appendChild(document.createElement("output"));
  output.id = "project-result";
  try {
    if (mode === "waves") {
      checkWaves();
      await checkSequence();
      await checkSelection();
    } else if (mode === "edges") {
      await checkEdges();
    } else if (mode === "classic") {
      await checkClassicMenu();
    } else if (mode === "plan") {
      await checkPlannedSteps();
    } else {
      await checkFallback();
    }
    output.textContent = "passed";
  } catch (err) {
    output.textContent = err.message;
  }
}

checkProjectRoad(document.currentScript.dataset.mode);
