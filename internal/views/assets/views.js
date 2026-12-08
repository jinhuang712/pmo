// The board and the matrix, which the panels of work share, and the docs.
(function () {
  "use strict";
  const { h, hashFor, isOpen, isClosed, prio, ofKind, plural, kids, P } = PMO;
  const { empty, ticks, icon, statusIcon, prioIcon } = PMO;

  /* ---- Board: one column for each stage, headed by its symbol. The column says the stage, so a tile is a title and what else is worth a symbol. ---- */
  function tile(it) {
    return h("a", { class: "tile" + (isClosed(it.status) ? " is-done" : ""), href: hashFor({ id: it.id }), "data-id": it.id },
      h("span", { class: "tile-title" }, ticks(it.title)),
      h("span", { class: "tile-meta" }, it.class && it.class !== P.plainClass ? icon("t-" + it.class, { title: it.class }) : null, it.kind === "bug" ? icon("bug", { title: "bug", cls: "is-quiet" }) : null, prioIcon(it)));
  }
  // The columns follow the stages, so the open ones come first and the closed ones last and quiet. A column of what is put away starts shut.
  function column(s, rows) {
    const key = "board:" + s.name, shuts = PMO.isAway({ status: s.name }) && rows.length > 0;
    return h("section", { class: "col" + (rows.length ? "" : " is-bare") },
      h("h2", { class: "col-head" + (s.closed ? " is-quiet" : "") }, statusIcon(s.name), h("span", { class: "col-count", text: rows.length || "" }), shuts ? PMO.arrow(key, true) : null),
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
      root.appendChild(empty("None of the " + plural(rows.length, "open feature", "open features") + " has an effort, so there is nothing to weigh yet."));
      return;
    }
    const th = (text) => h("th", { class: "matrix-head", text: text });
    root.appendChild(h("table", { class: "matrix" },
      h("thead", null, h("tr", null, th(""), P.efforts.map(th))),
      h("tbody", null, P.classes.map((c) => h("tr", null, th(c), P.efforts.map((e) => cell(rated, c, e)))))));
    if (rated.length < rows.length) { root.appendChild(h("p", { class: "aside aside-after", text: plural(rows.length - rated.length, "open feature without an effort is", "open features without an effort are") + " left out." })); }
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
    return names.map((name) => ({ name: name ? name[0].toUpperCase() + name.slice(1) : "Project", docs: list.filter((d) => folderOf(d) === name) })).filter((f) => f.docs.length);
  }
  function docOf(it) { return it && PMO.byId[it.parent] && it.kind !== "doc" && it.kind !== "page" ? docOf(PMO.byId[it.parent]) : it; }
  function docs(root) {
    const list = ofKind("doc", "page");
    if (!list.length) { root.appendChild(empty("This project keeps no doc here yet.")); return; }
    const folders = byFolder(list), now = docOf(PMO.byId[PMO.state.id]), read = list.indexOf(now) < 0 ? folders[0].docs[0] : now;
    folders.forEach((f) => root.appendChild(h("section", { class: "folder" },
      h("h2", { class: "folder-name" }, f.name, h("span", { class: "ties-count", text: f.docs.length })),
      f.docs.map((d) => (d === read ? [tocLine(d, 0, " is-read"), sections(d, 1)] : tocLine(d, 0))))));
  }

  Object.assign(PMO, { board, matrix, docOf });
  PMO.panels.docs = { render: docs, read: true };
})();
