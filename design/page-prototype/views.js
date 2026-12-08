// The board and the matrix, which Features and Issues share, and the two panels that are not lists of work: Designs and Docs.
(function () {
  "use strict";
  const { h, hashFor, isOpen, prio, ofKind, plural, mark, prioTag, head, empty, kids, P } = PMO;

  /* ---- Board: one column for each stage ---- */
  function card(it) {
    return h("a", { class: "card", href: hashFor({ id: it.id }), "data-id": it.id },
      h("span", { class: "num", text: it.kind === "feature" ? it.number : it.kind }),
      h("span", { class: "t", text: it.title }),
      h("span", { class: "meta" }, prioTag(it), it.class ? h("span", { class: "chip", text: it.class }) : null, it.effort ? h("span", { class: "chip", text: it.effort }) : null));
  }
  function board(root, kinds) {
    const items = ofKind(...kinds).filter((it) => it.status), openOnly = PMO.openOnly(true);
    const cols = P.statuses.filter((s) => !(openOnly && s.closed)).map((s) => {
      const rows = items.filter((it) => it.status === s.name).toSorted((a, b) => prio(a) - prio(b) || a.pos - b.pos);
      return h("section", { class: "col" + (rows.length ? "" : " none") },
        h("h2", null, mark(s.name), s.name, h("small", { text: String(rows.length) })), rows.map(card));
    });
    root.appendChild(h("div", { class: "board" }, cols));
  }

  /* ---- Matrix: what an open feature is worth against how large it is ---- */
  function cell(rows, cls, effort) {
    return h("td", null, rows.filter((it) => it.class === cls && it.effort === effort).map((it) =>
      h("a", { class: "pill", href: hashFor({ id: it.id }), "data-id": it.id }, mark(it.status), it.title)));
  }
  function matrix(root) {
    const rows = ofKind(...P.classKinds).filter(isOpen), rated = rows.filter((it) => it.class && it.effort);
    if (!rated.length) {
      root.appendChild(empty("None of the " + plural(rows.length, "open feature", "open features") + " has both a class and an effort, so there is nothing to weigh yet. Give a feature both:", "pmo set <id> class=must-have effort=M"));
      return;
    }
    root.appendChild(h("table", { class: "matrix" },
      h("thead", null, h("tr", null, h("th"), P.efforts.map((e) => h("th", { text: e })))),
      h("tbody", null, P.classes.map((c) => h("tr", null, h("th", { text: c }), P.efforts.map((e) => cell(rated, c, e)))))));
    if (rated.length < rows.length) { root.appendChild(h("p", { class: "sub", text: (rows.length - rated.length) + " open features have no class or no effort and are not shown." })); }
  }

  /* ---- Designs: a design question, its options and the prototype that draws the picked one ---- */
  const STAGES = ["question", "options", "picked", "built"];
  function steps(stage) {
    const at = STAGES.indexOf(stage);
    return h("span", { class: "steps", title: stage }, STAGES.map((_stage, i) => h("i", { class: i <= at ? "on" : null })));
  }
  function designRow(d) {
    const picked = d.options.find((o) => o.picked);
    return h("a", { class: "row design", href: hashFor({ id: d.id }), "data-id": d.id },
      steps(d.stage), h("span", { class: "num" }),
      h("span", { class: "title" }, d.title, h("small", { class: "note", text: picked ? "picked: " + picked.name : d.question })),
      h("span", { class: "meta" }, d.options.length ? h("span", { text: plural(d.options.length, "option", "options") }) : null, h("span", { class: "st", text: d.stage })));
  }
  function designs(root) {
    const list = window.PMO_DESIGNS.designs;
    head(root, "Designs");
    root.appendChild(h("p", { class: "sample", text: window.PMO_DESIGNS.note }));
    root.appendChild(list.length ? h("div", null, list.map(designRow)) : empty("No design question is open. Ask one when a choice needs to be seen before it is built:", "pmo add design \"<the question>\""));
  }

  /* ---- Docs: the docs of the project and their sections ---- */
  function docTree(it, depth) {
    const sub = kids[it.id] || [];
    const line = h("a", { class: "row doc" + (depth ? "" : " top"), href: hashFor({ id: it.id }), "data-id": it.id, style: "padding-left:" + (12 + 16 * depth) + "px" },
      h("span", { class: "num", text: depth ? it.number : "" }), h("span", { class: "title" }, PMO.ticks(it.title), !depth && it.path ? h("small", { class: "note", text: it.path }) : null));
    return [line].concat(sub.flatMap((k) => docTree(k, depth + 1)));
  }
  function docs(root) {
    const list = ofKind("doc", "page");
    head(root, "Docs");
    root.appendChild(list.length ? h("div", { class: "doctree" }, list.map((d) => h("section", { class: "tree" }, docTree(d, 0)))) : empty("No doc is in the store. Bring one in:", "pmo import <file.md>"));
  }

  Object.assign(PMO, { board, matrix, steps, STAGES });
  Object.assign(PMO.panels, {
    designs: { render: designs },
    docs: { render: docs, read: true },
  });
})();
