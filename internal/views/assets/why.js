// The three panels that keep what the work rests on. A decision says why, a design is a rule, and a screen is what a person sees.
(function () {
  "use strict";
  const { h, add, byId, hashFor, ofKind, out, into, openFirst, isAway, isClosed, ticks, icon, statusIcon, block, awayBlocks, empty, P } = PMO;

  /* ---- Decisions and Designs: one column to read. Under each is one sentence, and what it affects as a tree. Nothing folds. ---- */
  const WHOLE = "The whole product";
  const uniq = (items) => Array.from(new Set(items)), known = new Map();
  function isReplaced(it) { return into(it, "replaces").length > 0; }
  function addedAt(it) { return it.time ? it.time.added || it.time.changed : 0; }
  function shaped(it, kind) { return out(it, "shapes").filter((t) => t.kind === kind); }
  // The issues and bugs that a link or a text ties to an item.
  function troubles(it) {
    const tied = P.linkTypes.flatMap((l) => out(it, l.name).concat(into(it, l.name)));
    return openFirst(uniq(tied.concat(PMO.mentions(it), PMO.mentionedBy(it)))).filter((t) => (t.kind === "issue" || t.kind === "bug") && !isAway(t));
  }
  // What an item affects, in four lists: features, rules or the decisions behind a rule, issues, and anything else. A rule reaches the features through its decisions.
  function look(it) {
    const why = into(it, "shapes"), rule = it.kind === "design";
    return [openFirst(uniq(rule ? why.flatMap((d) => shaped(d, "feature")) : shaped(it, "feature"))), rule ? why : shaped(it, "design"), troubles(it), out(it, "shapes").filter((t) => ["feature", "design", "issue", "bug"].indexOf(t.kind) < 0)];
  }
  function affects(it) { if (!known.has(it)) { known.set(it, look(it)); } return known.get(it); }

  // An item belongs to the group of features that it affects most, and to the whole product when it affects none.
  function topOf(f) { const up = byId[f.parent]; return up && up.kind === "feature" ? topOf(up) : f; }
  function groupOf(it) {
    const tops = affects(it)[0].map(topOf), count = (t) => tops.filter((x) => x === t).length;
    return uniq(tops).toSorted((a, b) => count(b) - count(a))[0];
  }

  function leaf(t) { return h("li", { class: "why-leaf" }, h("a", { class: "why-tie", href: hashFor({ id: t.id }), "data-peek": t.id }, t.status ? PMO.markOf(t) : PMO.kindIcon(t), h("span", null, PMO.kindWord(t), ticks(t.title)))); }
  function entry(it) {
    const ties = affects(it).flat();
    return h("div", { class: "why" + (isReplaced(it) ? " is-done" : "") }, h("a", { class: "why-title", href: hashFor({ id: it.id }), "data-id": it.id }, ticks(it.title)),
      it.summary ? PMO.sentence("div", "why-brief", it.summary) : null, ties.length ? h("ul", { class: "why-tree" }, ties.map(leaf)) : null);
  }
  function group(top, items) {
    return h("section", { class: "why-group" },
      h("h2", { class: "why-head" }, top ? PMO.kindWord(top) : null, top ? ticks(top.title) : WHOLE, h("span", { class: "ties-count", text: PMO.plural(items.length, items[0].kind, items[0].kind + "s") })),
      items.map(entry));
  }
  function list(root, items) {
    const live = items.filter((it) => !isReplaced(it)), tops = uniq(live.map(groupOf)).toSorted((a, b) => (a ? a.pos : Infinity) - (b ? b.pos : Infinity));
    const groups = tops.map((t) => {
      const own = live.filter((it) => groupOf(it) === t), section = group(t, own), places = section.querySelectorAll(".why-title");
      return { name: t ? ticks(t.title) : WHOLE, count: own.length, section, items: own.map((it, i) => ({ name: ticks(it.title), place: places[i] })) };
    });
    const all = h("div", { class: "why-all" }, groups.map((g) => g.section), block("replaced", null, items.filter(isReplaced).map(entry), { one: "replaced" }));
    root.appendChild(groups.length ? PMO.contents("Feature groups", groups, all) : all);
  }
  function decisions(root) {
    const all = ofKind("decision");
    if (!all.length) { root.appendChild(empty("No decision is kept yet. A decision is a choice that shapes what the product does, with its reason.")); return; }
    list(root, all.toSorted((a, b) => addedAt(b) - addedAt(a) || b.pos - a.pos));
  }
  function designs(root) {
    const all = ofKind("design");
    if (!all.length) { root.appendChild(empty("No design is kept yet. A design is a rule that all later work must follow.")); return; }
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
    return h("a", { class: "screen" + (isClosed(it.status) ? " is-done" : ""), href: hashFor({ id: it.id }), "data-id": it.id },
      cover(it), h("span", { class: "screen-name" }, statusIcon(it.status), h("span", { class: "row-title" }, ticks(it.title)), it.files.length > 1 ? h("span", { class: "screen-count", text: it.files.length }) : null));
  }
  function uiux(root) {
    const all = ofKind("screen"), live = all.filter((it) => !isAway(it) && !(PMO.openOnly() && isClosed(it.status)));
    if (!all.length) { root.appendChild(empty("No screen is kept yet. A screen is what a person sees in one place, with its pictures and the options that were tried.")); return; }
    root.appendChild(h("div", { class: "screens" }, openFirst(live).map(card)));
    if (!PMO.openOnly()) { add(root, awayBlocks("uiux", all, (it) => PMO.row(it, { note: it.summary }))); }
  }

  Object.assign(PMO.panels, { decisions: { render: decisions, wide: () => true }, designs: { render: designs, wide: () => true }, uiux: { render: uiux } });
})();
