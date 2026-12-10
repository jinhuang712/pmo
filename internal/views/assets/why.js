// The three panels that keep what the work rests on. A decision says why, a design is a rule, and a screen is what a person sees.
(function () {
  "use strict";
  const { h, add, byId, hashFor, ofKind, out, into, openFirst, isAway, isClosed, ticks, icon, statusIcon, block, awayBlocks, empty, place, P, t, tk } = PMO;

  /* ---- Decisions and Designs: one column to read. Under each is one sentence, and what it affects as a tree. Nothing folds. ---- */
  const WHOLE = t("why.whole_product", "The whole product");
  const uniq = (items) => Array.from(new Set(items)), known = new Map();
  function isReplaced(it) { return into(it, "replaces").length > 0; }
  function addedAt(it) { return it.time ? it.time.added || it.time.changed : 0; }
  function shaped(it, kind) { return out(it, "shapes").filter((dst) => dst.kind === kind); }
  // The issues and bugs that a link or a text ties to an item.
  function troubles(it) {
    const tied = P.linkTypes.flatMap((l) => out(it, l.name).concat(into(it, l.name)));
    return openFirst(uniq(tied.concat(PMO.mentions(it), PMO.mentionedBy(it)))).filter((dst) => (dst.kind === "issue" || dst.kind === "bug") && !isAway(dst));
  }
  // What an item affects, in four lists: features, rules or the decisions behind a rule, issues, and anything else. A rule reaches the features through its decisions.
  function look(it) {
    const why = into(it, "shapes"), rule = it.kind === "design";
    return [openFirst(uniq(rule ? why.flatMap((d) => shaped(d, "feature")) : shaped(it, "feature"))), rule ? why : shaped(it, "design"), troubles(it), out(it, "shapes").filter((dst) => ["feature", "design", "issue", "bug"].indexOf(dst.kind) < 0)];
  }
  function affects(it) { if (!known.has(it)) { known.set(it, look(it)); } return known.get(it); }

  // An item belongs to the group of features that it affects most, and to the whole product when it affects none.
  function topOf(f) { const up = byId[f.parent]; return up && up.kind === "feature" ? topOf(up) : f; }
  function groupOf(it) {
    const tops = affects(it)[0].map(topOf), count = (t) => tops.filter((x) => x === t).length;
    return uniq(tops).toSorted((a, b) => count(b) - count(a))[0];
  }

  function leaf(dst) { return h("li", { class: "why-leaf" }, h("a", { class: "why-tie", href: hashFor({ id: dst.id }), "data-peek": dst.id }, PMO.leadOf(dst), h("span", null, PMO.kindWord(dst), ticks(dst.title)))); }
  function entry(it) {
    const ties = affects(it).flat(), title = h("a", { class: "why-title", href: hashFor({ id: it.id }), "data-id": it.id }, ticks(it.title));
    if (!isReplaced(it)) { place(title, { name: ticks(it.title), sub: true }); }
    return h("div", { class: "why" + (isReplaced(it) ? " is-done" : "") }, title,
      it.summary ? PMO.sentence("div", "why-brief", it.summary) : null, ties.length ? h("ul", { class: "why-tree" }, ties.map(leaf)) : null);
  }
  function group(top, items) {
    const kind = items[0].kind, label = items.length === 1 ? tk("kind", kind, kind) : tk("kind_many", kind, kind + "s");
    const box = h("section", { class: "why-group" },
      h("h2", { class: "why-head" }, top ? PMO.kindWord(top) : null, top ? ticks(top.title) : WHOLE, h("span", { class: "ties-count", text: items.length + " " + label })),
      items.map(entry));
    return place(box, { name: top ? ticks(top.title) : WHOLE, count: items.length });
  }
  function list(root, items) {
    const live = items.filter((it) => !isReplaced(it)), tops = uniq(live.map(groupOf)).toSorted((a, b) => (a ? a.pos : Infinity) - (b ? b.pos : Infinity));
    add(root, h("div", { class: "why-all" }, tops.map((dst) => group(dst, live.filter((it) => groupOf(it) === dst))), block("replaced", null, items.filter(isReplaced).map(entry), { one: t("block.replaced", "replaced") })));
  }
  function decisions(root) {
    const all = ofKind("decision");
    if (!all.length) { root.appendChild(empty(t("empty.decisions", "No decision is kept yet. A decision is a choice that shapes what the product does, with its reason."))); return; }
    list(root, all.toSorted((a, b) => addedAt(b) - addedAt(a) || b.pos - a.pos));
  }
  function designs(root) {
    const all = ofKind("design");
    if (!all.length) { root.appendChild(empty(t("empty.designs", "No design is kept yet. A design is a rule that all later work must follow."))); return; }
    list(root, all);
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
    const box = h("a", { class: "screen" + (isClosed(it.status) ? " is-done" : ""), href: hashFor({ id: it.id }), "data-id": it.id },
      cover(it), h("span", { class: "screen-name" }, statusIcon(it.status), h("span", { class: "row-title" }, ticks(it.title)), it.files.length > 1 ? h("span", { class: "screen-count", text: it.files.length }) : null));
    return place(box, { name: ticks(it.title), sub: true });
  }
  function uiux(root) {
    const all = ofKind("screen"), live = all.filter((it) => !isAway(it) && !(PMO.openOnly() && isClosed(it.status)));
    if (!all.length) { root.appendChild(empty(t("empty.uiux", "No screen is kept yet. A screen is what a person sees in one place, with its pictures and the options that were tried."))); return; }
    root.appendChild(h("div", { class: "screens" }, openFirst(live).map(card)));
    if (!PMO.openOnly()) { add(root, awayBlocks("uiux", all, (it) => PMO.row(it, { note: it.summary }))); }
  }

  Object.assign(PMO.panels, {
    decisions: { render: decisions, contents: () => t("field.feature_groups", "Feature groups") },
    designs: { render: designs, contents: () => t("field.feature_groups", "Feature groups") },
    uiux: { render: uiux, contents: () => t("contents.screens", "Screens") },
  });
})();
