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
  eq(textOf('.cp-line[data-id="core"] .cp-title'), "Core", "number replaces the kind prefix");
  eq(find('.cp-line[data-id="core"] .twig-node').getAttribute("aria-label"), "checkpoint 2", "named square");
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
  eq(textOf(".step-label", active), "Planned step 1 | Planned step 2 | Planned step 3 | Planned step 4 | 1 verified", "verified count appears once after the planned steps");
  eq(textOf(".cp-start", active), "Needs agreement | Needs agreement | Waiting | Waiting | Waiting", "actual waits for each open checkpoint");
  check(find('.wait-chip[data-peek="interface"]', rowFor("after")), "sequence keeps the wait for the preceding checkpoint");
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
  check(!find('.stop .wait-chip[data-peek="interface"]'), "the trunk omits a wait for the preceding checkpoint");
  await click('.stop .row-title[data-id="after"]');
  check(find('.tie[data-peek="interface"]', paneGroup("waits for")), "the inspector keeps the wait");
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
  eq(textOf(".step-label").split(" | ").at(-1), list(".cp-row.is-done").length + " verified", "verified group stays last");
}
async function checkEdges() {
  eq(ids(".wave-title-btn"), "outer-wave", "release nested only through a checkpoint rolls into top wave");
  eq(textOf(".gate-count", wave("outer-wave")), "0/3", "nested checkpoint chain does not double count");
  eq(textOf(".wait-chip", rowFor("mid-cp")), "← Runtime 1", "wait chip resolves checkpoint through nested release");
  await click('.tab-view[href="#view=sequence"]');
  eq(list(".lane", wave("outer-wave")).map((lane) => ids(".cp-line", lane)).join(" | "),
    "base-cp | mid-cp | top-cp", "sequence orders dependencies that pass through gates");
  await visit("#module=desktop");
  eq(textOf(".stop .wait-chip"), "← Runtime 1", "through gates, keep the cross-module wait and omit the preceding local checkpoint");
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
  for (const el of list(".cp-title, .wave-title, .cp-start")) {
    check(el.scrollWidth <= el.clientWidth + 1, "title cut: " + el.textContent);
    check(el.getBoundingClientRect().right <= innerWidth, "row runs off screen: " + el.textContent);
  }
  await click('.wave-title-btn[data-id="april"]');
  const waits = paneGroup("waits for"), ends = list(".tie", waits).map((a) => a.dataset.peek + ":" + find(".tie-end", a).textContent);
  eq(ends.toSorted().join(" | "), "choice:on hold | export:Can start | help-page:Can start | test-export: | translate:Blocked", "actionable starts, holds and blockers");
  await visit("#module=reports");
  const jump = find('.stop .wait-chip[data-peek="export"]');
  check(jump.querySelector(".twig-node") && jump.textContent === "← 1", "a wait across Help keeps the local checkpoint square");
  await click('.stop .wait-chip[data-peek="export"]');
  check(textOf(".d-title").startsWith("Export very long reports"), "the wait opens its upstream checkpoint");
}
async function visit(hash) {
  await new Promise((resolve) => {
    window.addEventListener("hashchange", resolve, { once: true });
    location.hash = hash;
  });
}
async function checkKnowledge(mode) {
  await click('[data-nav="decisions"]');
  if (mode === "flat") {
    await click('.tab-view[href*="premises"]');
    eq(ids(".why-title"), "format", "one source, multiple premises");
    eq(textOf(".why .premise"), "Premise First | Premise Second", "all premises in order");
    return;
  }
  const expected = mode === "knowledge" ? "Early trial" : "Later trial";
  const choice = '.why-title[data-id="format"]';
  eq(list(".why-title").length, 4, "project has one row per decision including history");
  check(!textOf(".why").includes("Local reminder"), "note leaked onto project page");
  eq(textOf(".why .premise strong"), "假设", "only labelled current decision paragraphs");
  check(textOf(".why .premise").includes(expected + " with"), "fresh multiline premise");
  check(!textOf(".why .premise").includes("Keep the date"), "next paragraph leaked");
  eq(textOf(".tabs .tab-view:last-child"), "含假设的决策1", "translated filter and count");
  await click('.tab-view[href*="premises"]');
  eq(ids(".why-title"), "format", "exclude inline, quoted, listed, empty, code and superseded labels");
  await click('.premise [data-peek="feedback"]');
  eq(PMO.state.id, "feedback", "premise link goes to evidence");
  await click(choice);
  eq(textOf("#side .premise"), textOf(".why .premise"), "original decision");
  await click('#side .tie[data-peek="export"]');
  check(textOf("#side .facts").includes("Local reminder"), "note stays with work");
  eq(list('#side .tie[data-peek="format"]').length, 1, "no duplicate direct choice");
  await click('#side .tie[data-peek="keep"]');
  eq(textOf("#side .facts code"), "src/export", "rule source scope");
  await visit("panel=decisions&module=reports&theme=dark");
  eq(list(".why-title").length, 2, "own and project decisions");
  await click('.tab-view[href*="premises"]');
  await click(choice);
  check(textOf("#side .premise").includes(expected), "module opens same source");
  await visit("panel=designs&module=reports&id=dates&theme=dark");
  eq(list(".why-title").length, 2, "module rules and matched path");
  eq(textOf(".why-scope code"), "src/export", "path stays visible");
  eq(textOf('#side .tie[data-peek="format"] .tie-quote'), "Export", "decision via parent");
  eq(textOf('#side .tie[data-peek="keep"] .tie-quote'), "src/export", "inherited path");
  check(textOf("#side .ties-name").includes("适用规则"), "translated rules");
  await click('#side .tie[data-peek="format"]');
  check(textOf("#side .premise").includes(expected), "indirect navigation");
  await visit("panel=designs&module=help&id=guide");
  eq(ids(".why-title"), "steps", "similar paths stay separate");
  check(!find('#side .tie[data-peek="keep"]'), "unrelated rule");
  await visit("panel=decisions&module=help");
  eq(ids(".why-title"), "schedule", "other module control");
  await visit("panel=search&q=" + expected.split(" ")[0]);
  eq(ids("#mid [data-id]"), "format", "search original body");
}
async function checkAssessment() {
  await visit("id=edition&theme=dark");
  const panel = find("#side"), waits = paneGroup("waits for");
  eq(peeks(waits).filter((id) => id.startsWith("cp-")).join(" "),
    Array.from({ length: 24 }, (_, i) => "cp-" + (i + 1)).join(" "), "open checkpoints follow road order");
  check(peeks(waits).includes("approve"), "open milestone stays visible");
  eq(peeks(paneGroup("tasksets to pass")).join(" "), "inspect", "pending checklist");
  eq(peeks(paneGroup("evals to pass")).join(" "), "offline", "pending evaluation");
  check(find('#legend [data-means="checkpoint"]') && find('#legend [data-means="gate"]'), "road marks in the legend");
  check(!find("#side details"), "open conditions are visible");
  for (const row of list(".tie", waits)) {
    check(row.offsetHeight && !find(".kind", row), "visible condition with a road mark");
    eq(getComputedStyle(row).textDecorationLine, "none", "resting link");
    check(row.scrollWidth <= row.clientWidth + 1, "title cut");
  }
  const target = '#side .ties-owed .tie[data-peek="cp-24"]';
  find(target).scrollIntoView({ block: "center" });
  const top = panel.scrollTop;
  check(top > 0, "expected a scrollable pane");
  await click(target);
  eq(PMO.state.id, "cp-24", "linked condition");
  eq(panel.scrollTop, 0, "new item opens at top");
  eq(peeks(paneGroup("blocked by")).toSorted().join(" "), "cp-1 format language", "checkpoint shows the sources of its blockers");
  await click('#side .ties-owed .tie[data-peek="language"]');
  eq(PMO.state.id, "language", "linked blocker");
  await goBack();
  eq(PMO.state.id, "cp-24", "return to checkpoint");
  await goBack();
  eq(document.activeElement, find(target), "focus on return");
  eq(panel.scrollTop, top, "reading position on return");
}
function goBack() {
  return new Promise((resolve) => {
    window.addEventListener("hashchange", resolve, { once: true });
    history.back();
  });
}
async function checkMilestone() {
  const heading = '.is-gate-row .row-title[data-id="signoff"]';
  const stop = () => find(heading).closest(".stop");
  const summary = find(".row-note", stop());
  check(summary.offsetHeight > parseFloat(getComputedStyle(summary).lineHeight) && summary.scrollWidth <= summary.clientWidth + 1, "milestone summary wraps");
  const passed = '.block a[data-id="duration"]';
  check(find(passed + " .st-verified") && !find(passed + " .row-note"), "passed requirement keeps its mark without the measurement");
  eq(textOf('.block a[data-id="clarity"] .row-note'), "unclear", "missed requirement keeps its reason");
  eq(textOf('.block a[data-id="size"] .row-note'), "large", "watched value stays visible");
  eq(textOf(".gate-count", stop()), "1/1", "all prerequisites verified");
  check(!find(".twig", stop()) && find(".row-meta .st-halted", stop()), "missed check stays visible with completed work folded");
  eq(textOf(".row-meta .st-halted title", stop()), "Failed required check", "mark describes the check");
  check(!find(".row-meta .st-halted", find('.is-gate-row .row-title[data-id="watch"]').closest(".stop")), "a watched failure is not required");
  await click(heading);
  check(!find(".twig", stop()), "opening the milestone keeps completed prerequisites folded");
  find(".fold", stop()).click();
  const name = find(".twig .row-title", stop());
  check(name.scrollWidth <= name.clientWidth + 1 && !find(".kind", name), "long prerequisite wraps without a prefix");
  check(find(".twig-node", stop()).getAttribute("aria-label") === "checkpoint 1", "checkpoint name retained");
  const evals = paneGroup("evals to pass"), tasksets = paneGroup("tasksets to pass");
  eq(peeks(evals).join(" "), "clarity speed", "failed and unmeasured evals are required");
  eq(peeks(tasksets).join(" "), "inspect", "failed checklist is required");
  check(find('.tie[data-peek="clarity"] .st-halted', evals), "failed evaluation carries its result");
  check(find('.tie[data-peek="inspect"] .st-halted', tasksets), "failed checklist carries its result");
  await click('#side .ties-owed .tie[data-peek="clarity"]');
  eq(PMO.state.id, "clarity", "failed check opens");
  await visit("id=earlier");
  check(find('.twig[data-id="earlier"][aria-current="true"]'), "an external prerequisite is revealed");
  await click(passed);
  check(textOf("#side .fact-value").includes("Finished in 12 seconds"), "passed value opens from the roadmap");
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
    } else if (mode === "assessment") {
      await checkAssessment();
    } else if (mode === "milestone") {
      await checkMilestone();
    } else if (["knowledge", "revised", "flat"].includes(mode)) {
      await checkKnowledge(mode);
    } else {
      await checkFallback();
    }
    output.textContent = "passed";
  } catch (err) {
    output.textContent = err.message;
  }
}

checkProjectRoad(document.currentScript.dataset.mode);
