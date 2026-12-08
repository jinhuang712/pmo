// The right pane: one item in full, a doc to read, or a design with its options.
(function () {
  "use strict";
  const { h, byId, kids, hashFor, out, into, row, mark, prioTag, plural, P } = PMO;

  function fact(dl, name, value) {
    if (value === "" || value === null || value === undefined) { return; }
    dl.appendChild(h("dt", { text: name }));
    dl.appendChild(h("dd", null, value));
  }
  function facts(it) {
    const dl = h("dl", { class: "facts" }), parent = byId[it.parent];
    fact(dl, "Status", it.status ? [mark(it.status), it.status] : "");
    fact(dl, "Priority", prioTag(it));
    fact(dl, "Class", it.class);
    fact(dl, "Effort", it.effort);
    fact(dl, "Tags", it.tags.length ? it.tags.map((t) => h("span", { class: "chip", text: t })) : "");
    fact(dl, "In", parent ? h("a", { class: "ref", href: hashFor({ id: parent.id }), text: parent.title }) : "");
    fact(dl, "File", it.path);
    fact(dl, "Was", it.was.join(", "));
    return dl;
  }
  function section(root, title, items, opts) {
    if (!items.length) { return; }
    root.appendChild(h("h2", { text: title + " " + items.length }));
    root.appendChild(h("div", { class: "rows" }, items.map((x) => row(x, opts))));
  }
  function label(type) { return type[0].toUpperCase() + type.slice(1).replace("-", " "); }
  function links(root, it) {
    P.linkTypes.forEach((l) => {
      section(root, label(l.name), out(it, l.name));
      if (l.inverse !== l.name) { section(root, label(l.inverse), into(it, l.name)); }
    });
  }
  function referredBy(it) {
    const needle = "[[" + it.id + "]]";
    return PMO.DATA.items.filter((o) => o.body.indexOf(needle) >= 0);
  }
  function command(id) {
    const text = "pmo show " + id;
    const btn = h("button", { type: "button", text: "Copy", onclick: () => {
      if (navigator.clipboard) { navigator.clipboard.writeText(text).then(() => { btn.textContent = "Copied"; }); }
    } });
    return h("div", { class: "cmd" }, h("code", { text: text }), btn);
  }
  function back() { return h("a", { class: "back", href: hashFor({ id: "" }), text: "Back to the list" }); }

  function item(root, it) {
    const deliver = PMO.progress(it);
    root.appendChild(back());
    root.appendChild(h("p", { class: "kind", text: it.kind + (it.number ? " " + it.number : "") }));
    root.appendChild(h("h1", null, PMO.ticks(it.title)));
    if (it.summary) { root.appendChild(h("p", { class: "lead", text: it.summary })); }
    root.appendChild(facts(it));
    if (it.kind === "checkpoint" && deliver.fs.length) {
      root.appendChild(h("p", { class: "meter" }, PMO.pips(deliver.done, deliver.fs.length), deliver.done + " of " + plural(deliver.fs.length, "feature", "features") + " verified"));
    }
    if (it.body) { root.appendChild(h("div", { class: "prose" }, PMO.markdown(it.body))); }
    section(root, "Holds", (kids[it.id] || []).filter((k) => k.kind === it.kind));
    links(root, it);
    section(root, "Referred to by", referredBy(it), { lead: "" });
    root.appendChild(command(it.id));
  }

  // A doc is read whole: the picked section and everything under it, in the order of the file.
  function chapter(it, depth) {
    const level = Math.min(6, depth + 1);
    const parts = [h("h" + level, { id: "s-" + it.id }, depth ? it.number + " " : "", PMO.ticks(it.title))];
    if (it.body) { parts.push(h("div", { class: "prose" }, PMO.markdown(it.body))); }
    return parts.concat((kids[it.id] || []).flatMap((k) => chapter(k, depth + 1)));
  }
  function doc(root, it) {
    let top = it;
    while (byId[top.parent]) { top = byId[top.parent]; }
    root.appendChild(back());
    root.appendChild(h("p", { class: "kind", text: (top.path || top.title) + (top === it ? "" : ", from section " + it.number) }));
    root.appendChild(h("article", { class: "paper" }, chapter(it, 0)));
    root.appendChild(command(it.id));
  }

  function option(o) {
    return h("a", { class: "option" + (o.picked ? " picked" : ""), href: o.file },
      h("b", { text: o.name }), o.picked ? h("span", { class: "chip ok", text: "picked" }) : null, h("span", { text: o.line }));
  }
  function design(root, d) {
    const known = (ids) => ids.map((id) => byId[id]).filter(Boolean);
    root.appendChild(back());
    root.appendChild(h("p", { class: "kind", text: "design" }));
    root.appendChild(h("h1", { text: d.title }));
    root.appendChild(h("p", { class: "lead", text: d.question }));
    root.appendChild(h("p", { class: "meter" }, PMO.steps(d.stage), PMO.STAGES.join(", then ") + ". Now: " + d.stage + "."));
    root.appendChild(h("h2", { text: "Options " + d.options.length }));
    root.appendChild(d.options.length ? h("div", { class: "options" }, d.options.map(option)) : PMO.empty("No option is drawn yet."));
    if (d.screens.length) {
      root.appendChild(h("h2", { text: "Prototype screens " + d.screens.length }));
      root.appendChild(h("div", { class: "screens" }, d.screens.map((s) => h("a", { class: "ref", href: s.hash + "&skin=" + PMO.state.skin, text: s.name }))));
    }
    section(root, "Answers", known(d.answers), { lead: "" });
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
