// The board and the matrix, which the panels of work share, and the docs.
(function () {
  "use strict";
  const { h, hashFor, isOpen, isClosed, prio, ofKind, plural, kids, P } = PMO;
  const { empty, ticks, icon, statusIcon, prioIcon } = PMO;

  /* ---- Board: one column for each stage. The column says the stage, so a tile is a title and what else is worth a symbol. ---- */
  function tile(it) {
    return h("a", { class: "tile" + (isClosed(it.status) ? " is-done" : ""), href: hashFor({ id: it.id }), "data-id": it.id },
      h("span", { class: "tile-title" }, ticks(it.title)),
      h("span", { class: "tile-meta" }, it.class && it.class !== P.plainClass ? icon("t-" + it.class, { title: it.class }) : null, it.kind === "bug" ? icon("bug", { title: "bug", cls: "is-quiet" }) : null, prioIcon(it)));
  }
  // The columns follow the stages, so the open ones come first and the closed ones last and quiet. A column of what is put away starts shut.
  function column(s, rows) {
    const key = "board:" + s.name, shuts = PMO.isAway({ status: s.name }) && rows.length > 0;
    return h("section", { class: "col" + (rows.length ? "" : " is-bare") },
      h("h2", { class: "col-head" + (s.closed ? " is-quiet" : "") }, statusIcon(s.name), s.name, h("span", { class: "col-count", text: rows.length || "" }), shuts ? PMO.arrow(key, true) : null),
      shuts && PMO.isFolded(key, true) ? null : rows.map(tile));
  }
  function board(root, kinds) {
    const items = ofKind(...kinds).filter((it) => it.status), hide = PMO.openOnly();
    // A state beside the main line gets a column only while something is in it.
    const at = (s) => items.filter((it) => it.status === s.name).toSorted((a, b) => prio(a) - prio(b) || a.pos - b.pos);
    const cols = P.statuses.filter((s) => !(hide && s.closed) && (!s.side || at(s).length)).map((s) => column(s, at(s)));
    root.appendChild(h("div", { class: "board" }, cols));
  }

  /* ---- Matrix: what an open feature is worth against how large it is ---- */
  function cell(rows, cls, effort) {
    return h("td", { class: "matrix-cell" }, rows.filter((it) => (it.class || P.plainClass) === cls && it.effort === effort).map(tile));
  }
  function matrix(root) {
    const rows = ofKind(...P.classKinds).filter(isOpen), rated = rows.filter((it) => it.effort);
    if (!rated.length) {
      root.appendChild(empty("None of the " + plural(rows.length, "open feature", "open features") + " has an effort, so there is nothing to weigh yet. Give a feature a type and an effort:", "pmo set <id> class=must-have effort=M"));
      return;
    }
    const th = (text) => h("th", { class: "matrix-head", text: text });
    root.appendChild(h("table", { class: "matrix" },
      h("thead", null, h("tr", null, th(""), P.efforts.map(th))),
      h("tbody", null, P.classes.map((c) => h("tr", null, th(c), P.efforts.map((e) => cell(rated, c, e)))))));
    if (rated.length < rows.length) { root.appendChild(h("p", { class: "aside aside-after", text: plural(rows.length - rated.length, "open feature without an effort is", "open features without an effort are") + " left out." })); }
  }

  /* ---- Docs: the docs of the project, and the sections of the one that is read ---- */
  function tocLine(it, depth) {
    return h("a", { class: "toc" + (depth ? "" : " toc-top"), href: hashFor({ id: it.id }), "data-id": it.id, style: "padding-left:" + (10 + 16 * Math.max(0, depth - 1)) + "px" },
      depth ? h("span", { class: "toc-num", text: PMO.sectionNumber(it) }) : icon("docs"), h("span", { class: "row-title" }, ticks(it.title)));
  }
  function tocRows(it, depth) { return [tocLine(it, depth)].concat((kids[it.id] || []).flatMap((k) => tocRows(k, depth + 1))); }
  function docOf(it) { return it && PMO.byId[it.parent] && it.kind !== "doc" && it.kind !== "page" ? docOf(PMO.byId[it.parent]) : it; }
  function docs(root) {
    const list = ofKind("doc", "page");
    if (!list.length) { root.appendChild(empty("No doc is in the store. Bring one in:", "pmo import <file.md>")); return; }
    const now = docOf(PMO.byId[PMO.state.id]), read = list.indexOf(now) < 0 ? list[0] : now;
    list.forEach((d) => root.appendChild(d === read ? h("section", { class: "toc-doc" }, tocRows(d, 0)) : tocLine(d, 0)));
  }

  Object.assign(PMO, { board, matrix, docOf });
  PMO.panels.docs = { render: docs, read: true };
})();
