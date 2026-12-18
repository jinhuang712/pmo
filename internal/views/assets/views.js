// The board and the matrix, which the panels of work share, and the docs.
(function () {
  "use strict";
  const { h, hashFor, isOpen, isClosed, ofKind, kids, P, t, tp, tk } = PMO;
  const { empty, ticks, statusIcon } = PMO;

  /* ---- Board: one column for each stage, headed by its symbol. The column says the stage, so a tile is a title and what else is worth a symbol. ---- */
  // by: the field of the columns. A tile shows its stage where the columns say something else. Three symbols stand over its title, since beside it they would leave no room.
  function tile(it, by) {
    const f = PMO.FIELDS[by];
    const parent = by === "checkpoint" && it.subwork && PMO.byId[it.parent];
    return h("a", { class: "tile" + (isClosed(it.status) ? " is-done" : "") + (f.word ? " is-tall" : ""), href: hashFor({ id: it.id }), "data-id": it.id },
      PMO.labels(it, f.said), by === "status" ? null : h("span", { class: "slot" }, statusIcon(it.status)),
      h("span", { class: "tile-title" }, parent ? h("small", { class: "tile-parent" }, ticks(parent.title)) : null, ticks(it.title)));
  }
  // The columns follow the stages, so the open ones come first and the closed ones last and quiet. A column of what is put away starts shut, and then it is as narrow as an empty one.
  function column(s, rows) {
    const key = "board:" + s.name, shuts = PMO.isAway({ status: s.name }) && rows.length > 0, shut = shuts && PMO.isFolded(key, true);
    return h("section", { class: "col" + (rows.length && !shut ? "" : " is-bare") },
      h("h2", { class: "col-head" + (s.closed ? " is-quiet" : "") }, statusIcon(s.name), h("span", { class: "col-count", text: rows.length || "" }), shuts ? PMO.arrow(key, true) : null),
      shut ? null : rows.map((it) => tile(it, "status")));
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
    root.appendChild(h("div", { class: "matrix-box" }, h("table", { class: "matrix" },
      h("thead", null, h("tr", null, th(""), P.efforts.map((e) => th(tk("effort", e, e))))),
      h("tbody", null, P.classes.map((c) => h("tr", null, th(tk("type", c, c)), P.efforts.map((e) => cell(rated, c, e))))))));
    if (rated.length < rows.length) { root.appendChild(h("p", { class: "aside aside-after", text: tp("matrix.left_out", rows.length - rated.length, "{n} open feature without an effort is left out.", "{n} open features without an effort are left out.") })); }
  }

  /* ---- Docs: the docs of the project by folder, and the sections of the one that is read. They look like the contents of the other panels. ---- */
  // STEP is how far each level of sections goes in under the name of its doc.
  const STEP = 16;
  // file: the name of the file of a doc, shown only when another doc has the same title.
  function tocLine(it, depth, cls, file) {
    const name = h("span", { class: "toc-name" }, ticks(it.title));
    return h("a", { class: "toc toc-item" + (cls || ""), href: hashFor({ id: it.id }), "data-id": it.id, title: name.textContent, style: depth ? "padding-left:calc(10px + var(--col) + " + STEP * depth + "px)" : null },
      depth ? h("span", { class: "toc-num", text: PMO.sectionNumber(it) }) : null, name, file ? h("span", { class: "toc-file", text: file }) : null);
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
    if (!list.length) { root.appendChild(empty(t("empty.docs", "This project keeps no doc here yet."))); return; }
    const folders = byFolder(list), now = docOf(PMO.byId[PMO.state.id]), read = list.indexOf(now) < 0 ? folders[0].docs[0] : now;
    const twin = (d) => list.some((o) => o !== d && o.title === d.title), file = (d) => (twin(d) ? d.path.split("/").pop() : null);
    folders.forEach((f) => root.appendChild(h("section", { class: "folder" },
      h("h2", { class: "folder-name" }, f.name, h("span", { class: "ties-count", text: f.docs.length })),
      f.docs.map((d) => (d === read ? [tocLine(d, 0, " is-read", file(d)), sections(d, 1)] : tocLine(d, 0, "", file(d)))))));
  }

  Object.assign(PMO, { board, matrix, docOf });
  PMO.panels.docs = { render: docs, read: true };
})();
