// The roadmap: checkpoints and milestones on one road, the phase each checkpoint is in, and the work it holds.
// The road starts with what is open, and every open checkpoint shows its work on the trunk without a press. What is reached follows, quieter and folded.
(function () {
  "use strict";
  const { h, add, state, hashFor, isClosed, isOpen, isAway, out, into, plural, P, MODULES, levelTitle } = PMO;
  const { row, parent, block, awayBlocks, icon, statusIcon, ring, empty, verified, place } = PMO;
  const SMALL = 16;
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
  function roadmapSaid(road, cps, here) {
    const reached = cps.filter((c) => isClosed(c.status)).length, gates = road.filter((it) => it.kind === "milestone");
    if (!cps.length) { return gates.filter((m) => isClosed(m.status)).length + " of " + plural(gates.length, "milestone is", "milestones are") + " cleared."; }
    if (reached === cps.length) { return "Every checkpoint is reached."; }
    const { fs, done } = progress(here), bl = blockers(here).length;
    const where = "The " + (ORDINALS[cps.indexOf(here)] || "next") + " is in " + here.phase + ", with " + done + " of its " + plural(fs.length, "item", "items") + " verified";
    return reached + " of " + cps.length + " checkpoints are reached. " + where + (bl ? ", and " + plural(bl, "open item blocks", "open items block") + " it." : ".");
  }

  /* ---- a stop on the road ---- */
  // The square of the checkpoint, as the line draws it: green once reached, ink for the one the road is at, and pale ahead.
  function node(cp, here) {
    const look = [isClosed(cp.status) && " is-past", cp === here && " is-aim"].find(Boolean) || "";
    return h("span", { class: "stop-node" }, h("span", { class: "twig-node" + look, text: cp.number }));
  }
  function count(cp) {
    const { fs, done } = progress(cp);
    return fs.length ? h("span", { class: "gate-count", title: done + " of " + fs.length + " verified", text: done + " of " + fs.length }) : null;
  }
  function stopClass(cp, here) {
    if (cp === here) { return "stop is-here"; }
    return isClosed(cp.status) ? "stop is-reached" : "stop";
  }
  // What a checkpoint delivers hangs on the trunk, a row each: its features, then its issues and bugs, then its tasks, and each of the last two says what it is.
  // What stops the work or stands still keeps a block with an edge, so that a problem is not read as a feature: what blocks the checkpoint, the evals, what is halted or on hold, and what is put away.
  // The line that names what blocks the checkpoint and what is halted wears the colour of a halt, since both ask for someone to act. What is on hold asks nobody, and has none.
  function blocks(cp) {
    const { fs } = progress(cp), gone = out(cp, "delivers").filter(isAway);
    const rows = (items) => items.map((it) => row(it, { kind: true })), look = (one, many, stops) => ({ cls: "head-block" + (stops ? " st-halted" : ""), box: true, one, many });
    const still = (s) => fs.filter((f) => f.status === s), moving = fs.filter((f) => f.status !== "on-hold" && f.status !== "halted");
    const rank = (f) => ["feature", "issue", "bug", "task"].indexOf(f.kind), work = inOrder(moving.toSorted((a, b) => rank(a) - rank(b)));
    return [
      block(cp.id + ":blockers", icon("issues"), rows(blockers(cp)), look("blocker", "blockers", true)),
      PMO.goalBlocks(cp),
      block(cp.id + ":halted", statusIcon("halted"), rows(still("halted")), look("halted", "", true)),
      block(cp.id + ":on-hold", statusIcon("on-hold"), rows(still("on-hold")), look("on hold")),
      work.map((it) => row(it, { kind: it.kind !== "feature", cls: "on-trunk" })),
      awayBlocks(cp.id, gone, (it) => row(it, { kind: true }), { cls: "head-block", box: true })];
  }
  // An open checkpoint shows its work. A reached one waits folded, until the reader opens it, itself or through something it holds.
  function isShut(cp) { return isClosed(cp.status) && ![cp].concat(out(cp, "delivers"), out(cp, "must-pass"), out(cp, "watches"), blockers(cp)).some((it) => it.id === state.id); }
  function stop(cp, here) {
    const shut = isShut(cp);
    const box = h("section", { class: stopClass(cp, here) }, node(cp, here), parent(cp, { note: cp.summary, meta: [count(cp), phaseMark(cp)], shut }));
    if (!PMO.isFolded(cp.id, shut)) { add(box, blocks(cp)); }
    return box;
  }
  /* ---- what a milestone waits for: a branch for each module, and on it the points of its road, by name ---- */
  // A milestone of a project with modules stands on no road, so it names the checkpoints it waits for, of any module.
  function awaited(m) { const all = out(m, "waits-for").toSorted((a, b) => a.pos - b.pos); return { all, done: all.filter((x) => isClosed(x.status)).length }; }
  // A checkpoint is the square of its road, with its number: green once it is reached, and ink while its module works on it.
  function twig(it) {
    const cp = it.kind === "checkpoint", past = isClosed(it.status), aim = cp && !past && PMO.current(roadOf(it.module)) === it;
    const look = [past && " is-past", aim && " is-aim"].find(Boolean) || "";
    return h("a", { class: "twig" + (past ? " is-done" : ""), href: hashFor({ id: it.id }), "data-id": it.id },
      cp ? h("span", { class: "twig-node" + look, text: it.number }) : markOf(it),
      h("span", { class: "row-title" }, cp ? null : PMO.kindWord(it), PMO.ticks(it.title)));
  }
  function branchName(module, items) {
    const done = items.filter((x) => isClosed(x.status)).length, said = done + " of " + items.length;
    return h("a", { class: "branch-name", href: hashFor({ module, id: "", panel: "" }) }, ring(done, items.length, SMALL, said + " reached"), levelTitle(module), h("span", { class: "ties-count", text: said }));
  }
  // Open, a branch shows its points. Folded, the names of the branches stand on one line, so the milestone still says how far each module is.
  function branches(all, shut) {
    const parts = Array.from(new Set(all.map((x) => x.module))).map((m) => ({ m, items: all.filter((x) => x.module === m) }));
    if (shut) { return h("div", { class: "branch-row" }, parts.map((p) => branchName(p.m, p.items))); }
    return parts.map((p) => h("div", { class: "branch" }, branchName(p.m, p.items), h("div", { class: "twigs" }, p.items.map(twig))));
  }
  // A milestone is a gate across the road: its symbol, its name, its bar and a line to the edge.
  // One that names what it waits for says how many of them are reached, and the one the project works towards shows them.
  function gate(m, next) {
    const { all, done } = awaited(m), cls = "row" + (isClosed(m.status) ? " is-done" : ""), mark = h("span", { class: "stop-node" }, gateMark(m, " gate-mark"));
    const name = [h("span", { class: "row-title gate-name" }, PMO.ticks(m.title)), h("span", { class: "gate-bar" }, PMO.ticks(m.summary))];
    if (!all.length) {
      return h("section", { class: "stop" + (isClosed(m.status) ? " is-reached" : "") }, mark, h("a", { class: cls, href: hashFor({ id: m.id }), "data-id": m.id }, name, h("span", { class: "gate-line" })));
    }
    const shut = m !== next && !all.concat([m]).some((it) => it.id === state.id);
    return h("section", { class: "stop" + (isClosed(m.status) ? " is-reached" : "") }, mark,
      h("div", { class: cls + " is-parent" }, h("a", { class: "gate-open", href: hashFor({ id: m.id }), "data-id": m.id }, name),
        h("span", { class: "gate-count", text: done + " of " + all.length }), h("span", { class: "gate-line" }), PMO.arrow(m.id, shut)),
      branches(all, PMO.isFolded(m.id, shut)));
  }
  function drawRoad(root, road) {
    const cps = road.filter((it) => it.kind === "checkpoint"), here = PMO.current(road), next = road.find((it) => it.kind === "milestone" && isOpen(it));
    const draw = (it) => place(it.kind === "milestone" ? gate(it, next) : stop(it, here), { mark: markOf(it), name: PMO.ticks(it.title), done: !isOpen(it) });
    PMO.line(root, roadmapSaid(road, cps, here), { road, here });
    root.appendChild(h("div", { class: "road" }, road.filter(isOpen).map(draw)));
    root.appendChild(h("div", { class: "road road-behind" }, road.filter((it) => !isOpen(it)).map(draw)));
  }
  // The page shows the road of one level: of the project, or of one module.
  function roadmap(root) {
    const road = roadOf(state.module);
    if (road.length) { drawRoad(root, road); }
    else if (!MODULES.length || state.module) { root.appendChild(empty("This " + (state.module ? "module" : "project") + " has no checkpoint yet.")); }
  }

  /* ---- the modules of a project, under what the project holds itself ---- */
  // The kinds that each panel lists. The roadmap says where the road of a module stands, and every other panel how many it holds.
  const HELD = { features: ["feature"], tasks: ["task"], issues: ["issue", "bug"], decisions: ["decision"], designs: ["design"], uiux: ["screen"], goals: ["objective", "eval", "taskset"], docs: ["doc", "page"] };
  function standing(m) {
    const road = roadOf(m.id), cps = road.filter((it) => it.kind === "checkpoint"), here = PMO.current(road), done = cps.filter((c) => isClosed(c.status)).length;
    return { mark: ring(done, cps.length || 1, SMALL, done + " of " + cps.length + " checkpoints reached"), count: cps.length ? done + " of " + cps.length : "",
      note: here && isOpen(here) ? [h("span", { class: "twig-node is-aim", text: here.number }), PMO.ticks(here.title)] : null };
  }
  function holding(m, kinds) {
    const all = PMO.DATA.items.filter((it) => it.module === m.id && kinds.indexOf(it.kind) >= 0 && !isAway(it)), done = all.filter((it) => isClosed(it.status)).length;
    return { mark: all.some((it) => it.status) ? ring(done, all.length, SMALL, done + " of " + all.length + " done") : h("span", { class: "icon" }), count: all.length || "" };
  }
  // A row for each module, on the page of the project. A press goes into the module, on the same panel.
  function moduleRows(root, panel) {
    if (!MODULES.length || state.module || !(panel === "roadmap" || HELD[panel])) { return; }
    if (root.children.length === 1 && root.firstChild.classList.contains("empty")) { root.firstChild.remove(); }
    add(root, [PMO.head([h("span", { text: plural(MODULES.length, "module", "modules") })], "head-modules"), MODULES.map((m) => {
      const s = panel === "roadmap" ? standing(m) : holding(m, HELD[panel]);
      return h("a", { class: "row module-row", href: hashFor({ module: m.id, id: "" }) }, s.mark, h("span", { class: "row-title" }, PMO.ticks(m.title)),
        s.note ? h("span", { class: "row-note module-at" }, s.note) : null, h("span", { class: "row-meta" }, s.count));
    })]);
  }

  // The symbol of an item in any list. A checkpoint shows how full it is, and a milestone whether it is cleared.
  const MARKS = { checkpoint: (it) => ring(share(it), 1, SMALL, it.phase), milestone: (it) => gateMark(it), release: () => icon("tag"), eval: (it) => PMO.evalMark(it), objective: (it) => PMO.objectiveMark(it), taskset: () => PMO.taskSetMark() };
  function markOf(it) { return MARKS[it.kind] ? MARKS[it.kind](it) : statusIcon(it.status); }
  // An item with no stage and no symbol of its own, such as a decision, goes by the symbol of its kind.
  function leadOf(it) { return it.status || MARKS[it.kind] ? markOf(it) : PMO.kindIcon(it); }
  // The checkpoints a milestone stands behind.
  function before(m) { const road = roadOf(m.module); return road.slice(0, road.indexOf(m)).filter((it) => it.kind === "checkpoint"); }

  Object.assign(PMO, { progress, share, markOf, leadOf, before, awaited, moduleRows });
  PMO.panels.roadmap = { render: roadmap, contents: () => (roadOf(state.module).some((it) => it.kind === "checkpoint") ? "Checkpoints" : "Milestones") };
})();
