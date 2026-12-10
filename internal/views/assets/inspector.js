// The right pane: one item in full, or a doc to read.
(function () {
  "use strict";
  const { h, byId, kids, hashFor, ticks, icon } = PMO;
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
  // The two states of an item that has no life of its own: a milestone and a release.
  const REACHED = { milestone: ["not cleared yet", "cleared"], release: ["not out yet", "out"] };
  function stateName(it) { return (REACHED[it.kind] || ["open", "closed"])[Number(PMO.isClosed(it.status))]; }
  // What an eval must come to, and what it last came to.
  function evalFacts(dl, it) {
    if (it.kind !== "eval") { return; }
    fact(dl, "Result", [PMO.evalMark(it), PMO.evalState(it)]);
    fact(dl, "Target", it.target && ticks(it.target));
    fact(dl, "Last value", it.value && ticks(it.value));
  }
  // How far the item is, and what proved it. The map of its life says the status of an item, so only one without a map needs the word.
  function progressFacts(dl, it) {
    const group = PMO.progress(it).fs;
    fact(dl, "Status", it.status && !PMO.hasLife(it) ? [PMO.markOf(it), stateName(it)] : "");
    const waits = PMO.awaited(it);
    fact(dl, "Reached", waits.all.length ? [PMO.ring(waits.done, waits.all.length, RING), waits.done + " of " + waits.all.length] : "");
    fact(dl, "Verified", group.length ? [PMO.ring(PMO.verified(group), group.length, RING), PMO.verified(group) + " of " + group.length] : "");
    fact(dl, "Proof", it.proof && h("span", { class: "proof" }, ticks(it.proof)));
  }
  function sortFacts(dl, it) {
    fact(dl, "Priority", it.priority && [PMO.prioIcon(it), it.priority]);
    fact(dl, "Type", PMO.classOf(it) && [PMO.typeMark(it), PMO.classOf(it)]);
    fact(dl, "Effort", it.effort);
    fact(dl, "Tags", it.tags.join(", "));
  }
  function originFacts(dl, it) {
    const { added, changed } = it.time || {};
    fact(dl, "Added", added && PMO.moment(added));
    fact(dl, "Changed", changed && PMO.moment(changed));
    fact(dl, "File", it.path && h("code", { text: it.path }));
    fact(dl, "Was", it.was.join(", "));
  }
  function facts(it) {
    const dl = h("dl", { class: "facts" });
    [evalFacts, progressFacts, sortFacts, originFacts].forEach((part) => part(dl, it));
    return dl;
  }

  // A picture is small until it is pressed. Any other file is a line.
  function file(f) {
    if (!f.src) { return h("span", { class: "file" }, icon("docs", { cls: "is-quiet" }), h("code", { text: f.path }), h("span", { class: "file-size", text: f.size })); }
    const shot = h("button", { class: "shot", type: "button", title: f.path, "aria-label": "Enlarge " + f.name, onclick: () => shot.classList.toggle("is-large") }, h("img", { class: "shot-img", src: f.src, alt: f.name }));
    return shot;
  }
  function files(root, it) {
    if (it.files.length) { PMO.add(root, [h("h2", { class: "d-head", text: "Files " + it.files.length }), h("div", { class: "files" + (it.kind === "screen" ? " is-wide" : "") }, it.files.map(file))]); }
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
    const whole = PMO.docOf(it);
    top(root, (whole.path || whole.title) + (whole === it ? "" : ", section " + sectionNumber(it)), it.id);
    root.appendChild(h("article", { class: "paper" }, chapter(it, 0)));
  }

  function inspector(root, id) {
    const it = byId[id];
    if (!it) { root.appendChild(PMO.empty(id ? "No item has the ID " + id + "." : "Pick an item to see it in full.")); return; }
    if (["doc", "page", "section", "lead"].indexOf(it.kind) >= 0) { doc(root, it); } else { item(root, it); }
  }

  Object.assign(PMO, { inspector, sectionNumber });
})();
