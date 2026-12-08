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
      return { n, cls: "st-" + s.name, mark: statusIcon(s.name), pick: "status." + s.name, title: n + " at " + s.name };
    });
  }

  /* ---- what the panels of work share: the bar with its views and tools, and the list or the board under it ---- */
  // A board has a column for each group, so a tree is no choice there, and neither is no group at all.
  const COLUMNS = ["status", "priority", "type", "checkpoint", "effort", "tag"];
  function work(root, list) {
    const view = list.views.indexOf(state.view) < 0 ? "list" : state.view, fields = { list: list.fields, board: COLUMNS.filter((f) => list.fields.indexOf(f) >= 0), matrix: [] }[view], by = PMO.groupBy(fields);
    bar(root, list.views, view !== "matrix", PMO.tools(list.all, fields));
    ({ list: () => (by === "tree" ? featureList(root) : PMO.grouped(root, list)), board: () => PMO.board(root, list.all, by), matrix: () => PMO.matrix(root) })[view]();
  }
  // The name of the groups, for the contents.
  function groupName(usual) { return () => PMO.FIELDS[PMO.FIELDS[state.group] ? state.group : usual].many; }

  /* ---- Features: the tree of what the project does. What is put away leaves the tree for a block that starts shut. ---- */
  function hasOpen(it) { return isOpen(it) || (kids[it.id] || []).some(hasOpen); }
  // A feature that the filter leaves out stays, quieter, while one under it passes: it says where that one belongs.
  function passes(it) { return PMO.keeps(it) && (!PMO.openOnly() || isOpen(it)); }
  function holds(it) { return passes(it) || (kids[it.id] || []).some((k) => k.kind === "feature" && !isAway(k) && holds(k)); }
  function openWorkFirst(items) { return PMO.sorts().length ? PMO.ordered(items) : items.toSorted((a, b) => hasOpen(b) - hasOpen(a) || a.pos - b.pos); }
  function subFeatures(it) { return openWorkFirst((kids[it.id] || []).filter((k) => k.kind === "feature")); }
  function branch(it, depth) {
    if (isAway(it) || !holds(it)) { return []; }
    const own = row(it, { depth: depth, note: it.summary, cls: passes(it) ? "" : "is-context" }), under = subFeatures(it).flatMap((k) => branch(k, depth + 1));
    if (depth === 1 && under.length) { place(own, { name: PMO.ticks(it.title), sub: true }); }
    return [own].concat(under);
  }
  // The features put away under an item. Such a feature takes what is under it along.
  function awayUnder(it) { return subFeatures(it).flatMap((k) => (isAway(k) ? [k] : awayUnder(k))); }
  function featureGroup(top) {
    const subs = subFeatures(top).filter((k) => !isAway(k));
    const mark = () => (subs.length ? ring(verified(subs), subs.length, SMALL, verified(subs) + " of " + subs.length + " verified") : statusIcon(top.status));
    const gone = PMO.openOnly() ? [] : awayUnder(top).filter(PMO.keeps), rows = subs.flatMap((k) => branch(k, 1));
    const box = h("section", { class: "tree" }, parent(top, { lead: mark(), note: top.summary }),
      PMO.isFolded(top.id) ? null : [rows, awayBlocks(top.id, gone, (k) => row(k, { depth: 1, note: k.summary }), { cls: "head-block head-in" })]);
    return place(box, { mark: mark(), name: PMO.ticks(top.title), count: rows.length, done: !hasOpen(top) });
  }
  function featureList(root) {
    const tops = ofKind("feature").filter((f) => !PMO.byId[f.parent] || PMO.byId[f.parent].kind !== "feature");
    const live = tops.filter((t) => !isAway(t) && holds(t)), gone = PMO.openOnly() ? [] : tops.filter((t) => isAway(t) && PMO.keeps(t));
    if (!live.length && !gone.length) { root.appendChild(PMO.nothing()); return; }
    add(root, [openWorkFirst(live).map(featureGroup), awayBlocks("features", gone, (t) => row(t, { note: t.summary }))]);
  }
  function featuresSaid(all) {
    const open = all.filter(isOpen);
    return verified(all) + " of " + plural(all.length, "feature is", "features are") + " verified." + (open.length ? " " + plural(open.length, "is", "are") + " open: " + byStage(open) + "." : "");
  }
  function features(root) {
    const all = ofKind("feature");
    if (!all.length) { root.appendChild(empty("This project has no feature yet.")); return; }
    meter(root, featuresSaid(all), stageSegs(all));
    work(root, { key: "features", all, views: ["list", "board", "matrix"], fields: ["tree", "status", "priority", "type", "checkpoint", "effort", "tag", "none"], toRow: (it, said) => row(it, { note: it.summary, said }) });
  }

  /* ---- Tasks: the work a delivery needs that is neither a feature nor an issue, under the checkpoint that needs it ---- */
  function tasks(root) {
    const all = ofKind("task");
    if (!all.length) { root.appendChild(empty("This project has no task yet. A task is work that a delivery needs, such as a CI run, an end-to-end test or an eval.")); return; }
    meter(root, verified(all) + " of " + plural(all.length, "task is", "tasks are") + " verified.", stageSegs(all));
    work(root, { key: "tasks", all, views: ["list", "board"], fields: ["checkpoint", "status", "priority", "effort", "tag", "none"], toRow: (it, said) => row(it, { note: it.summary, said }) });
  }

  /* ---- Issues: the open problems, by class and the worst first. A discussion waits for a person, so it leads. What is closed follows, and what is put away starts shut. ---- */
  // An issue that blocks something says what, unless it stands under the checkpoint that it blocks.
  function issueRow(it, said) {
    const blocks = out(it, "blocks").filter((t) => said !== "checkpoint" || t.kind !== said).map((t) => h("span", { class: "row-rel" }, h("span", null, "blocks ", PMO.kindWord(t), PMO.ticks(t.title))));
    return row(it, { note: it.summary, meta: blocks, said });
  }
  function issuesSaid(open) {
    const urgent = open.filter((it) => prio(it) <= 1).length, blocking = open.filter((it) => out(it, "blocks").length).length;
    if (!open.length) { return "No issue and no bug is open."; }
    return plural(open.length, "issue or bug is", "issues and bugs are") + " open. " + urgent + " at P0 or P1, and " + plural(blocking, "blocks", "block") + " a checkpoint.";
  }
  // The open ones by priority, and the closed ones by how they closed.
  function issueSegs(all) {
    const open = all.filter(isOpen), bare = open.filter((it) => !it.priority).length;
    const byPrio = P.priorities.map((p) => {
      const n = open.filter((it) => it.priority === p).length;
      return { n, cls: "pr-" + p.toLowerCase(), mark: prioMark(p), pick: "priority." + p, title: n + " open at " + p };
    });
    return byPrio.concat([{ n: bare, cls: "is-quiet", mark: PMO.noPrio(), pick: "priority.", title: bare + " open with no priority" }], stageSegs(all.filter((it) => !isOpen(it))));
  }
  function issues(root) {
    const all = ofKind("issue", "bug");
    if (!all.length) { root.appendChild(empty("No issue and no bug is recorded.")); return; }
    meter(root, issuesSaid(all.filter(isOpen)), issueSegs(all));
    work(root, { key: "issues", all, views: ["list", "board"], fields: ["type", "priority", "status", "checkpoint", "effort", "tag", "none"], usual: ["priority"], toRow: issueRow });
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
    features: { render: features, contents: groupName("tree") },
    tasks: { render: tasks, contents: groupName("checkpoint") },
    issues: { render: issues, contents: groupName("type") },
    search: { render: search, contents: "Found" },
  });
})();
