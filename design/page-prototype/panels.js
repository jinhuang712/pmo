// The panels that list work: the roadmap, the features, the issues and the search.
(function () {
  "use strict";
  const { h, state, isClosed, isOpen, prio, ofKind, out, into, openFirst, plural, byStage, kids, P } = PMO;
  const { row, parent, icon, ring, lead, bar, head, empty } = PMO;
  const NODE = 28, SMALL = 16;

  function verified(items) { return items.filter((it) => it.status === "verified").length; }

  /* ---- Roadmap: a road from the top down. It starts where the project stands now and runs on to what is ahead, on a broken line.
     What is reached follows on a solid line, quieter. The ring of a checkpoint closes as its features are verified. ---- */
  const ORDINALS = ["first", "second", "third", "fourth", "fifth", "sixth", "seventh", "eighth", "ninth", "tenth"];
  function progress(cp) { const fs = out(cp, "delivers"); return { fs, done: verified(fs) }; }
  function blockers(cp) { return into(cp, "blocks").filter(isOpen); }
  function roadmapLead(cps, here) {
    const reached = cps.filter((c) => isClosed(c.status)).length;
    if (reached === cps.length) { return ["Every checkpoint is reached.", ""]; }
    const first = reached + " of " + cps.length + " checkpoints are reached.";
    const { fs, done } = progress(here), bl = blockers(here).length;
    const name = "The " + (ORDINALS[cps.indexOf(here)] || "next");
    const where = fs.length ? " has " + done + " of its " + plural(fs.length, "feature", "features") + " verified" : " is " + here.status;
    return [first, name + where + (bl ? ", and " + plural(bl, "open item blocks", "open items block") + " it." : ".")];
  }
  // A checkpoint with no feature of its own is a whole ring once it is reached, and an empty one before.
  function node(cp, fs, done) {
    const full = fs.length ? done : Number(isClosed(cp.status)), of = fs.length || 1;
    const said = fs.length ? done + " of " + fs.length + " verified" : cp.status;
    return h("span", { class: "stop-node" }, ring(full, of, NODE, said), h("span", { class: "stop-num", text: cp.number }));
  }
  function stopClass(cp, here) {
    if (cp === here) { return "stop is-here"; }
    return isClosed(cp.status) ? "stop is-reached" : "stop";
  }
  // The priority bars alone wear the signal colour, so the symbol for a blocker stays in ink.
  function blockerRow(b) { return row(b, { lead: icon("ban", { title: "blocks this checkpoint" }) }); }
  function stop(cp, here) {
    const { fs, done } = progress(cp);
    const box = h("section", { class: stopClass(cp, here) }, node(cp, fs, done), parent(cp, { note: cp.summary }));
    if (PMO.isFolded(cp.id)) { return box; }
    blockers(cp).forEach((b) => box.appendChild(blockerRow(b)));
    openFirst(fs).forEach((f) => box.appendChild(row(f)));
    return box;
  }
  function roadmap(root) {
    const cps = ofKind("checkpoint"), here = PMO.current();
    if (!cps.length) { root.appendChild(empty("This project has no checkpoint yet. Add the first one:", "pmo add checkpoint \"<what is true when it is reached>\"")); return; }
    lead(root, ...roadmapLead(cps, here));
    root.appendChild(h("div", { class: "road" }, cps.filter(isOpen).map((cp) => stop(cp, here))));
    root.appendChild(h("div", { class: "road road-behind" }, cps.filter((cp) => !isOpen(cp)).map((cp) => stop(cp, here))));
  }

  /* ---- Features: the tree of what the project does ---- */
  function hasOpen(it) { return isOpen(it) || (kids[it.id] || []).some(hasOpen); }
  function openWorkFirst(items) { return items.toSorted((a, b) => hasOpen(b) - hasOpen(a) || a.pos - b.pos); }
  function subFeatures(it) { return openWorkFirst((kids[it.id] || []).filter((k) => k.kind === "feature")); }
  function branch(it, depth, hide) {
    if (hide && !hasOpen(it)) { return []; }
    return [row(it, { depth: depth, note: it.summary })].concat(subFeatures(it).flatMap((k) => branch(k, depth + 1, hide)));
  }
  function featureGroup(top, hide) {
    const subs = subFeatures(top);
    const mark = subs.length ? ring(verified(subs), subs.length, SMALL, verified(subs) + " of " + subs.length + " verified") : PMO.statusIcon(top.status);
    return h("section", { class: "tree" }, parent(top, { lead: mark, note: top.summary }),
      PMO.isFolded(top.id) ? null : subs.flatMap((k) => branch(k, 1, hide)));
  }
  function featureList(root) {
    const all = ofKind("feature"), hide = PMO.openOnly();
    const tops = all.filter((f) => !PMO.byId[f.parent] || PMO.byId[f.parent].kind !== "feature").filter((t) => !hide || hasOpen(t));
    root.appendChild(tops.length ? h("div", null, openWorkFirst(tops).map((t) => featureGroup(t, hide))) : empty("Every feature is verified."));
  }
  function features(root) {
    const all = ofKind("feature"), open = all.filter(isOpen), view = state.view || "list";
    if (!all.length) { root.appendChild(empty("This project has no feature yet. Add the first one:", "pmo add feature \"<what the project does>\"")); return; }
    lead(root, verified(all) + " of " + plural(all.length, "feature is", "features are") + " verified.", open.length ? plural(open.length, "is", "are") + " open: " + byStage(open) + "." : "");
    bar(root, ["list", "board", "matrix"], view !== "matrix");
    ({ list: featureList, board: (r) => PMO.board(r, ["feature"]), matrix: PMO.matrix })[view](root);
  }

  /* ---- Issues: the open problems, the worst first ---- */
  function issueRow(it) {
    const blocks = out(it, "blocks").map((t) => h("span", { class: "row-rel" }, icon("ban", { title: "blocks" }), t.title));
    return row(it, { note: it.summary, meta: [blocks, it.kind === "bug" ? icon("bug", { title: "bug", cls: "is-quiet" }) : null] });
  }
  function issueList(root, all) {
    const open = all.filter(isOpen), closed = all.filter((it) => !isOpen(it));
    P.priorities.concat([""]).forEach((p) => {
      const rows = open.filter((it) => it.priority === p);
      if (rows.length) { root.appendChild(head(p || "No priority")); rows.forEach((it) => root.appendChild(issueRow(it))); }
    });
    if (closed.length && !PMO.openOnly()) {
      root.appendChild(head("Closed"));
      closed.forEach((it) => root.appendChild(issueRow(it)));
    }
  }
  function issuesLead(open) {
    const urgent = open.filter((it) => prio(it) <= 1).length, blocking = open.filter((it) => out(it, "blocks").length).length;
    if (!open.length) { return ["No issue and no bug is open.", ""]; }
    return [plural(open.length, "issue or bug is", "issues and bugs are") + " open.", urgent + " at P0 or P1, and " + plural(blocking, "blocks", "block") + " a checkpoint."];
  }
  function issues(root) {
    const all = ofKind("issue", "bug"), view = state.view || "list";
    if (!all.length) { root.appendChild(empty("No issue and no bug is recorded. Record one when it is found:", "pmo add issue \"<what is wrong>\"")); return; }
    lead(root, ...issuesLead(all.filter(isOpen)));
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
