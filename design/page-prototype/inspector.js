// The right pane: one item in full, a doc to read, or a design with its options.
(function () {
  "use strict";
  const { h, byId, kids, hashFor, out, into, row, ticks, icon, P } = PMO;
  const COPIED_MS = 1200, RING = 16;

  // The ID is what a person tells an agent, so one click copies it.
  function idButton(id) {
    const btn = h("button", { class: "d-id", type: "button", title: "Copy the ID", onclick: () => {
      if (!navigator.clipboard) { return; }
      navigator.clipboard.writeText(id).then(() => {
        btn.classList.add("is-copied");
        setTimeout(() => { btn.classList.remove("is-copied"); }, COPIED_MS);
      });
    } }, id, h("span", { class: "d-id-copy" }, icon("copy")), h("span", { class: "d-id-done" }, icon("check")));
    return btn;
  }
  function top(root, kind, id) {
    root.appendChild(h("a", { class: "d-back", href: hashFor({ id: "" }), "aria-label": "Back to the list" }, icon("back")));
    root.appendChild(h("p", { class: "d-top" }, h("span", { text: kind }), id ? idButton(id) : null));
  }

  function fact(dl, name, value) {
    if (value === "" || value === null || value === undefined) { return; }
    dl.appendChild(h("dt", { class: "fact-name", text: name }));
    dl.appendChild(h("dd", { class: "fact-value" }, value));
  }
  function facts(it) {
    const dl = h("dl", { class: "facts" }), parent = byId[it.parent], group = PMO.progress(it).fs;
    // The map of its life says the status of an item, so only an item without one needs the word.
    fact(dl, "Status", it.status && !PMO.hasLife(it) ? [PMO.markOf(it), PMO.isOpen(it) ? "ahead" : "cleared"] : "");
    fact(dl, "Verified", group.length ? [PMO.ring(PMO.verified(group), group.length, RING), PMO.verified(group) + " of " + group.length] : "");
    fact(dl, "Priority", it.priority ? [PMO.prioIcon(it), it.priority] : "");
    fact(dl, "Class", it.class);
    fact(dl, "Effort", it.effort);
    fact(dl, "Tags", it.tags.join(", "));
    fact(dl, "In", parent ? h("a", { class: "ref", href: hashFor({ id: parent.id }), text: parent.title }) : "");
    fact(dl, "File", it.path ? h("code", { text: it.path }) : "");
    fact(dl, "Was", it.was.join(", "));
    return dl;
  }
  // What is put away sits in a block that starts shut, as it does in the lists.
  function section(root, title, items) {
    if (!items.length) { return; }
    const live = items.filter((x) => !PMO.isAway(x)), toRow = (x) => row(x, { lead: PMO.markOf(x) });
    root.appendChild(h("h2", { class: "d-head", text: title + " " + live.length }));
    PMO.add(root, [live.map(toRow), PMO.awayBlocks("pane:" + PMO.state.id + ":" + title, items, toRow, { cls: "head-block" })]);
  }
  function label(type) { return type[0].toUpperCase() + type.slice(1).replace("-", " "); }
  function links(root, it) {
    P.linkTypes.forEach((l) => {
      section(root, label(l.name), PMO.openFirst(out(it, l.name)));
      if (l.inverse !== l.name) { section(root, label(l.inverse), PMO.openFirst(into(it, l.name))); }
    });
  }
  function referredBy(it) {
    const needle = "[[" + it.id + "]]";
    return PMO.DATA.items.filter((o) => o.body.indexOf(needle) >= 0);
  }

  function item(root, it) {
    top(root, it.kind === "checkpoint" ? "checkpoint " + it.number : it.kind, it.id);
    root.appendChild(h("h1", { class: "d-title" }, ticks(it.title)));
    if (it.summary) { root.appendChild(h("p", { class: "d-lead" }, ticks(it.summary))); }
    if (PMO.hasLife(it)) { root.appendChild(PMO.life(it)); }
    root.appendChild(facts(it));
    if (it.body) { root.appendChild(h("div", { class: "prose" }, PMO.markdown(it.body))); }
    if (it.kind === "milestone") { section(root, "Needs", PMO.before(it)); }
    section(root, "Holds", PMO.openFirst((kids[it.id] || []).filter((k) => k.kind === it.kind)));
    links(root, it);
    section(root, "Referred to by", referredBy(it));
  }

  // A doc is read whole: the picked section and everything under it, in the order of the file.
  function chapter(it, depth) {
    const parts = [h("h" + Math.min(6, depth + 1), { class: "ch ch-" + Math.min(2, depth) }, depth ? h("span", { class: "ch-num", text: it.number }) : null, ticks(it.title))];
    if (it.body) { parts.push(h("div", { class: "prose" }, PMO.markdown(it.body))); }
    return parts.concat((kids[it.id] || []).flatMap((k) => chapter(k, depth + 1)));
  }
  function doc(root, it) {
    let file = it;
    while (byId[file.parent]) { file = byId[file.parent]; }
    top(root, (file.path || file.title) + (file === it ? "" : ", section " + it.number), it.id);
    root.appendChild(h("article", { class: "paper" }, chapter(it, 0)));
  }

  function option(o) {
    return h("a", { class: "opt", href: o.file },
      icon(o.picked ? "s-verified" : "s-agreed", { title: o.picked ? "picked" : "not picked", cls: o.picked ? "st-verified" : "is-quiet" }),
      h("span", { class: "opt-name", text: o.name }), h("span", { class: "opt-line", text: o.line }));
  }
  function design(root, d) {
    const known = (ids) => ids.map((id) => byId[id]).filter(Boolean);
    top(root, "design", "");
    root.appendChild(h("h1", { class: "d-title", text: d.title }));
    root.appendChild(h("p", { class: "d-lead", text: d.question }));
    const dl = h("dl", { class: "facts" });
    fact(dl, "Stage", [PMO.designIcon(d), d.stage]);
    root.appendChild(dl);
    root.appendChild(h("h2", { class: "d-head", text: "Options " + d.options.length }));
    if (d.options.length) { d.options.forEach((o) => root.appendChild(option(o))); } else { root.appendChild(PMO.empty("No option is drawn yet.")); }
    if (d.screens.length) {
      root.appendChild(h("h2", { class: "d-head", text: "Prototype screens " + d.screens.length }));
      root.appendChild(h("p", { class: "screens" }, d.screens.map((s) => h("a", { class: "ref", href: s.hash, text: s.name }))));
    }
    section(root, "Answers", known(d.answers));
    section(root, "Draws", known(d.draws));
  }

  function inspector(root, id) {
    const d = window.PMO_DESIGNS.designs.find((x) => x.id === id), it = byId[id];
    if (d) { design(root, d); return; }
    if (!it) { root.appendChild(PMO.empty(id ? "No item has the ID " + id + "." : "Pick an item to see it in full.")); return; }
    if (["doc", "page", "section", "lead"].indexOf(it.kind) >= 0) { doc(root, it); } else { item(root, it); }
  }

  PMO.inspector = inspector;
})();
