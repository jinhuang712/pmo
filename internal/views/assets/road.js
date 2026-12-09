// The roadmap: checkpoints and milestones on one road, the phase each checkpoint is in, and the work it holds.
// The road starts where the project stands now and runs on to what is ahead, on a broken line. What is reached follows, quieter.
(function () {
  "use strict";
  const { h, add, state, hashFor, isClosed, isOpen, isAway, ofKind, out, into, plural, P } = PMO;
  const { row, parent, block, awayBlocks, icon, statusIcon, ring, empty, verified, place } = PMO;
  const NODE = 28, SMALL = 16;
  const ORDINALS = ["first", "second", "third", "fourth", "fifth", "sixth", "seventh", "eighth", "ninth", "tenth"];

  /* ---- what a checkpoint holds, and how far it is ---- */
  // What was dropped or archived is not owed, so it does not count.
  function progress(cp) { const fs = out(cp, "delivers").filter((f) => !isAway(f)); return { fs, done: verified(fs) }; }
  // Open first, and else in the order of the work, in which pmo gives what a checkpoint delivers.
  function inOrder(items) { return items.toSorted((a, b) => isClosed(a.status) - isClosed(b.status)); }
  function blockers(it) { return into(it, "blocks").filter(isOpen); }
  function share(cp) {
    const { fs, done } = progress(cp);
    if (isClosed(cp.status)) { return 1; }
    return fs.length ? done / fs.length : 0;
  }

  /* ---- the phase of a checkpoint, which pmo reads from its work ---- */
  // Four marks, full up to the phase the checkpoint is in. Once it is delivered, the tag that shipped it.
  function phaseMark(cp) {
    const tags = into(cp, "ships").filter((t) => isClosed(t.status)), now = cp.phase, at = P.phases.indexOf(now);
    if (tags.length) { return tags.map((t) => h("a", { class: "tag", href: hashFor({ id: t.id }) }, icon("tag"), t.title)); }
    return h("span", { class: "phase", role: "img", title: now, "aria-label": now, "data-sym": now, "data-word": now }, P.phases.slice(0, -1).map((_, i) => h("span", { class: "pip" + (i > at ? "" : " is-on") })));
  }

  /* ---- the road: checkpoints and milestones in one order ---- */
  // Each module has a road of its own, and so do the items in no module.
  function roadOf(module) { return PMO.DATA.items.filter((it) => (it.kind === "checkpoint" || it.kind === "milestone") && it.module === module); }
  function gateMark(m, cls) { const done = isClosed(m.status); return icon("gate", { title: done ? "cleared" : "not cleared yet", cls: (done ? "st-verified" : "is-quiet") + (cls || "") }); }
  // What line.js draws on top, as a sentence for a reader who cannot see it.
  function roadmapSaid(cps, here) {
    const reached = cps.filter((c) => isClosed(c.status)).length;
    if (reached === cps.length) { return "Every checkpoint is reached."; }
    const { fs, done } = progress(here), bl = blockers(here).length;
    const where = "The " + (ORDINALS[cps.indexOf(here)] || "next") + " is in " + here.phase + ", with " + done + " of its " + plural(fs.length, "item", "items") + " verified";
    return reached + " of " + cps.length + " checkpoints are reached. " + where + (bl ? ", and " + plural(bl, "open item blocks", "open items block") + " it." : ".");
  }

  /* ---- a stop on the road ---- */
  function node(cp) {
    const { fs, done } = progress(cp);
    return h("span", { class: "stop-node" }, ring(share(cp), 1, NODE, done + " of " + fs.length + " verified"), h("span", { class: "stop-num", text: cp.number }));
  }
  function stopClass(cp, here) {
    if (cp === here) { return "stop is-here"; }
    return isClosed(cp.status) ? "stop is-reached" : "stop";
  }
  // Each sort of item has a block of its own: what blocks the checkpoint, what stands still, its features, its issues and bugs, its tasks, and what is put away.
  function blocks(cp) {
    const { fs } = progress(cp), gone = out(cp, "delivers").filter(isAway);
    const rows = (items, kind) => items.map((it) => row(it, { kind: it.kind !== kind })), look = (one, many) => ({ cls: "head-block", box: true, one, many });
    const still = (s) => fs.filter((f) => f.status === s), moving = fs.filter((f) => f.status !== "on-hold" && f.status !== "halted");
    const wrong = (f) => f.kind === "issue" || f.kind === "bug", of = (kind, test) => rows(inOrder(moving.filter(test)), kind);
    return [
      block(cp.id + ":blockers", icon("issues"), rows(blockers(cp)), look("blocker", "blockers")),
      PMO.goalBlocks(cp),
      block(cp.id + ":halted", statusIcon("halted"), rows(still("halted")), look("halted")),
      block(cp.id + ":on-hold", statusIcon("on-hold"), rows(still("on-hold")), look("on hold")),
      block(cp.id + ":features", icon("features"), of("feature", (f) => f.kind !== "task" && !wrong(f)), look("feature", "features")),
      block(cp.id + ":issues", icon("issues"), inOrder(moving.filter(wrong)).map((it) => row(it)), look("issue", "issues")),
      block(cp.id + ":tasks", icon("tasks"), of("task", (f) => f.kind === "task"), look("task", "tasks")),
      awayBlocks(cp.id, gone, (it) => row(it, { kind: true }), { cls: "head-block", box: true })];
  }
  // The checkpoint the project is at shows its work, and so does one that the reader opened, itself or through something it holds. The others wait folded.
  function isShut(cp, here) { return cp !== here && ![cp].concat(out(cp, "delivers"), out(cp, "must-pass"), out(cp, "watches"), blockers(cp)).some((it) => it.id === state.id); }
  function stop(cp, here) {
    const shut = isShut(cp, here);
    const box = h("section", { class: stopClass(cp, here) }, node(cp), parent(cp, { note: cp.summary, meta: phaseMark(cp), shut }));
    if (!PMO.isFolded(cp.id, shut)) { add(box, blocks(cp)); }
    return box;
  }
  // A milestone is a gate across the road: its symbol, its name, its bar and a line to the edge.
  function gate(m) {
    return h("section", { class: "stop" + (isClosed(m.status) ? " is-reached" : "") }, h("span", { class: "stop-node" }, gateMark(m, " gate-mark")),
      h("a", { class: "row" + (isClosed(m.status) ? " is-done" : ""), href: hashFor({ id: m.id }), "data-id": m.id },
        h("span", { class: "row-title gate-name" }, PMO.ticks(m.title)), h("span", { class: "gate-bar" }, PMO.ticks(m.summary)), h("span", { class: "gate-line" })));
  }
  function drawRoad(root, road) {
    const cps = road.filter((it) => it.kind === "checkpoint"), here = PMO.current(road);
    const draw = (it) => place(it.kind === "milestone" ? gate(it) : stop(it, here), { mark: markOf(it), name: PMO.ticks(it.title), done: !isOpen(it) });
    PMO.line(root, roadmapSaid(cps, here), { road, here });
    root.appendChild(h("div", { class: "road" }, road.filter(isOpen).map(draw)));
    root.appendChild(h("div", { class: "road road-behind" }, road.filter((it) => !isOpen(it)).map(draw)));
  }
  function roadmap(root) {
    const modules = Array.from(new Set(ofKind("checkpoint").map((cp) => cp.module)));
    if (!modules.length) { root.appendChild(empty("This project has no checkpoint yet.")); return; }
    modules.forEach((m) => {
      if (modules.length > 1) { root.appendChild(h("h2", { class: "road-name", text: (PMO.byId[m] || { title: PMO.DATA.project }).title })); }
      drawRoad(root, roadOf(m));
    });
  }

  // The symbol of an item in any list. A checkpoint shows how full it is, and a milestone whether it is cleared.
  const MARKS = { checkpoint: (it) => ring(share(it), 1, SMALL, it.phase), milestone: (it) => gateMark(it), release: () => icon("tag"), eval: (it) => PMO.evalMark(it), objective: (it) => PMO.objectiveMark(it), taskset: () => PMO.taskSetMark() };
  function markOf(it) { return MARKS[it.kind] ? MARKS[it.kind](it) : statusIcon(it.status); }
  // An item with no stage and no symbol of its own, such as a decision, goes by the symbol of its kind.
  function leadOf(it) { return it.status || MARKS[it.kind] ? markOf(it) : PMO.kindIcon(it); }
  // The checkpoints a milestone stands behind.
  function before(m) { const road = roadOf(m.module); return road.slice(0, road.indexOf(m)).filter((it) => it.kind === "checkpoint"); }

  Object.assign(PMO, { progress, share, markOf, leadOf, before });
  PMO.panels.roadmap = { render: roadmap, contents: "Checkpoints" };
})();
