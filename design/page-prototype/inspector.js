// The right pane: one item in full, a doc to read, or a design with its options.
(function () {
  "use strict";
  const { h, byId, kids, hashFor, row, ticks, icon } = PMO;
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
    root.appendChild(h("p", { class: "d-top" }, h("span", null, kind), id ? idButton(id) : null));
  }

  function fact(dl, name, value) {
    if (value === "" || value === null || value === undefined) { return; }
    dl.appendChild(h("dt", { class: "fact-name", text: name }));
    dl.appendChild(h("dd", { class: "fact-value" }, value));
  }
  function facts(it) {
    const dl = h("dl", { class: "facts" }), group = PMO.progress(it).fs;
    // The map of its life says the status of an item, so only an item without one needs the word.
    fact(dl, "Status", it.status && !PMO.hasLife(it) ? [PMO.markOf(it), PMO.isOpen(it) ? "ahead" : "cleared"] : "");
    fact(dl, "Verified", group.length ? [PMO.ring(PMO.verified(group), group.length, RING), PMO.verified(group) + " of " + group.length] : "");
    fact(dl, "Priority", it.priority ? [PMO.prioIcon(it), it.priority] : "");
    fact(dl, "Type", it.class ? PMO.typeMark(it) : "");
    fact(dl, "Effort", it.effort);
    fact(dl, "Tags", it.tags.join(", "));
    fact(dl, "Added", it.time ? PMO.moment(it.time.added) : "");
    fact(dl, "Changed", it.time ? PMO.moment(it.time.changed) : "");
    fact(dl, "File", it.path ? h("code", { text: it.path }) : "");
    fact(dl, "Was", it.was.join(", "));
    return dl;
  }
  function section(root, title, items) {
    if (!items.length) { return; }
    PMO.add(root, [h("h2", { class: "d-head", text: title + " " + items.length }), items.map((x) => row(x, { lead: PMO.markOf(x) }))]);
  }

  // A picture is small until it is pressed. Any other file is a line.
  function file(f) {
    if (!f.src) { return h("span", { class: "file" }, icon("docs", { cls: "is-quiet" }), f.name, h("span", { class: "file-size", text: f.size })); }
    const shot = h("button", { class: "shot", type: "button", title: f.name, "aria-label": "Enlarge " + f.name, onclick: () => shot.classList.toggle("is-large") }, h("img", { class: "shot-img", src: f.src, alt: f.name }));
    return shot;
  }
  function files(root, it) {
    if (it.files.length) { PMO.add(root, [h("h2", { class: "d-head", text: "Files " + it.files.length }), h("div", { class: "files" }, it.files.map(file))]); }
  }

  function item(root, it) {
    top(root, PMO.trail(it), it.id);
    root.appendChild(h("h1", { class: "d-title" }, ticks(it.title)));
    if (it.summary) { root.appendChild(h("p", { class: "d-lead" }, ticks(it.summary))); }
    if (PMO.hasLife(it)) { root.appendChild(PMO.life(it)); }
    root.appendChild(facts(it));
    if (it.body) { root.appendChild(h("div", { class: "prose" }, PMO.markdown(it.body))); }
    files(root, it);
    PMO.refs(root, it);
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
