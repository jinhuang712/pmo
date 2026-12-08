// The panels that list work: the features, the tasks, the issues and the search. The roadmap is in road.js.
(function () {
  "use strict";
  const { h, add, state, isClosed, isOpen, isAway, prio, ofKind, out, into, openFirst, plural, byStage, kids, P } = PMO;
  const { row, parent, block, awayBlocks, icon, statusIcon, prioMark, ring, lead, meter, bar, head, empty, place } = PMO;
  // BEFORE and AFTER are how much of a body the search shows around the word it found.
  const SMALL = 16, BEFORE = 30, AFTER = 120, DOCS = ["doc", "page", "lead", "section"];

  function verified(items) { return items.filter((it) => it.status === "verified").length; }
  // One part of the bar for each stage. A stage that holds nothing gets no part.
  function stageSegs(items) {
    return P.statuses.map((s) => {
      const n = items.filter((it) => it.status === s.name).length;
      return { n, cls: "st-" + s.name, mark: statusIcon(s.name), title: n + " at " + s.name };
    });
  }

  /* ---- Features: the tree of what the project does. What is put away leaves the tree for a block that starts shut. ---- */
  function hasOpen(it) { return isOpen(it) || (kids[it.id] || []).some(hasOpen); }
  function openWorkFirst(items) { return items.toSorted((a, b) => hasOpen(b) - hasOpen(a) || a.pos - b.pos); }
  function subFeatures(it) { return openWorkFirst((kids[it.id] || []).filter((k) => k.kind === "feature")); }
  function branch(it, depth, hide) {
    if (isAway(it) || (hide && !hasOpen(it))) { return []; }
    const own = row(it, { depth: depth, note: it.summary }), under = subFeatures(it).flatMap((k) => branch(k, depth + 1, hide));
    if (depth === 1 && under.length) { place(own, { name: PMO.ticks(it.title), sub: true }); }
    return [own].concat(under);
  }
  // The features put away under an item. Such a feature takes what is under it along.
  function awayUnder(it) { return subFeatures(it).flatMap((k) => (isAway(k) ? [k] : awayUnder(k))); }
  function featureGroup(top, hide) {
    const subs = subFeatures(top).filter((k) => !isAway(k));
    const mark = () => (subs.length ? ring(verified(subs), subs.length, SMALL, verified(subs) + " of " + subs.length + " verified") : statusIcon(top.status));
    const gone = hide ? [] : awayUnder(top), rows = subs.flatMap((k) => branch(k, 1, hide));
    const box = h("section", { class: "tree" }, parent(top, { lead: mark(), note: top.summary }),
      PMO.isFolded(top.id) ? null : [rows, awayBlocks(top.id, gone, (k) => row(k, { depth: 1, note: k.summary }), { cls: "head-block head-in" })]);
    return place(box, { mark: mark(), name: PMO.ticks(top.title), count: rows.length, done: !hasOpen(top) });
  }
  function featureList(root) {
    const hide = PMO.openOnly(), tops = ofKind("feature").filter((f) => !PMO.byId[f.parent] || PMO.byId[f.parent].kind !== "feature");
    const live = tops.filter((t) => !isAway(t) && (!hide || hasOpen(t))), gone = hide ? [] : tops.filter(isAway);
    if (!live.length && !gone.length) { root.appendChild(empty("Every feature is verified.")); return; }
    add(root, [openWorkFirst(live).map((t) => featureGroup(t, hide)), awayBlocks("features", gone, (t) => row(t, { note: t.summary }))]);
  }
  function featuresSaid(all) {
    const open = all.filter(isOpen);
    return verified(all) + " of " + plural(all.length, "feature is", "features are") + " verified." + (open.length ? " " + plural(open.length, "is", "are") + " open: " + byStage(open) + "." : "");
  }
  function features(root) {
    const all = ofKind("feature"), view = state.view || "list";
    if (!all.length) { root.appendChild(empty("This project has no feature yet.")); return; }
    meter(root, featuresSaid(all), stageSegs(all));
    bar(root, ["list", "board", "matrix"], view !== "matrix");
    ({ list: featureList, board: (r) => PMO.board(r, ["feature"]), matrix: PMO.matrix })[view](root);
  }

  /* ---- Tasks: the work a delivery needs that is neither a feature nor an issue, under the checkpoint that needs it ---- */
  function taskList(root, all) {
    const hide = PMO.openOnly(), shown = all.filter((t) => !isAway(t) && (!hide || isOpen(t))), owner = (t) => into(t, "delivers")[0];
    openFirst(ofKind("checkpoint")).concat([undefined]).forEach((cp) => {
      const rows = openFirst(shown.filter((t) => owner(t) === cp));
      if (!rows.length) { return; }
      const line = head(cp ? [PMO.markOf(cp), h("span", null, PMO.kindWord(cp), PMO.ticks(cp.title))] : "No checkpoint");
      place(line, { mark: cp ? PMO.markOf(cp) : statusIcon(""), name: cp ? PMO.ticks(cp.title) : "No checkpoint", count: rows.length, done: !!cp && !isOpen(cp) });
      add(root, [line, rows.map((t) => row(t, { note: t.summary }))]);
    });
    if (!hide) { add(root, awayBlocks("tasks", all, (t) => row(t, { note: t.summary }))); }
  }
  function tasks(root) {
    const all = ofKind("task");
    if (!all.length) { root.appendChild(empty("This project has no task yet. A task is work that a delivery needs, such as a CI run, an end-to-end test or an eval.")); return; }
    meter(root, verified(all) + " of " + plural(all.length, "task is", "tasks are") + " verified.", stageSegs(all));
    bar(root, ["list", "board"], true);
    if (state.view === "board") { PMO.board(root, ["task"]); } else { taskList(root, all); }
  }

  /* ---- Issues: the open problems by class or by priority, the worst first. What is closed follows, and what is put away starts shut. ---- */
  // A discussion waits for a person, so it comes first. A group says the class or the priority of its rows, and a row says the other.
  const CLASSES = ["discussion", "bug", "todo"];
  // An issue that blocks something says what.
  function issueRow(it, said) {
    const blocks = out(it, "blocks").map((t) => h("span", { class: "row-rel" }, h("span", null, "blocks ", PMO.kindWord(t), PMO.ticks(t.title))));
    return row(it, { note: it.summary, meta: blocks, said });
  }
  function issueList(root, all) {
    const open = all.filter(isOpen), done = all.filter((it) => isClosed(it.status) && !isAway(it));
    const said = state.view === "priority" ? "prio" : "type", toRow = (it) => issueRow(it, said);
    const group = (rows, mark, name) => { if (rows.length) { add(root, [place(head([mark(), name]), { mark: mark(), name, count: rows.length }), rows.map(toRow)]); } };
    if (said === "prio") {
      P.priorities.concat([""]).forEach((p) => group(open.filter((it) => it.priority === p), () => (p ? prioMark(p) : noPrio()), p || "No priority"));
    } else {
      CLASSES.forEach((c) => group(open.filter((it) => PMO.classOf(it) === c).toSorted((a, b) => prio(a) - prio(b) || a.pos - b.pos), () => icon(c, { title: c, cls: "is-quiet" }), c[0].toUpperCase() + c.slice(1)));
    }
    if (PMO.openOnly()) { return; }
    add(root, [block("issues:closed", statusIcon("verified"), done.map(toRow), { one: "verified" }), awayBlocks("issues", all, toRow)]);
  }
  function issuesSaid(open) {
    const urgent = open.filter((it) => prio(it) <= 1).length, blocking = open.filter((it) => out(it, "blocks").length).length;
    if (!open.length) { return "No issue and no bug is open."; }
    return plural(open.length, "issue or bug is", "issues and bugs are") + " open. " + urgent + " at P0 or P1, and " + plural(blocking, "blocks", "block") + " a checkpoint.";
  }
  function noPrio() { return icon("p9", { title: "no priority", cls: "is-quiet" }); }
  // The open ones by priority, and the closed ones by how they closed.
  function issueSegs(all) {
    const open = all.filter(isOpen), bare = open.filter((it) => !it.priority).length;
    const byPrio = P.priorities.map((p) => {
      const n = open.filter((it) => it.priority === p).length;
      return { n, cls: "pr-" + p.toLowerCase(), mark: prioMark(p), title: n + " open at " + p };
    });
    return byPrio.concat([{ n: bare, cls: "is-quiet", mark: noPrio(), title: bare + " open with no priority" }], stageSegs(all.filter((it) => !isOpen(it))));
  }
  function issues(root) {
    const all = ofKind("issue", "bug"), view = state.view || "list";
    if (!all.length) { root.appendChild(empty("No issue and no bug is recorded.")); return; }
    meter(root, issuesSaid(all.filter(isOpen)), issueSegs(all));
    bar(root, ["list", "priority", "board"], true);
    if (view === "board") { PMO.board(root, ["issue", "bug"]); } else { issueList(root, all); }
  }

  /* ---- Search: every word must be in the title, the summary, the body or the ID ---- */
  function haystack(it) { if (it.lc === undefined) { it.lc = (it.title + "\n" + it.summary + "\n" + it.body + "\n" + it.id + "\n" + it.tags.map((t) => "#" + t).join(" ")).toLowerCase(); } return it.lc; }
  function around(it, word) {
    const at = it.body.toLowerCase().indexOf(word);
    if (it.summary || at < 0) { return it.summary; }
    const start = at > BEFORE ? it.body.indexOf(" ", at - BEFORE) + 1 : 0;
    return (start ? "…" : "") + PMO.plain(it.body.slice(Math.min(start, at), at + AFTER));
  }
  // A section says which doc it is in.
  function found(it, words) {
    const doc = it.kind === "section" ? PMO.docOf(it) : null;
    return row(it, { lead: PMO.leadOf(it), note: around(it, words[0]), meta: doc ? h("span", { text: doc.path.split("/").pop() }) : null });
  }
  function search(root) {
    const words = state.q.toLowerCase().split(/\s+/).filter(Boolean);
    const hits = words.length ? PMO.DATA.items.filter((it) => words.every((w) => haystack(it).indexOf(w) >= 0)) : [];
    if (!words.length) { lead(root, "Search every title, summary, body and #tag.", "Type in the box above."); return; }
    if (!hits.length) { lead(root, "Nothing mentions “" + state.q + "”.", "Try fewer words."); return; }
    lead(root, plural(hits.length, "item mentions", "items mention") + " “" + state.q + "”.");
    const named = (it) => words.every((w) => it.title.toLowerCase().indexOf(w) >= 0), kinds = P.kinds.map((k) => k.name);
    kinds.filter((k) => DOCS.indexOf(k) < 0).concat(DOCS).forEach((k) => {
      const rows = openFirst(hits.filter((it) => it.kind === k)).toSorted((a, b) => named(b) - named(a));
      const name = k === "taskset" ? "task set" : k;
      if (rows.length) { add(root, [place(head(plural(rows.length, name, name + "s")), { name: name[0].toUpperCase() + name.slice(1) + "s", count: rows.length }), rows.map((it) => found(it, words))]); }
    });
  }

  PMO.verified = verified;
  Object.assign(PMO.panels, {
    features: { render: features, contents: "Feature groups" },
    tasks: { render: tasks, contents: "Checkpoints" },
    issues: { render: issues, get contents() { return state.view === "priority" ? "Priorities" : "Classes"; } },
    search: { render: search, contents: "Found" },
  });
})();
