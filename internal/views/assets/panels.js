// The panels that list work: the features, the tasks, the issues and the search. The roadmap is in road.js.
(function () {
  "use strict";
  const {
    h,
    add,
    state,
    isOpen,
    isAway,
    prio,
    ofKind,
    out,
    openFirst,
    byStage,
    kids,
    P,
    t,
    tp,
    tk,
  } = PMO;
  const { row, parent, block, awayBlocks, statusIcon, ring, lead, meter, bar, head, empty, place } =
    PMO;
  // BEFORE and AFTER are how much of a body the search shows around the word it found.
  const SMALL = 16, BEFORE = 30, AFTER = 120, DOCS = ["doc", "page", "lead", "section"];

  function verified(items) { return items.filter((it) => it.status === "verified").length; }
  // One part of the bar for each stage. A stage that holds nothing gets no part.
  function stageSegs(all) {
    return P.statuses.map((s) => ({ name: s.name, items: all.filter((it) => it.status === s.name) })).map(({ name, items }) => ({ items, cls: "st-" + name, title: t("summary.at_stage", "{n} at {stage}", { n: items.length, stage: tk("status", name) }) }));
  }

  /* ---- what the panels of work share: the bar and its keys, the ways to look, and the list or the board under them ---- */
  // list: said and segs for the bar, views, by (the field that groups the list at first), and what a list in groups needs.
  // named: what the groups on the page are called, for the contents.
  let named = "";
  function work(root, list) {
    const { all } = list, view = list.views.indexOf(state.view) < 0 ? "list" : state.view, groups = PMO.groupBy(all, view === "board" ? "status" : list.by), by = groups.now;
    named = PMO.FIELDS[by].many;
    meter(root, list.said, list.segs, PMO.keys(all));
    bar(root, list.views, view !== "matrix", view === "matrix" ? null : PMO.tools(all, groups));
    ({ list: () => (by === "tree" ? featureList(root) : PMO.grouped(root, by, list)), board: () => PMO.board(root, all, by), matrix: () => PMO.matrix(root) })[view]();
  }
  function groupName() { return named; }

  /* ---- Features: the tree of what the project does. What is put away leaves the tree for a block that starts shut. ---- */
  function hasOpen(it) { return isOpen(it) || (kids[it.id] || []).some(hasOpen); }
  // A feature that the filter leaves out stays, quieter, while one under it passes: it says where that one belongs.
  function passes(it) { return PMO.keeps(it) && (!PMO.openOnly() || isOpen(it)); }
  function holds(it) { return passes(it) || (kids[it.id] || []).some((k) => k.kind === "feature" && !isAway(k) && holds(k)); }
  function openWorkFirst(items) { return PMO.sorted() ? PMO.ordered(items) : items.toSorted((a, b) => hasOpen(b) - hasOpen(a) || a.pos - b.pos); }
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
    // A group that is verified shows it as every other item does. A ring says how much of an open one is done.
    const mark = () => (isOpen(top) && subs.length ? ring(verified(subs), subs.length, SMALL, t("summary.of_verified", "{done} of {total} verified", { done: verified(subs), total: subs.length })) : statusIcon(top.status));
    const gone = PMO.openOnly() ? [] : awayUnder(top).filter(PMO.keeps), rows = subs.flatMap((k) => branch(k, 2));
    const box = h("section", { class: "tree" }, parent(top, { lead: mark(), note: top.summary }),
      PMO.isFolded(top.id) ? null : [rows, awayBlocks(top.id, gone, (k) => row(k, { depth: 2, note: k.summary }), { cls: "head-block head-in" })]);
    return place(box, { mark: mark(), name: PMO.ticks(top.title), count: rows.length, done: !hasOpen(top) });
  }
  // Completed features that hold no other and stand in no group: one group for all of them, so that the contents name groups alone.
  function loneFeatures(tops) {
    const name = t("features.no_group", "No group"), rows = tops.flatMap((k) => branch(k, 1));
    return rows.length ? place(h("section", { class: "tree" }, h("div", { class: "row is-parent is-quiet" }, statusIcon(""), PMO.titled(h("span", { class: "row-title", text: name }))), rows),
      { mark: statusIcon(""), name, count: rows.length, done: true }) : null;
  }
  function inGroup(top) { return (kids[top.id] || []).some((k) => k.kind === "feature"); }
  function featureList(root) {
    const tops = ofKind("feature").filter(
      (f) => !PMO.byId[f.parent] || PMO.byId[f.parent].kind !== "feature",
    );
    const live = tops.filter((top) => !isAway(top) && holds(top)),
      gone = PMO.openOnly() ? [] : tops.filter((top) => isAway(top) && PMO.keeps(top));
    if (!live.length && !gone.length) {
      root.appendChild(PMO.nothing());
      return;
    }
    const groups = openWorkFirst(live.filter(inGroup)), lone = openWorkFirst(live.filter((top) => !inGroup(top)));
    add(root, [
      (groups.length ? lone.filter(isOpen) : lone).flatMap((k) => branch(k, 1)),
      groups.map(featureGroup),
      groups.length ? loneFeatures(lone.filter((top) => !isOpen(top))) : null,
      awayBlocks("features", gone, (top) => row(top, { note: top.summary })),
    ]);
  }
  function featuresSaid(all) {
    const open = all.filter(isOpen), base = tp("features.verified", all.length, "{done} of {n} feature is verified.", "{done} of {n} features are verified.", { done: verified(all) });
    return open.length ? base + " " + tp("features.open", open.length, "{n} is open: {stages}.", "{n} are open: {stages}.", { stages: byStage(open) }) : base;
  }
  // What a story covers stands under it, the screens in the order of its steps and then the features. The kind is said once for each.
  function storyRow(it) {
    const covered = PMO.coverEdges(it).map((e) => e.item), kinds = ["screen", "feature"].map((kind) => ({ kind, items: covered.filter((dst) => dst.kind === kind) })).filter((k) => k.items.length);
    const target = (dst) => h("a", { class: "story-target", href: PMO.hashFor({ id: dst.id }), "data-peek": dst.id }, PMO.moduleWord(dst), PMO.ticks(dst.title));
    return h("div", { class: "story-row" }, row(it, { note: it.summary }), kinds.length ? h("dl", { class: "story-targets" }, kinds.map(({ kind, items }) =>
      [h("dt", { class: "story-kind", text: PMO.kindMany(kind) }), h("dd", { class: "story-covers" }, items.map(target))])) : null);
  }
  function stories(root, items, views) {
    bar(root, views, true);
    const shown = items.filter((it) => !PMO.openOnly() || isOpen(it));
    if (!shown.length) { root.appendChild(PMO.nothing()); return; }
    const active = shown.filter((it) => !isAway(it) && it.status !== "halted" && it.status !== "on-hold");
    const halted = shown.filter((it) => it.status === "halted");
    const held = shown.filter((it) => it.status === "on-hold");
    add(root, [openFirst(active).map(storyRow),
      block("stories:halted", statusIcon("halted"), halted.map(storyRow), { one: t("block.halted", "halted"), cls: "head-block st-halted" }),
      block("stories:on-hold", statusIcon("on-hold"), held.map(storyRow), { one: t("block.on_hold", "on hold"), cls: "head-block" }),
      awayBlocks("stories", shown, storyRow)]);
  }
  function features(root) {
    const all = ofKind("feature"), userStories = ofKind("story"), views = ["list", "board", "matrix"];
    if (userStories.length) {
      views.push("stories");
      if (state.view === "stories") { stories(root, userStories, views); return; }
    }
    if (!all.length) {
      if (userStories.length) { bar(root, views, false); }
      root.appendChild(empty(t("empty.features", "This project has no feature yet.")));
      return;
    }
    work(root, { key: "features", all, said: featuresSaid(all), segs: stageSegs(all), views, by: "tree", toRow: (it, said) => row(it, { note: it.summary, said }) });
  }

  /* ---- Tasks: the work a delivery needs that is neither a feature nor an issue, under the checkpoint that needs it ---- */
  function tasks(root) {
    const all = ofKind("task");
    if (!all.length) { root.appendChild(empty(t("empty.tasks", "This project has no task yet. A task is work that a delivery needs, such as a CI run, an end-to-end test or an eval."))); return; }
    const done = tp("tasks.verified", all.length, "{done} of {n} task is verified.", "{done} of {n} tasks are verified.", { done: verified(all) });
    work(root, { key: "tasks", all, said: done, segs: stageSegs(all), views: ["list", "board"], by: "checkpoint", toRow: (it, said) => row(it, { note: it.summary, said }) });
  }

  /* ---- Issues: the open problems, by class and the worst first. A discussion waits for a person, so it leads. What is closed follows, and what is put away starts shut. ---- */
  // An issue that blocks something says what, unless the list stands it under the checkpoint that it blocks.
  function issueRow(it, said) {
    const blocks = out(it, "blocks").filter((dst) => said !== "checkpoint" || !(it.checkpoints || []).includes(dst.id)).map((it2) => h("span", { class: "row-rel" }, h("span", null, t("rel.blocks", "blocks "), PMO.kindWord(it2), PMO.ticks(it2.title))));
    return row(it, { note: it.summary, ties: blocks, said });
  }
  function issuesSaid(open) {
    const urgent = open.filter((it) => prio(it) <= 1).length, blocking = open.filter((it) => out(it, "blocks").length).length;
    if (!open.length) { return t("issues.none_open", "No issue and no bug is open."); }
    return tp("issues.open", open.length, "{n} issue or bug is open.", "{n} issues and bugs are open.") + " " +
      t("issues.urgent", "{n} at P0 or P1", { n: urgent }) + ", " +
      tp("issues.blocking", blocking, "and {n} blocks a checkpoint.", "and {n} block a checkpoint.");
  }
  // The open ones by priority, and the closed ones by how they closed.
  function issueSegs(all) {
    const open = all.filter(isOpen);
    return P.priorities.concat([""]).map((p) => ({ p, items: open.filter((it) => it.priority === p) })).map(({ p, items }) => ({ items, cls: p ? "pr-" + p.toLowerCase() : "is-quiet", title: t("issues.at_priority", "{n} open at {priority}", { n: items.length, priority: p || t("priority.none", "no priority") }) }))
      .concat(stageSegs(all.filter((it) => !isOpen(it))));
  }
  function issues(root) {
    const all = ofKind("issue", "bug");
    if (!all.length) { root.appendChild(empty(t("empty.issues", "No issue and no bug is recorded."))); return; }
    work(root, { key: "issues", all, said: issuesSaid(all.filter(isOpen)), segs: issueSegs(all), views: ["list", "board"], by: "type", usual: ["priority"], toRow: issueRow });
  }

  /* ---- Search: every word must be in the title, the summary, the body, the note or the ID ---- */
  function haystack(it) { if (it.lc === undefined) { it.lc = (it.title + "\n" + it.summary + "\n" + it.body + "\n" + (it.note || "") + "\n" + it.id + "\n" + it.tags.map((tag) => "#" + tag).join(" ")).toLowerCase(); } return it.lc; }
  function around(it, word) {
    if (it.summary) { return it.summary; }
    const src = it.body.toLowerCase().indexOf(word) >= 0 ? it.body : (it.note || "");
    const at = src.toLowerCase().indexOf(word);
    if (at < 0) { return it.summary; }
    let start = Math.max(0, at - BEFORE);
    if (start > 0) {
      const sp = src.indexOf(" ", start);
      if (sp >= 0 && sp <= at) { start = sp + 1; }
    }
    return (start ? "…" : "") + PMO.plain(src.slice(start, at + AFTER));
  }
  // A section says which doc it is in.
  function found(it, words) {
    const doc = it.kind === "section" ? PMO.docOf(it) : null;
    return row(it, { lead: PMO.leadOf(it), note: around(it, words[0]), meta: doc ? h("span", { text: doc.path.split("/").pop() }) : null });
  }
  function searchGroup(k, hits, byTitle, words) {
    const rows = openFirst(hits.filter((it) => it.kind === k)).toSorted(
      (a, b) => byTitle(b) - byTitle(a),
    );
    if (!rows.length) {
      return null;
    }
    const name = PMO.kindName({ kind: k }), manyName = PMO.kindMany(k);
    const capMany = tk("kind_cap_many", k, manyName[0].toUpperCase() + manyName.slice(1));
    return [
      place(head(rows.length + " " + (rows.length === 1 ? name : manyName)), {
        name: capMany,
        count: rows.length,
      }),
      rows.map((it) => found(it, words)),
    ];
  }
  function search(root) {
    const words = state.q.toLowerCase().split(/\s+/).filter(Boolean);
    const hits = words.length
      ? PMO.DATA.items.filter((it) => words.every((w) => haystack(it).indexOf(w) >= 0))
      : [];
    if (!words.length) {
      lead(
        root,
        t("search.prompt", "Search every title, summary, body and #tag."),
        t("search.hint", "Type in the box above."),
      );
      return;
    }
    if (!hits.length) {
      lead(
        root,
        t("search.none", "Nothing mentions “{query}”.", { query: state.q }),
        t("search.fewer", "Try fewer words."),
      );
      return;
    }
    lead(
      root,
      tp(
        "search.hits",
        hits.length,
        "{n} item mentions “{query}”.",
        "{n} items mention “{query}”.",
        { query: state.q },
      ),
    );
    const byTitle = (it) => words.every((w) => it.title.toLowerCase().indexOf(w) >= 0),
      kinds = P.kinds.map((k) => k.name);
    kinds
      .filter((k) => DOCS.indexOf(k) < 0)
      .concat(DOCS)
      .forEach((k) => add(root, searchGroup(k, hits, byTitle, words)));
  }

  PMO.verified = verified;
  Object.assign(PMO.panels, {
    features: { render: features, contents: groupName },
    tasks: { render: tasks, contents: groupName },
    issues: { render: issues, contents: groupName },
    search: { render: search, contents: () => t("contents.found", "Found") },
  });
})();
