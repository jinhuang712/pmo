// The three panels that keep what the work rests on. A decision says why, a design is a rule, and a screen is what a person sees.
(function () {
  "use strict";
  const { h, add, hashFor, ofKind, into, openFirst, isAway, isClosed, ticks, icon, statusIcon, block, awayBlocks, empty } = PMO;

  /* ---- Decisions and Designs: the choice or the rule, and under it the reason in full, since the reason is what is looked up ---- */
  function isReplaced(it) { return into(it, "replaces").length > 0; }
  function addedAt(it) { return it.time ? it.time.added || it.time.changed : 0; }
  function say(it) {
    return h("a", { class: "say" + (isReplaced(it) ? " is-done" : ""), href: hashFor({ id: it.id }), "data-id": it.id },
      h("span", { class: "say-title" }, ticks(it.title)), h("span", { class: "row-meta" }, PMO.when(it)),
      it.summary ? PMO.sentence("span", "say-why", it.summary) : null);
  }
  // A long list is read by subject: what has a tag stands under its first one, in the order the subjects came up, and what has none comes first.
  function bySubject(items) {
    const subject = (it) => it.tags[0] || "", first = (s) => Math.min(...items.filter((it) => subject(it) === s).map((it) => it.pos));
    const all = Array.from(new Set(items.map(subject))).toSorted((a, b) => Boolean(a) - Boolean(b) || first(a) - first(b));
    return all.map((s) => { const rows = items.filter((it) => subject(it) === s); return [s ? PMO.head([s[0].toUpperCase() + s.slice(1).replaceAll("-", " "), h("span", { class: "ties-count", text: rows.length })], "is-subject") : null, rows.map(say)]; });
  }
  function sayings(root, items) {
    const replaced = items.filter(isReplaced);
    add(root, [bySubject(items.filter((it) => !isReplaced(it))), block(root.id + ":" + items[0].kind, null, replaced.map(say), { one: "replaced", shut: true })]);
  }
  function decisions(root) {
    const all = ofKind("decision");
    if (!all.length) { root.appendChild(empty("No decision is kept yet. Keep a choice that shapes what the product does, with its reason:", "pmo add decision \"<what was chosen>\" --summary \"<why>\"")); return; }
    sayings(root, all.toSorted((a, b) => addedAt(b) - addedAt(a) || b.pos - a.pos));
  }
  function designs(root) {
    const all = ofKind("design");
    if (!all.length) { root.appendChild(empty("No rule is kept yet. Keep a rule that all later work must follow:", "pmo add design \"<the rule>\" --summary \"<why>\"")); return; }
    sayings(root, all);
  }

  /* ---- UI/UX: each screen as its picture ---- */
  // A picture much wider than the frame, such as one line of a page, is shown whole. Any other fills the frame from its top left.
  const STRIP = 2.5;
  function fit(e) { e.target.classList.toggle("is-strip", e.target.naturalWidth > STRIP * e.target.naturalHeight); }
  function cover(it) {
    const shot = it.files.findLast((f) => f.src);
    return h("span", { class: "cover" }, shot ? h("img", { class: "cover-img", src: shot.src, alt: "", onload: fit }) : icon("uiux", { cls: "is-quiet" }));
  }
  function card(it) {
    return h("a", { class: "screen" + (isClosed(it.status) ? " is-done" : ""), href: hashFor({ id: it.id }), "data-id": it.id },
      cover(it), h("span", { class: "screen-name" }, statusIcon(it.status), h("span", { class: "row-title" }, ticks(it.title)), it.files.length > 1 ? h("span", { class: "screen-count", text: it.files.length }) : null));
  }
  function uiux(root) {
    const all = ofKind("screen"), live = all.filter((it) => !isAway(it) && !(PMO.openOnly() && isClosed(it.status)));
    if (!all.length) { root.appendChild(empty("No screen is kept yet. Keep what a person sees, with its pictures and the options that were tried:", "pmo add screen \"<the place in the product>\"")); return; }
    root.appendChild(h("div", { class: "screens" }, openFirst(live).map(card)));
    if (!PMO.openOnly()) { add(root, awayBlocks("uiux", all, (it) => PMO.row(it, { note: it.summary }))); }
  }

  Object.assign(PMO.panels, { decisions: { render: decisions }, designs: { render: designs }, uiux: { render: uiux } });
})();
