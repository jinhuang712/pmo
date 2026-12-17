// The board and the matrix, which the panels of work share, and the docs.
(function () {
  "use strict";
  const { DATA, MODULES, h, add, state, hashFor, isOpen, isClosed, isAway, ofKind, kids, P, t, tp, tk } = PMO;
  const { empty, ticks, statusIcon, icon, ring } = PMO;

  /* ---- Board: one column for each stage, headed by its symbol. The column says the stage, so a tile is a title and what else is worth a symbol. ---- */
  // by: the field of the columns. A tile shows its stage where the columns say something else. Three symbols stand over its title, since beside it they would leave no room.
  function tile(it, by) {
    const f = PMO.FIELDS[by];
    return h("a", { class: "tile" + (isClosed(it.status) ? " is-done" : "") + (f.word ? " is-tall" : ""), href: hashFor({ id: it.id }), "data-id": it.id },
      PMO.labels(it, f.said), by === "status" ? null : h("span", { class: "slot" }, statusIcon(it.status)), h("span", { class: "tile-title" }, ticks(it.title)));
  }
  // The columns follow the stages, so the open ones come first and the closed ones last and quiet. A column of what is put away starts shut.
  function column(s, rows) {
    const key = "board:" + s.name, shuts = PMO.isAway({ status: s.name }) && rows.length > 0;
    return h("section", { class: "col" + (rows.length ? "" : " is-bare") },
      h("h2", { class: "col-head" + (s.closed ? " is-quiet" : "") }, statusIcon(s.name), h("span", { class: "col-count", text: rows.length || "" }), shuts ? PMO.arrow(key, true) : null),
      shuts && PMO.isFolded(key, true) ? null : rows.map((it) => tile(it, "status")));
  }
  // A column for each group of another field. What is closed has no priority and waits for nobody, so there it has a column of its own.
  function columns(items, by) {
    const f = PMO.FIELDS[by], live = items.filter((it) => !PMO.isAway(it)), col = (head, rows) => h("section", { class: "col" }, h("h2", { class: "col-head" }, head, h("span", { class: "col-count", text: rows.length })), PMO.ordered(rows, ["priority"]).map((it) => tile(it, by)));
    const done = f.apart ? live.filter((it) => !isOpen(it)) : [];
    return PMO.groupsOf(by, f.apart ? live.filter(isOpen) : live).map((g) => col([f.mark(g.key), f.word ? h("span", { class: "col-name fades" }, f.name(g.key)) : null], g.rows)).concat(done.length ? [col(statusIcon("verified"), done)] : []);
  }
  function board(root, all, by) {
    const hide = PMO.openOnly(), items = all.filter((it) => PMO.keeps(it) && (!hide || isOpen(it)));
    if (!items.length) { root.appendChild(PMO.nothing()); return; }
    if (by !== "status") { root.appendChild(h("div", { class: "board" }, columns(items, by))); return; }
    // A state beside the main line gets a column only while something is in it.
    const at = (s) => PMO.ordered(items.filter((it) => it.status === s.name), ["priority"]);
    const cols = P.statuses.filter((s) => !(hide && s.closed) && (!s.side || at(s).length)).map((s) => column(s, at(s)));
    root.appendChild(h("div", { class: "board" }, cols));
  }

  /* ---- Matrix: what an open feature is worth against how large it is ---- */
  function cell(rows, cls, effort) {
    return h("td", { class: "matrix-cell" }, rows.filter((it) => (it.class || P.plainClass) === cls && it.effort === effort).map((it) => tile(it, "type")));
  }
  function matrix(root) {
    const isGroup = (it) => (kids[it.id] || []).some((k) => P.classKinds.includes(k.kind));
    const rows = ofKind(...P.classKinds).filter((it) => isOpen(it) && !isGroup(it) && PMO.keeps(it)), rated = rows.filter((it) => it.effort);
    if (!rated.length) {
      root.appendChild(empty(tp("matrix.none_rated", rows.length, "None of the {n} open feature has an effort, so there is nothing to weigh yet.", "None of the {n} open features has an effort, so there is nothing to weigh yet.")));
      return;
    }
    const th = (text) => h("th", { class: "matrix-head", text: text });
    root.appendChild(h("table", { class: "matrix" },
      h("thead", null, h("tr", null, th(""), P.efforts.map((e) => th(tk("effort", e, e))))),
      h("tbody", null, P.classes.map((c) => h("tr", null, th(tk("type", c, c)), P.efforts.map((e) => cell(rated, c, e)))))));
    if (rated.length < rows.length) { root.appendChild(h("p", { class: "aside aside-after", text: tp("matrix.left_out", rows.length - rated.length, "{n} open feature without an effort is left out.", "{n} open features without an effort are left out.") })); }
  }

  /* ---- Docs: the docs of the project by folder, and the sections of the one that is read. They look like the contents of the other panels. ---- */
  // INDENT is where the name of a doc starts, and STEP how far each level under it goes in.
  const INDENT = 24, STEP = 16;
  function tocLine(it, depth, cls) {
    const name = h("span", { class: "toc-name" }, ticks(it.title));
    return h("a", { class: "toc toc-item" + (cls || ""), href: hashFor({ id: it.id }), "data-id": it.id, title: name.textContent, style: depth ? "padding-left:" + (INDENT + STEP * depth) + "px" : null },
      depth ? h("span", { class: "toc-num", text: PMO.sectionNumber(it) }) : null, name);
  }
  function sections(it, depth) { return (kids[it.id] || []).flatMap((k) => [tocLine(k, depth)].concat(sections(k, depth + 1))); }
  // The folder of a doc is the class that the project itself gave it. The docs next to the store come first.
  function byFolder(list) {
    const folderOf = (d) => d.path.split("/").slice(0, -1).join(" / "), names = Array.from(new Set([""].concat(list.map(folderOf))));
    return names.map((name) => ({ name: name ? name[0].toUpperCase() + name.slice(1) : t("docs.project_folder", "Project"), docs: list.filter((d) => folderOf(d) === name) })).filter((f) => f.docs.length);
  }
  function docOf(it) { return it && PMO.byId[it.parent] && it.kind !== "doc" && it.kind !== "page" ? docOf(PMO.byId[it.parent]) : it; }
  function docs(root) {
    const list = ofKind("doc", "page");
    if (!list.length) { root.appendChild(empty(t("empty.docs", "No docs yet."), "docs")); return; }
    const folders = byFolder(list), now = docOf(PMO.byId[PMO.state.id]), read = list.indexOf(now) < 0 ? folders[0].docs[0] : now;
    folders.forEach((f) => root.appendChild(h("section", { class: "folder" },
      h("h2", { class: "folder-name" }, f.name, h("span", { class: "ties-count", text: f.docs.length })),
      f.docs.map((d) => (d === read ? [tocLine(d, 0, " is-read"), sections(d, 1)] : tocLine(d, 0))))));
  }

  /* ---- Modules: the panoramic overview and per-panel module drill rows. ---- */
  const SMALL = 16;
  const HELD = { features: ["feature", "story"], tasks: ["task"], issues: ["issue", "bug"], decisions: ["decision"], designs: ["design"], uiux: ["screen"], goals: ["objective", "eval", "taskset"], docs: ["doc", "page"] };
  const STATUS_PANELS = new Set(["features", "tasks", "issues", "uiux"]);
  const METRIC_PANELS = ["features", "issues", "goals", "uiux", "tasks", "decisions", "designs", "docs"];

  function panelLabels() {
    return {
      features: t("panel.features", "Features"), issues: t("panel.issues", "Issues"),
      goals: t("panel.goals", "Goals"), uiux: t("panel.uiux", "UI/UX"), tasks: t("panel.tasks", "Tasks"),
      decisions: t("panel.decisions", "Decisions"), designs: t("panel.designs", "Designs"), docs: t("panel.docs", "Docs"),
    };
  }
  function standing(m) {
    const road = PMO.roadOf(m.id), cps = road.filter(PMO.isCheckpoint), here = PMO.current(road), done = cps.filter((c) => isClosed(c.status)).length;
    return {
      mark: ring(done, cps.length || 1, SMALL, t("road.checkpoints_reached", "{done} of {total} checkpoints reached", { done, total: cps.length })),
      count: cps.length ? tp("road.of_checkpoints", cps.length, "{done} of {n} checkpoint", "{done} of {n} checkpoints", { done }) : "",
      note: here && isOpen(here) ? [h("span", { class: "twig-node is-aim", text: here.number }), PMO.kindWord(here), ticks(here.title)] : null,
    };
  }
  function holdingItems(m, kinds) {
    return DATA.items.filter((it) => it.module === m.id && kinds.indexOf(it.kind) >= 0 && !isAway(it));
  }
  function holdingGoals(all) {
    const evals = all.filter((it) => it.kind === "eval"), lists = all.filter((it) => it.kind === "taskset");
    const judged = evals.filter((e) => PMO.evalState(e) !== "recorded"), met = judged.filter((e) => PMO.evalState(e) === "met").length;
    const parts = [];
    if (judged.length) { parts.push(t("modules.evals_met", "{done}/{total} evals met", { done: met, total: judged.length })); }
    else if (evals.length) { parts.push(tp("modules.evals_recorded", evals.length, "{n} eval recorded", "{n} evals recorded")); }
    if (lists.length) { parts.push(tp("modules.checklists", lists.length, "{n} checklist", "{n} checklists")); }
    return {
      mark: ring(met, judged.length || evals.length || 1, SMALL, t("eval.of_met", "{done} of {total} met", { done: met, total: judged.length })),
      count: parts.join(" · ") || "0 " + tk("kind_many", "eval", "evals"),
      total: all.length,
    };
  }
  function holdingStatusCount(all, primary) {
    if (!all.length) { return "0 " + tk("kind_many", primary, primary + "s"); }
    const open = all.filter(isOpen).length, done = all.filter((it) => isClosed(it.status)).length;
    if (open && done) { return t("modules.open_and_verified", "{open} open · {done} verified", { open, done }); }
    return open ? t("modules.open_only", "{n} open", { n: open }) : t("modules.verified_only", "{n} verified", { n: done });
  }
  function holding(m, panel) {
    const kinds = HELD[panel], all = holdingItems(m, kinds), note = m.summary ? ticks(m.summary) : null;
    if (panel === "goals") { return Object.assign(holdingGoals(all), { note }); }
    if (!STATUS_PANELS.has(panel)) {
      const unit = tk(all.length === 1 ? "kind" : "kind_many", kinds[0], kinds[0] + (all.length === 1 ? "" : "s"));
      return { mark: null, count: all.length + " " + unit, note, total: all.length };
    }
    const done = all.filter((it) => isClosed(it.status)).length;
    return { mark: ring(done, all.length || 1, SMALL, t("road.of_done", "{done} of {total} done", { done, total: all.length })), count: holdingStatusCount(all, kinds[0]), note, total: all.length };
  }
  function moduleRow(m, s, href) {
    return h("a", { class: "row module-row", href }, s.mark, h("span", { class: "row-title" }, ticks(m.title)),
      s.note ? h("span", { class: "row-note module-at" }, s.note) : null, h("span", { class: "row-meta" }, s.count, icon("chevron", { cls: "mod-drill-arrow" })));
  }
  function moduleRows(root, panel) {
    if (!MODULES.length || state.module || !(panel === "roadmap" || HELD[panel]) || (panel === "roadmap" && PMO.isProjectRoad())) { return; }
    if (root.children.length === 1 && root.firstChild.classList.contains("empty")) { root.firstChild.remove(); }
    add(root, [PMO.head([h("span", { text: tp("modules.count", MODULES.length, "{n} module", "{n} modules") })], "head-modules"),
      MODULES.map((m) => moduleRow(m, panel === "roadmap" ? standing(m) : holding(m, panel), hashFor({ module: m.id, id: "", view: "" })))]);
  }
  function moduleMetricLink(m, panel, label) {
    const info = holding(m, panel);
    if (!info.total) { return null; }
    return h("a", { class: "mod-metric", href: hashFor({ panel, module: m.id, id: "", view: "" }) },
      h("span", { class: "mod-metric-name", text: label }), h("span", { class: "mod-metric-val", text: info.count }));
  }
  function moduleCard(m, labels) {
    const st = standing(m), modUrl = PMO.moduleHref(m.id);
    const metrics = METRIC_PANELS.map((p) => moduleMetricLink(m, p, labels[p])).filter(Boolean);
    return h("article", { class: "mod-entry" },
      h("a", { class: "mod-head", href: modUrl }, st.mark, h("span", { class: "mod-title" }, ticks(m.title)),
        h("span", { class: "mod-count", text: st.count }), icon("chevron", { cls: "mod-drill-arrow" })),
      m.summary ? h("p", { class: "mod-summary" }, ticks(m.summary)) : null,
      st.note ? h("a", { class: "mod-current", href: modUrl }, h("span", { class: "mod-current-label", text: t("modules.active_cp", "Current") }), st.note) : null,
      metrics.length ? h("div", { class: "mod-metrics" }, metrics) : null);
  }
  function modulesPanel(root) {
    const labels = panelLabels();
    add(root, [
      PMO.head([h("span", { text: tp("modules.overview_lead", MODULES.length, "{n} module in this project", "{n} modules in this project") })], "head-modules"),
      h("div", { class: "mod-overview" }, MODULES.map((m) => moduleCard(m, labels))),
    ]);
  }

  Object.assign(PMO, { board, matrix, docOf, standing, moduleRow, moduleRows });
  PMO.panels.docs = { render: docs, read: true };
  PMO.panels.modules = { render: modulesPanel };
})();
