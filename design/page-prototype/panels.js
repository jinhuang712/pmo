// The panels that list work: the roadmap, the features, the issues and the search.
(function () {
  "use strict";
  const { h, add, state, hashFor, isClosed, isOpen, isDropped, prio, ofKind, out, into, openFirst, plural, byStage, kids, P } = PMO;
  const { row, parent, block, icon, statusIcon, prioMark, ring, lead, meter, bar, head, empty } = PMO;
  const NODE = 28, SMALL = 16;

  function verified(items) { return items.filter((it) => it.status === "verified").length; }
  function droppedMark() { return statusIcon("not-planned"); }
  // One part of the bar for each stage, in the order of the stages, so open comes first. A stage that holds nothing gets no part.
  function stageSegs(items) {
    return P.statuses.map((s) => {
      const n = items.filter((it) => it.status === s.name).length;
      return { n, cls: "st-" + s.name, mark: statusIcon(s.name), say: n, title: n + " at " + s.name };
    });
  }

  /* ---- Roadmap: a road from the top down. It starts where the project stands now and runs on to what is ahead, on a broken line.
     What is reached follows on a solid line, quieter. Under a checkpoint each sort of item has a block of its own: the issues that
     block it, its features on hold, its other features, and what was dropped, which starts shut. ---- */
  const ORDINALS = ["first", "second", "third", "fourth", "fifth", "sixth", "seventh", "eighth", "ninth", "tenth"];
  // A dropped feature is not owed, so it does not count towards its checkpoint.
  function progress(cp) { const fs = out(cp, "delivers").filter((f) => !isDropped(f)); return { fs, done: verified(fs) }; }
  function blockers(it) { return into(it, "blocks").filter(isOpen); }
  // pmo has no status for work on hold yet, so a feature is on hold when it is open and an open item blocks it.
  function isHeld(it) { return isOpen(it) && blockers(it).length > 0; }
  // How much of a checkpoint is done, from 0 to 1. A checkpoint with no feature of its own is whole once it is reached.
  function share(cp) { const { fs, done } = progress(cp); return fs.length ? done / fs.length : Number(isClosed(cp.status)); }
  // The bar says this in parts. The sentence is kept for a reader who cannot see the bar.
  function roadmapSaid(cps, here) {
    const reached = cps.filter((c) => isClosed(c.status)).length;
    if (reached === cps.length) { return "Every checkpoint is reached."; }
    const { fs, done } = progress(here), bl = blockers(here).length;
    const name = "The " + (ORDINALS[cps.indexOf(here)] || "next");
    const where = fs.length ? " has " + done + " of its " + plural(fs.length, "feature", "features") + " verified" : " is " + here.status;
    return reached + " of " + cps.length + " checkpoints are reached. " + name + where + (bl ? ", and " + plural(bl, "open item blocks", "open items block") + " it." : ".");
  }
  // One part for each checkpoint, in the order of the road, each as full as the checkpoint is done.
  function roadSegs(cps, here) {
    return cps.map((cp) => ({ n: 1, part: share(cp), cls: "st-verified" + (cp === here ? " is-now" : ""), say: cp.number, title: cp.title, href: hashFor({ id: cp.id }) }));
  }
  function node(cp, fs, done) {
    const said = fs.length ? done + " of " + fs.length + " verified" : cp.status;
    return h("span", { class: "stop-node" }, ring(share(cp), 1, NODE, said), h("span", { class: "stop-num", text: cp.number }));
  }
  function stopClass(cp, here) {
    if (cp === here) { return "stop is-here"; }
    return isClosed(cp.status) ? "stop is-reached" : "stop";
  }
  function stop(cp, here) {
    const { fs, done } = progress(cp), gone = out(cp, "delivers").filter(isDropped);
    const box = h("section", { class: stopClass(cp, here) }, node(cp, fs, done), parent(cp, { note: cp.summary }));
    if (PMO.isFolded(cp.id)) { return box; }
    const rows = (items) => items.map((it) => row(it)), look = { cls: "head-block", box: true };
    add(box, [
      block(cp.id + ":blockers", icon("issues", { title: "blocks this checkpoint" }), rows(blockers(cp)), look),
      block(cp.id + ":held", icon("hold", { title: "on hold" }), rows(fs.filter(isHeld)), look),
      block(cp.id + ":features", icon("features", { title: "features" }), rows(openFirst(fs.filter((f) => !isHeld(f)))), look),
      block(cp.id + ":dropped", droppedMark(), rows(gone), Object.assign({ shut: true }, look))]);
    return box;
  }
  function roadmap(root) {
    const cps = ofKind("checkpoint"), here = PMO.current();
    if (!cps.length) { root.appendChild(empty("This project has no checkpoint yet. Add the first one:", "pmo add checkpoint \"<what is true when it is reached>\"")); return; }
    meter(root, roadmapSaid(cps, here), roadSegs(cps, here));
    root.appendChild(h("div", { class: "road" }, cps.filter(isOpen).map((cp) => stop(cp, here))));
    root.appendChild(h("div", { class: "road road-behind" }, cps.filter((cp) => !isOpen(cp)).map((cp) => stop(cp, here))));
  }

  /* ---- Features: the tree of what the project does. What was dropped leaves the tree for a block that starts shut. ---- */
  function hasOpen(it) { return isOpen(it) || (kids[it.id] || []).some(hasOpen); }
  function openWorkFirst(items) { return items.toSorted((a, b) => hasOpen(b) - hasOpen(a) || a.pos - b.pos); }
  function subFeatures(it) { return openWorkFirst((kids[it.id] || []).filter((k) => k.kind === "feature")); }
  function branch(it, depth, hide) {
    if (isDropped(it) || (hide && !hasOpen(it))) { return []; }
    return [row(it, { depth: depth, note: it.summary })].concat(subFeatures(it).flatMap((k) => branch(k, depth + 1, hide)));
  }
  // The dropped features under an item. A dropped feature takes what is under it along.
  function droppedUnder(it) { return subFeatures(it).flatMap((k) => (isDropped(k) ? [k] : droppedUnder(k))); }
  function featureGroup(top, hide) {
    const subs = subFeatures(top).filter((k) => !isDropped(k));
    const mark = subs.length ? ring(verified(subs), subs.length, SMALL, verified(subs) + " of " + subs.length + " verified") : statusIcon(top.status);
    const gone = hide ? [] : droppedUnder(top).map((k) => row(k, { depth: 1, note: k.summary }));
    return h("section", { class: "tree" }, parent(top, { lead: mark, note: top.summary }),
      PMO.isFolded(top.id) ? null : [subs.flatMap((k) => branch(k, 1, hide)), block(top.id + ":dropped", droppedMark(), gone, { cls: "head-block head-in", shut: true })]);
  }
  function featureList(root) {
    const hide = PMO.openOnly(), tops = ofKind("feature").filter((f) => !PMO.byId[f.parent] || PMO.byId[f.parent].kind !== "feature");
    const live = tops.filter((t) => !isDropped(t) && (!hide || hasOpen(t))), gone = hide ? [] : tops.filter(isDropped);
    if (!live.length && !gone.length) { root.appendChild(empty("Every feature is verified.")); return; }
    add(root, [openWorkFirst(live).map((t) => featureGroup(t, hide)), block("features:dropped", droppedMark(), gone.map((t) => row(t, { note: t.summary })), { shut: true })]);
  }
  function featuresSaid(all) {
    const open = all.filter(isOpen);
    return verified(all) + " of " + plural(all.length, "feature is", "features are") + " verified." + (open.length ? " " + plural(open.length, "is", "are") + " open: " + byStage(open) + "." : "");
  }
  function features(root) {
    const all = ofKind("feature"), view = state.view || "list";
    if (!all.length) { root.appendChild(empty("This project has no feature yet. Add the first one:", "pmo add feature \"<what the project does>\"")); return; }
    meter(root, featuresSaid(all), stageSegs(all));
    bar(root, ["list", "board", "matrix"], view !== "matrix");
    ({ list: featureList, board: (r) => PMO.board(r, ["feature"]), matrix: PMO.matrix })[view](root);
  }

  /* ---- Issues: the open problems, the worst first. What is closed follows, and what was dropped starts shut. ---- */
  // An issue that blocks a checkpoint says which, behind the symbol of the roadmap.
  function issueRow(it) {
    const blocks = out(it, "blocks").map((t) => h("span", { class: "row-rel" }, icon("roadmap", { title: "blocks" }), t.title));
    return row(it, { note: it.summary, meta: [blocks, it.kind === "bug" ? icon("bug", { title: "bug", cls: "is-quiet" }) : null] });
  }
  function issueList(root, all) {
    const open = all.filter(isOpen), done = all.filter((it) => isClosed(it.status) && !isDropped(it));
    P.priorities.concat([""]).forEach((p) => {
      const rows = open.filter((it) => it.priority === p);
      if (rows.length) { root.appendChild(head(p ? [prioMark(p), p] : "No priority")); rows.forEach((it) => root.appendChild(issueRow(it))); }
    });
    if (PMO.openOnly()) { return; }
    add(root, [block("issues:closed", statusIcon("verified"), done.map(issueRow)), block("issues:dropped", droppedMark(), all.filter(isDropped).map(issueRow), { shut: true })]);
  }
  function issuesSaid(open) {
    const urgent = open.filter((it) => prio(it) <= 1).length, blocking = open.filter((it) => out(it, "blocks").length).length;
    if (!open.length) { return "No issue and no bug is open."; }
    return plural(open.length, "issue or bug is", "issues and bugs are") + " open. " + urgent + " at P0 or P1, and " + plural(blocking, "blocks", "block") + " a checkpoint.";
  }
  // The open ones by priority, the soonest first, and then the closed ones by how they closed.
  function issueSegs(all) {
    const open = all.filter(isOpen), bare = open.filter((it) => !it.priority).length;
    const byPrio = P.priorities.map((p) => {
      const n = open.filter((it) => it.priority === p).length;
      return { n, cls: "pr-" + p.toLowerCase(), mark: prioMark(p), say: n, title: n + " open at " + p };
    });
    return byPrio.concat([{ n: bare, cls: "is-quiet", say: bare, title: bare + " open with no priority" }], stageSegs(all.filter((it) => !isOpen(it))));
  }
  function issues(root) {
    const all = ofKind("issue", "bug"), view = state.view || "list";
    if (!all.length) { root.appendChild(empty("No issue and no bug is recorded. Record one when it is found:", "pmo add issue \"<what is wrong>\"")); return; }
    meter(root, issuesSaid(all.filter(isOpen)), issueSegs(all));
    bar(root, ["list", "board"], true);
    if (view === "board") { PMO.board(root, ["issue", "bug"]); } else { issueList(root, all); }
  }

  /* ---- Search: every word must be in the title, the summary, the body or the ID ---- */
  function haystack(it) { if (it.lc === undefined) { it.lc = (it.title + "\n" + it.summary + "\n" + it.body + "\n" + it.id).toLowerCase(); } return it.lc; }
  function around(it, word) {
    const at = it.body.toLowerCase().indexOf(word);
    if (it.summary || at < 0) { return it.summary; }
    const cut = it.body.slice(Math.max(0, at - 30), at + 90).replace(/[`*|#>]/g, "").replace(/\s+/g, " ");
    return (at > 30 ? "…" : "") + cut;
  }
  function search(root) {
    const words = state.q.toLowerCase().split(/\s+/).filter(Boolean);
    const hits = words.length ? PMO.DATA.items.filter((it) => words.every((w) => haystack(it).indexOf(w) >= 0)) : [];
    if (!words.length) { lead(root, "Search every title, summary and body.", "Type in the box above."); return; }
    if (!hits.length) { lead(root, "Nothing mentions “" + state.q + "”.", "Try fewer words."); return; }
    lead(root, plural(hits.length, "item mentions", "items mention") + " “" + state.q + "”.");
    P.kinds.forEach((k) => {
      const rows = hits.filter((it) => it.kind === k.name);
      if (rows.length) { root.appendChild(head(k.name)); openFirst(rows).forEach((it) => root.appendChild(row(it, { note: around(it, words[0]) }))); }
    });
  }

  Object.assign(PMO, { progress, blockers, verified });
  Object.assign(PMO.panels, {
    roadmap: { render: roadmap, pick: () => (PMO.current() || {}).id },
    features: { render: features, wide: () => state.view === "board" || state.view === "matrix" },
    issues: { render: issues, wide: () => state.view === "board" },
    search: { render: search },
  });
})();
