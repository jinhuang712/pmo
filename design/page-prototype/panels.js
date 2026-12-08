// The panels that list items of the store: the roadmap, the features, the issues, the questions and the search.
(function () {
  "use strict";
  const { h, state, isClosed, isOpen, prio, ofKind, out, into, openFirst, plural, row, head, group, empty, shown, kids, P } = PMO;

  /* ---- Roadmap: the checkpoints in order, each with what it delivers and what blocks it ---- */
  function progress(cp) { const fs = out(cp, "delivers"); return { fs, done: fs.filter((f) => f.status === "verified").length }; }
  function blockers(cp) { return into(cp, "blocks").filter(isOpen); }
  // A checkpoint is reached (done), still an idea, or open. The line to the next stop is drawn by what the next one is.
  function reach(cp) {
    if (isClosed(cp.status)) { return "done"; }
    return cp.status === "idea" ? "idea" : "open";
  }
  function stopClass(cp, next, here) {
    const cls = ["stop", reach(cp)];
    if (next) { cls.push("to-" + reach(next)); }
    if (cp === here) { cls.push("here"); }
    return cls.join(" ");
  }
  function stop(cp, next, here) {
    const { fs, done } = progress(cp), bl = blockers(cp);
    return h("a", { class: stopClass(cp, next, here), href: PMO.hashFor({ id: cp.id }) },
      h("span", { class: "disc", text: cp.number }),
      h("b", { text: cp.title }),
      fs.length ? h("span", { text: done + " of " + fs.length + " verified" }) : h("span", { text: cp.status }),
      bl.length ? h("span", { class: "bad", text: plural(bl.length, "item blocks it", "items block it") }) : null);
  }
  function checkpoint(cp) {
    const { fs, done } = progress(cp), bl = blockers(cp);
    const box = h("section", { class: "cp" }, row(cp, { cls: "cprow", meta: fs.length && isOpen(cp) ? PMO.pips(done, fs.length) : null }));
    if (fs.length && isClosed(cp.status)) {
      box.appendChild(h("details", { class: "kids" }, h("summary", { text: plural(fs.length, "feature", "features") + ", all verified" }), fs.map((f) => row(f))));
    } else if (fs.length) {
      box.appendChild(h("div", { class: "kids" }, openFirst(fs).map((f) => row(f))));
    }
    if (bl.length) {
      box.appendChild(h("div", { class: "blockers" }, h("p", { class: "sub", text: plural(bl.length, "open item blocks", "open items block") + " this checkpoint" }),
        bl.map((b) => row(b, { lead: b.kind }))));
    }
    return box;
  }
  function roadmap(root) {
    const cps = ofKind("checkpoint"), here = PMO.current();
    head(root, "Roadmap", h("p", { class: "where", text: here ? "Checkpoint " + here.number + " of " + cps.length : null }));
    if (!cps.length) { root.appendChild(empty("This project has no checkpoint yet. Add the first one:", "pmo add checkpoint \"<what is true when it is reached>\"")); return; }
    root.appendChild(h("nav", { class: "strip", "aria-label": "The checkpoints in order" }, cps.map((cp, i) => stop(cp, cps[i + 1], here))));
    cps.forEach((cp) => root.appendChild(checkpoint(cp)));
  }

  /* ---- Features: the tree of what the project does ---- */
  function hasOpen(it) { return isOpen(it) || (kids[it.id] || []).some(hasOpen); }
  function branch(it, depth, openOnly) {
    if (openOnly && !hasOpen(it)) { return []; }
    const sub = (kids[it.id] || []).filter((k) => k.kind === "feature");
    return [row(it, { depth: depth, note: it.summary, cls: depth ? "" : "top", meta: [chip(it.class), chip(it.effort)] })]
      .concat(sub.flatMap((k) => branch(k, depth + 1, openOnly)));
  }
  function chip(label) { return label ? h("span", { class: "chip", text: label }) : null; }
  function featureList(root) {
    const all = ofKind("feature"), roots = all.filter((f) => !f.parent || PMO.byId[f.parent].kind !== "feature");
    const rows = roots.map((r) => h("section", { class: "tree" }, branch(r, 0, PMO.openOnly(false)))).filter((s) => s.firstChild);
    root.appendChild(rows.length ? h("div", null, rows) : empty("Every feature is verified."));
  }
  function features(root) {
    const view = state.view || "list";
    head(root, "Features", PMO.seg(["list", "board", "matrix"]), view === "matrix" ? null : PMO.openToggle(view !== "list"));
    ({ list: featureList, board: (r) => PMO.board(r, ["feature"]), matrix: PMO.matrix })[view](root);
  }

  /* ---- Issues: the open problems, the worst first ---- */
  function issueRow(it) {
    const cps = out(it, "blocks").map((t) => h("span", { class: "chip", title: t.title, text: "blocks " + t.kind + " " + t.number }));
    return row(it, { lead: it.kind, note: it.summary, meta: cps });
  }
  function issueList(root) {
    const all = ofKind("issue", "bug"), open = all.filter(isOpen), closed = all.filter((it) => !isOpen(it));
    if (!all.length) { root.appendChild(empty("No issue and no bug is recorded. Record one when it is found:", "pmo add issue \"<what is wrong>\"")); return; }
    P.priorities.concat([""]).forEach((p) => {
      const rows = open.filter((it) => it.priority === p);
      if (rows.length) { root.appendChild(group(p || "No priority", rows.map(issueRow))); }
    });
    if (closed.length && !PMO.openOnly(false)) {
      root.appendChild(h("details", { class: "group" }, h("summary", { text: plural(closed.length, "closed item", "closed items") }), closed.map(issueRow)));
    }
  }
  function issues(root) {
    const view = state.view || "list";
    head(root, "Issues", PMO.seg(["list", "board"]), PMO.openToggle(view !== "list"));
    if (view === "board") { PMO.board(root, ["issue", "bug"]); } else { issueList(root); }
  }

  /* ---- Questions: a few lists that cut across the kinds ---- */
  const QUESTIONS = {
    p1: { title: "Open at P0 or P1", test: (it) => isOpen(it) && prio(it) <= 1 },
    proof: { title: "Waiting for proof", test: (it) => it.status === "claimed" },
    blocking: { title: "Blocking a checkpoint", test: (it) => isOpen(it) && out(it, "blocks").some((t) => t.kind === "checkpoint") },
  };
  function answer(key) { return shown(PMO.DATA.items.filter(QUESTIONS[key].test), false).toSorted((a, b) => prio(a) - prio(b) || a.pos - b.pos); }
  function ask(root) {
    const key = QUESTIONS[state.view] ? state.view : "p1", rows = answer(key);
    head(root, QUESTIONS[key].title);
    root.appendChild(rows.length ? h("div", null, rows.map((it) => row(it, { lead: it.kind, note: it.summary }))) : empty("Nothing matches. That is good news."));
  }

  /* ---- Search: every word must be in the title, the summary or the body ---- */
  function text(it) { if (it.lc === undefined) { it.lc = (it.title + "\n" + it.summary + "\n" + it.body + "\n" + it.id).toLowerCase(); } return it.lc; }
  function around(it, word) {
    const at = it.body.toLowerCase().indexOf(word);
    if (it.summary || at < 0) { return it.summary; }
    return (at > 30 ? "…" : "") + it.body.slice(Math.max(0, at - 30), at + 90).replace(/\s+/g, " ");
  }
  function search(root) {
    const words = state.q.toLowerCase().split(/\s+/).filter(Boolean);
    const hits = words.length ? PMO.DATA.items.filter((it) => words.every((w) => text(it).indexOf(w) >= 0)) : [];
    head(root, words.length ? plural(hits.length, "item", "items") + " for “" + state.q + "”" : "Search");
    if (!hits.length) { root.appendChild(empty(words.length ? "No title, summary or body has these words. Try fewer words." : "Type in the search box to look through every title, summary and body.")); return; }
    P.kinds.forEach((k) => {
      const rows = hits.filter((it) => it.kind === k.name);
      if (rows.length) { root.appendChild(group(k.name, rows.map((it) => row(it, { note: around(it, words[0]) })))); }
    });
  }

  Object.assign(PMO, { QUESTIONS, answer, progress, blockers });
  Object.assign(PMO.panels, {
    roadmap: { render: roadmap, pick: () => (PMO.current() || {}).id },
    features: { render: features, wide: () => state.view === "board" || state.view === "matrix" },
    issues: { render: issues, wide: () => state.view === "board" },
    ask: { render: ask },
    search: { render: search },
  });
})();
