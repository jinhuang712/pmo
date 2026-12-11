// The right pane: one item in full, or a doc to read.
(function () {
  "use strict";
  const { DATA, h, byId, kids, hashFor, ticks, icon, inEdges, outEdges, statusIcon, t, tk } = PMO;
  const COPIED_MS = 1200, RING = 16;

  // The ID is what a person tells an agent, so one click copies it.
  function idButton(id) {
    const btn = h("button", { class: "d-id", type: "button", title: t("action.copy_id", "Copy the ID"), onclick: () => {
      if (!navigator.clipboard) { return; }
      navigator.clipboard.writeText(id).then(() => {
        btn.classList.add("is-copied");
        setTimeout(() => { btn.classList.remove("is-copied"); }, COPIED_MS);
      });
    } }, id, h("span", { class: "d-id-copy" }, icon("copy")), h("span", { class: "d-id-done" }, icon("check")));
    return btn;
  }
  function top(root, kind, id) {
    root.appendChild(h("a", { class: "d-back", href: hashFor({ id: "" }), "aria-label": t("aria.back_to_list", "Back to the list") }, icon("back")));
    root.appendChild(h("p", { class: "d-top" }, h("span", null, kind), id ? idButton(id) : null));
  }

  function fact(dl, name, value) {
    if (value === "" || value === null || value === undefined) { return; }
    dl.appendChild(h("dt", { class: "fact-name", text: name }));
    dl.appendChild(h("dd", { class: "fact-value" }, value));
  }
  // The two states of an item that has no life of its own: a milestone and a release.
  const REACHED = { milestone: [t("gate.not_cleared", "not cleared yet"), t("gate.cleared", "cleared")], release: [t("release.not_out", "not out yet"), t("release.out", "out")] };
  function stateName(it) { return (REACHED[it.kind] || [t("state.open", "open"), t("state.closed", "closed")])[Number(PMO.isClosed(it.status))]; }
  // What an eval must come to, and what it last came to.
  function evalFacts(dl, it) {
    if (it.kind !== "eval") { return; }
    const st = PMO.evalState(it);
    fact(dl, t("fact.result", "Result"), [PMO.evalMark(it), tk("eval", st, st)]);
    fact(dl, t("fact.target", "Target"), it.target && ticks(it.target));
    fact(dl, t("fact.last_value", "Last value"), it.value && ticks(it.value));
  }
  // How far the item is, and what proved it. The map of its life says the status of an item, so only one without a map needs the word.
  function progressFacts(dl, it) {
    const group = PMO.progress(it).fs;
    fact(dl, t("fact.status", "Status"), it.status && !PMO.hasLife(it) ? [PMO.markOf(it), stateName(it)] : "");
    const waits = PMO.awaited(it);
    fact(dl, t("fact.reached", "Reached"), waits.all.length ? [PMO.ring(waits.done, waits.all.length, RING), t("road.fraction", "{done} of {total}", { done: waits.done, total: waits.all.length })] : "");
    fact(dl, t("fact.verified", "Verified"), group.length ? [PMO.ring(PMO.verified(group), group.length, RING), t("road.fraction", "{done} of {total}", { done: PMO.verified(group), total: group.length })] : "");
    fact(dl, t("fact.proof", "Proof"), it.proof && h("span", { class: "proof" }, ticks(it.proof)));
  }
  function scopeTags(scopes) { return scopes && scopes.length ? scopes.map((s) => h("code", { text: s })) : ""; }
  function sortFacts(dl, it) {
    const c = PMO.classOf(it);
    fact(dl, t("fact.priority", "Priority"), it.priority && [PMO.prioIcon(it), it.priority]);
    fact(dl, t("fact.type", "Type"), c && [PMO.typeMark(it), tk("type", c, c)]);
    fact(dl, t("fact.effort", "Effort"), it.effort);
    fact(dl, t("fact.tags", "Tags"), it.tags.join(t("list.sep", ", ")));
    fact(dl, t("fact.scope", "Scope"), scopeTags(it.scopes));
    fact(dl, t("fact.on", "Applies to"), it.on && it.on.length ? it.on.map((k) => h("code", { text: tk("kind", k, k) })) : "");
    fact(dl, t("fact.note", "Note"), it.note && h("span", null, ticks(it.note)));
  }
  function originFacts(dl, it) {
    const { added, changed } = it.time || {};
    fact(dl, t("fact.added", "Added"), added && PMO.moment(added));
    fact(dl, t("fact.changed", "Changed"), changed && PMO.moment(changed));
    fact(dl, t("fact.file", "File"), it.path && h("code", { text: it.path }));
    fact(dl, t("fact.was", "Was"), it.was.join(t("list.sep", ", ")));
  }
  function facts(it) {
    const dl = h("dl", { class: "facts" });
    [evalFacts, progressFacts, sortFacts, originFacts].forEach((part) => part(dl, it));
    return dl;
  }

  function fileLine(f, action) {
    return h("span", { class: "file" }, icon("docs", { cls: "is-quiet" }), h("code", { text: f.path }),
      h("span", { class: "file-size", text: f.size }), action);
  }
  function protoHref(path) {
    // Reserved URL characters in a file name must stay part of the path.
    return (DATA.baseHref || "") + encodeURI(path).replaceAll("#", "%23").replaceAll("?", "%3F").replaceAll(":", "%3A");
  }
  function prototype(f) {
    return fileLine(f, h("a", { class: "b2-chip proto-open", href: protoHref(f.path), target: "_blank", rel: "noopener", text: t("action.open", "Open") }));
  }
  // A picture is small until it is pressed. Any other file is a line.
  function file(f) {
    if (f.html && f.size !== "missing") { return prototype(f); }
    if (!f.src) { return fileLine(f); }
    const shot = h("button", { class: "shot", type: "button", title: f.path, "aria-label": t("action.enlarge", "Enlarge {name}", { name: f.name }), onclick: () => shot.classList.toggle("is-large") }, h("img", { class: "shot-img", src: f.src, alt: f.name }));
    return shot;
  }
  const ROLES = [
    ["built", t("file_role.built", "Built")], ["prototype", t("file_role.prototype", "Prototype")], ["exploration", t("file_role.exploration", "Exploration")],
  ];
  function slots(list) {
    const groups = new Map(ROLES.map(([role, name]) => [role, { role, name, files: [] }]));
    const other = { role: "other", name: t("file_role.other", "Other"), files: [] };
    list.forEach((f) => (groups.get(f.role) || other).files.push(f));
    return h("div", { class: "role-slots" }, [...groups.values(), other].filter((slot) => slot.files.length).map((slot) =>
      h("section", { class: "role-slot", "data-role": slot.role }, h("h3", { class: "b2-label", text: slot.name }),
        h("div", { class: "files" }, slot.files.map(file)))));
  }
  function files(root, it) {
    if (!it.files.length) { return; }
    const screen = it.kind === "screen";
    PMO.add(root, [h("h2", { class: "d-head", text: t("section.files", "Files {n}", { n: it.files.length }) }),
      screen && it.files.some((f) => f.role) ? slots(it.files) : h("div", { class: "files" + (screen ? " is-wide" : "") }, it.files.map(file))]);
  }

  function navLinks(edges, relation, name) {
    return edges.map((e) => h("a", { class: "nav-link", href: hashFor({ id: e.item.id }), "data-peek": e.item.id, "data-relation": relation },
      statusIcon(e.item.status), h("span", { class: "nav-name" }, PMO.moduleWord(e.item), ticks(e.item.title),
        h("span", { class: "nav-relation", text: name || tk("link", relation) }), PMO.edgeBadges(e))));
  }
  function navColumn(name, links) {
    return h("section", { class: "nav-column" }, h("h2", { class: "b2-label", text: name }), links);
  }
  function screenNavigation(it) {
    const parent = byId[it.parent], children = (kids[it.id] || []).filter((child) => child.kind === "screen");
    const upstream = [...navLinks(inEdges(it, "leads-to"), "reached-from"), ...navLinks(inEdges(it, "used-in"), "uses")];
    const context = [
      ...navLinks(parent && parent.kind === "screen" ? [{ item: parent }] : [], "parent", t("uiux.parent_screen", "Parent screen")),
      ...navLinks(children.map((child) => ({ item: child })), "child", t("uiux.child_screen", "Child screen")),
      ...navLinks(outEdges(it, "used-in"), "used-in"),
    ];
    const downstream = navLinks(outEdges(it, "leads-to"), "leads-to");
    if (upstream.length + context.length + downstream.length === 0) { return null; }
    return h("div", { class: "nav-strip" },
      navColumn(t("uiux.upstream", "Upstream"), upstream),
      navColumn(t("uiux.context", "Context"), context),
      navColumn(t("uiux.downstream", "Downstream"), downstream));
  }
  function storyStrip(it) {
    const steps = PMO.storyScreens(it);
    return steps.length ? h("nav", { class: "story-strip", "aria-label": t("uiux.covered_screens", "Covered screens") },
      steps.map(({ item: screen, number }) => h("a", { class: "b2-chip", href: hashFor({ id: screen.id }), "data-peek": screen.id },
        PMO.stepPin(number), statusIcon(screen.status), PMO.moduleWord(screen), ticks(screen.title)))) : null;
  }

  function item(root, it) {
    top(root, PMO.trail(it), it.id);
    root.appendChild(h("h1", { class: "d-title" }, ticks(it.title)));
    if (it.summary) { root.appendChild(PMO.sentence("p", "d-lead", it.summary)); }
    if (PMO.hasLife(it)) { root.appendChild(PMO.life(it)); }
    if (it.kind === "screen") { PMO.add(root, screenNavigation(it)); }
    if (it.kind === "story") { PMO.add(root, storyStrip(it)); }
    root.appendChild(facts(it));
    if (it.body) { root.appendChild(h("div", { class: "prose" }, PMO.markdown(it))); }
    files(root, it);
    PMO.refs(root, it);
  }

  // The place of a section in its own doc.
  function sectionNumber(it) { return it.number.split(".").slice(1).join("."); }
  // A doc is read whole: the picked section and everything under it, in the order of the file.
  function chapter(it, depth) {
    const parts = [h("h" + Math.min(6, depth + 1), { class: "ch ch-" + Math.min(2, depth) }, depth ? h("span", { class: "ch-num", text: sectionNumber(it) }) : null, ticks(it.title))];
    if (it.body) { parts.push(h("div", { class: "prose" }, PMO.markdown(it))); }
    return parts.concat((kids[it.id] || []).flatMap((k) => chapter(k, depth + 1)));
  }
  function doc(root, it) {
    const whole = PMO.docOf(it), title = whole.path || whole.title;
    top(root, whole === it ? title : t("doc.section_label", "{doc}, section {num}", { doc: title, num: sectionNumber(it) }), it.id);
    root.appendChild(h("article", { class: "paper" }, chapter(it, 0)));
  }

  function inspector(root, id) {
    const it = byId[id];
    if (!it) { root.appendChild(PMO.empty(id ? t("empty.no_item", "No item has the ID {id}.", { id }) : t("empty.pick_item", "Pick an item to see it in full."))); return; }
    if (["doc", "page", "section", "lead"].indexOf(it.kind) >= 0) { doc(root, it); } else { item(root, it); }
  }

  Object.assign(PMO, { inspector, sectionNumber });
})();
