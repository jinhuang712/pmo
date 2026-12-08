// The board and the matrix, which Features and Issues share, and the two panels that are not lists of work: Designs and Docs.
(function () {
  "use strict";
  const { h, hashFor, isOpen, isClosed, prio, ofKind, plural, kids, P } = PMO;
  const { empty, ticks, icon, statusIcon, prioIcon } = PMO;

  /* ---- Board: one column for each stage. The column says the stage, so a tile is a title and what else is worth a symbol. ---- */
  function tile(it) {
    return h("a", { class: "tile" + (isClosed(it.status) ? " is-done" : ""), href: hashFor({ id: it.id }), "data-id": it.id },
      h("span", { class: "tile-title" }, ticks(it.title)),
      h("span", { class: "tile-meta" }, it.class ? icon("t-" + it.class, { title: it.class }) : null, it.kind === "bug" ? icon("bug", { title: "bug", cls: "is-quiet" }) : null, prioIcon(it)));
  }
  // The columns follow the stages, so the open ones come first and the closed ones last and quiet. A column of what is put away starts shut.
  function column(s, rows) {
    const key = "board:" + s.name, shuts = PMO.isAway({ status: s.name }) && rows.length > 0;
    return h("section", { class: "col" },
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
    return h("td", { class: "matrix-cell" }, rows.filter((it) => (it.class || "normal") === cls && it.effort === effort).map(tile));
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

  /* ---- Designs: a design question, its options and the prototype that draws the picked one ---- */
  // A design moves like any item, so it wears the same symbols: a question is an idea, and a built design is verified.
  const DESIGN_STAGE = { question: "idea", options: "building", picked: "claimed", built: "verified" };
  function stageIcon(stage) { return icon("s-" + DESIGN_STAGE[stage], { title: stage, cls: "st-" + DESIGN_STAGE[stage] }); }
  function designIcon(d) { return stageIcon(d.stage); }
  function designSegs(list) {
    return Object.keys(DESIGN_STAGE).map((s) => {
      const n = list.filter((d) => d.stage === s).length;
      return { n, cls: "st-" + DESIGN_STAGE[s], mark: stageIcon(s), name: s, title: n + " at " + s };
    });
  }
  function designRow(d) {
    const picked = d.options.find((o) => o.picked);
    return h("a", { class: "row" + (d.stage === "built" ? " is-done" : ""), href: hashFor({ id: d.id }), "data-id": d.id },
      designIcon(d), h("span", { class: "row-title", text: d.title }),
      h("span", { class: "row-note", text: picked ? picked.name : d.question }));
  }
  function designs(root) {
    const list = window.PMO_DESIGNS.designs;
    if (!list.length) { root.appendChild(empty("No design question is open. Ask one when a choice needs to be seen before it is built:", "pmo add design \"<the question>\"")); return; }
    PMO.meter(root, plural(list.length, "design question.", "design questions.") + " " + designSegs(list).filter((s) => s.n).map((s) => s.title).join(", ") + ".", designSegs(list));
    root.appendChild(h("p", { class: "aside", text: window.PMO_DESIGNS.note }));
    list.toSorted((a, b) => (a.stage === "built") - (b.stage === "built")).forEach((d) => root.appendChild(designRow(d)));
  }

  /* ---- Docs: the docs of the project and their sections ---- */
  function tocRows(it, depth) {
    const line = h("a", { class: "toc" + (depth ? "" : " toc-top"), href: hashFor({ id: it.id }), "data-id": it.id, style: "padding-left:" + (10 + 16 * Math.max(0, depth - 1)) + "px" },
      depth ? h("span", { class: "toc-num", text: it.number }) : icon("docs"), h("span", { class: "row-title" }, ticks(it.title)));
    return [line].concat((kids[it.id] || []).flatMap((k) => tocRows(k, depth + 1)));
  }
  function docs(root) {
    const list = ofKind("doc", "page");
    if (!list.length) { root.appendChild(empty("No doc is in the store. Bring one in:", "pmo import <file.md>")); return; }
    list.forEach((d) => root.appendChild(h("section", { class: "tree" }, tocRows(d, 0))));
  }

  Object.assign(PMO, { board, matrix, designIcon });
  Object.assign(PMO.panels, {
    designs: { render: designs },
    docs: { render: docs, read: true },
  });
})();
