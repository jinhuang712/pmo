// The roadmap: checkpoints and milestones on one road, the phase each checkpoint is in, and the work it holds.
// The road starts where the project stands now and runs on to what is ahead, on a broken line. What is reached follows, quieter.
(function () {
  "use strict";
  const { h, add, hashFor, isClosed, isOpen, isAway, ofKind, out, into, openFirst, plural } = PMO;
  const { row, parent, block, awayBlocks, icon, statusIcon, ring, dot, steps, empty, verified } = PMO;
  const NODE = 28;
  const ORDINALS = ["first", "second", "third", "fourth", "fifth", "sixth", "seventh", "eighth", "ninth", "tenth"];

  /* ---- what a checkpoint holds, and how far it is ---- */
  // What was dropped or archived is not owed, so it does not count.
  function progress(cp) { const fs = out(cp, "delivers").filter((f) => !isAway(f)); return { fs, done: verified(fs) }; }
  function blockers(it) { return into(it, "blocks").filter(isOpen); }
  function share(cp) {
    const { fs, done } = progress(cp);
    if (isClosed(cp.status)) { return 1; }
    return fs.length ? done / fs.length : 0;
  }

  /* ---- the phase of a checkpoint: read from its work, so nobody has to keep it up to date ---- */
  const PHASES = ["planning", "implementation", "testing", "delivery", "delivered"];
  function past(it, stage) { return PMO.LINE.indexOf(it.from || it.status) >= PMO.LINE.indexOf(stage); }
  function proven(cp, fs) { return verified(fs) === fs.length && !blockers(cp).length; }
  // Planning until work starts, implementation until every feature is said to be done, testing until all of it is proven,
  // and delivery until a release ships it.
  function phase(cp) {
    const { fs } = progress(cp), features = fs.filter((f) => f.kind !== "task");
    if (into(cp, "ships").length) { return "delivered"; }
    if (!fs.some((f) => past(f, "building"))) { return "planning"; }
    if (!features.every((f) => past(f, "claimed"))) { return "implementation"; }
    return proven(cp, fs) ? "delivery" : "testing";
  }
  // Four marks, full up to the phase the checkpoint is in, and its name. Once it is delivered, the tag that shipped it.
  function phaseMark(cp) {
    const tags = into(cp, "ships"), now = phase(cp), at = PHASES.indexOf(now);
    if (tags.length) { return tags.map((t) => h("a", { class: "tag", href: hashFor({ id: t.id }) }, icon("tag"), t.title)); }
    return h("span", { class: "phase", title: now }, PHASES.slice(0, -1).map((_, i) => h("span", { class: "pip" + (i > at ? "" : " is-on") })), h("span", { class: "phase-name", text: now }));
  }

  /* ---- the line on top: dots for checkpoints and diamonds for milestones, in the order of the road ---- */
  function road() { return ofKind("checkpoint", "milestone"); }
  function gateMark(m, cls) { const done = isClosed(m.status); return icon(done ? "gate-done" : "gate", { title: done ? "cleared" : "not cleared yet", cls: (done ? "st-verified" : "is-quiet") + (cls || "") }); }
  function roadStep(it, here) {
    const isGate = it.kind === "milestone";
    return { gate: isGate, mark: isGate ? gateMark(it) : dot(share(it)), done: isClosed(it.status), num: isGate ? "" : it.number, name: it.title, href: hashFor({ id: it.id }), now: it === here };
  }
  // The line says this in dots. The sentence is kept for a reader who cannot see it.
  function roadmapSaid(cps, here) {
    const reached = cps.filter((c) => isClosed(c.status)).length;
    if (reached === cps.length) { return "Every checkpoint is reached."; }
    const { fs, done } = progress(here), bl = blockers(here).length;
    const where = "The " + (ORDINALS[cps.indexOf(here)] || "next") + " is in " + phase(here) + ", with " + done + " of its " + plural(fs.length, "feature or task", "features and tasks") + " verified";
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
  // Each sort of item has a block of its own: what blocks the checkpoint, what stands still, its features, its tasks, and what is put away.
  function blocks(cp) {
    const { fs } = progress(cp), gone = out(cp, "delivers").filter(isAway);
    const rows = (items) => items.map((it) => row(it)), look = (one, many) => ({ cls: "head-block", box: true, one, many });
    const still = (s) => fs.filter((f) => f.status === s), moving = fs.filter((f) => f.status !== "on-hold" && f.status !== "halted");
    return [
      block(cp.id + ":blockers", icon("issues"), rows(blockers(cp)), look("blocker", "blockers")),
      block(cp.id + ":halted", statusIcon("halted"), rows(still("halted")), look("halted")),
      block(cp.id + ":on-hold", statusIcon("on-hold"), rows(still("on-hold")), look("on hold")),
      block(cp.id + ":features", icon("features"), rows(openFirst(moving.filter((f) => f.kind !== "task"))), look("feature", "features")),
      block(cp.id + ":tasks", icon("tasks"), rows(openFirst(moving.filter((f) => f.kind === "task"))), look("task", "tasks")),
      awayBlocks(cp.id, gone, (it) => row(it), { cls: "head-block", box: true })];
  }
  function stop(cp, here) {
    const box = h("section", { class: stopClass(cp, here) }, node(cp), parent(cp, { note: cp.summary, meta: phaseMark(cp) }));
    if (!PMO.isFolded(cp.id)) { add(box, blocks(cp)); }
    return box;
  }
  // A milestone is a gate across the road: a diamond, its name, its bar and a line to the edge.
  function gate(m) {
    return h("section", { class: "stop" + (isClosed(m.status) ? " is-reached" : "") }, h("span", { class: "stop-node" }, gateMark(m, " gate-mark")),
      h("a", { class: "row" + (isClosed(m.status) ? " is-done" : ""), href: hashFor({ id: m.id }), "data-id": m.id },
        h("span", { class: "row-title gate-name", text: m.title }), h("span", { class: "gate-bar", text: m.summary }), h("span", { class: "gate-line" })));
  }
  function roadmap(root) {
    const cps = ofKind("checkpoint"), here = PMO.current(), draw = (it) => (it.kind === "milestone" ? gate(it) : stop(it, here));
    if (!cps.length) { root.appendChild(empty("This project has no checkpoint yet. Add the first one:", "pmo add checkpoint \"<what is true when it is reached>\"")); return; }
    steps(root, roadmapSaid(cps, here), road().map((it) => roadStep(it, here)));
    root.appendChild(h("div", { class: "road" }, road().filter(isOpen).map(draw)));
    root.appendChild(h("div", { class: "road road-behind" }, road().filter((it) => !isOpen(it)).map(draw)));
  }

  // The symbol of an item in any list. A checkpoint shows how full it is, and a milestone whether it is cleared.
  const MARKS = { checkpoint: (it) => dot(share(it), phase(it)), milestone: (it) => gateMark(it), release: () => icon("tag") };
  function markOf(it) { return MARKS[it.kind] ? MARKS[it.kind](it) : statusIcon(it.status); }
  // The checkpoints a milestone stands behind.
  function before(m) { return road().slice(0, road().indexOf(m)).filter((it) => it.kind === "checkpoint"); }

  Object.assign(PMO, { progress, PHASES, phase, markOf, before });
  PMO.panels.roadmap = { render: roadmap, pick: () => (PMO.current() || {}).id };
})();
