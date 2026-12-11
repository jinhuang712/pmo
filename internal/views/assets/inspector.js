// The right pane: one item in full, or a doc to read.
(function () {
  "use strict";
  const { h, byId, kids, hashFor, ticks, icon, t, tk } = PMO;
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

  // A picture is small until it is pressed. Any other file is a line.
  function file(f) {
    if (!f.src) { return h("span", { class: "file" }, icon("docs", { cls: "is-quiet" }), h("code", { text: f.path }), h("span", { class: "file-size", text: f.size })); }
    const shot = h("button", { class: "shot", type: "button", title: f.path, "aria-label": t("action.enlarge", "Enlarge {name}", { name: f.name }), onclick: () => shot.classList.toggle("is-large") }, h("img", { class: "shot-img", src: f.src, alt: f.name }));
    return shot;
  }
  function files(root, it) {
    if (it.files.length) { PMO.add(root, [h("h2", { class: "d-head", text: t("section.files", "Files {n}", { n: it.files.length }) }), h("div", { class: "files" + (it.kind === "screen" ? " is-wide" : "") }, it.files.map(file))]); }
  }

  function item(root, it) {
    top(root, PMO.trail(it), it.id);
    root.appendChild(h("h1", { class: "d-title" }, ticks(it.title)));
    if (it.summary) { root.appendChild(PMO.sentence("p", "d-lead", it.summary)); }
    if (PMO.hasLife(it)) { root.appendChild(PMO.life(it)); }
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
