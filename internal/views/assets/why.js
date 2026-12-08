// The three panels that keep what the work rests on. A decision says why, a design is a rule, and a screen is what a person sees.
(function () {
  "use strict";
  const { h, add, state, byId, hashFor, ofKind, out, into, openFirst, isAway, isClosed, folded, isFolded, ticks, icon, statusIcon, block, awayBlocks, empty, P } = PMO;

  /* ---- Decisions and Designs: a list that drops down. A line says what was chosen, and its symbols are what it affects. Pressed, it shows them as a tree of names. ---- */
  const WHOLE = "The whole product", MANY = 30, SYMBOLS = 6, CELLS = 3;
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

  function mark(t) { return t.status ? PMO.markOf(t) : PMO.kindIcon(t); }
  function tree(it) { return h("ul", { class: "why-tree" }, affects(it).flat().map((t) => h("li", { class: "why-leaf" }, h("a", { class: "why-tie", href: hashFor({ id: t.id }), "data-peek": t.id }, mark(t), h("span", null, PMO.kindWord(t), ticks(t.title)))))); }
  // Symbols of one look say no more than their number, so items with no status are one symbol and a count.
  function symbols(items, i) {
    if (!items.length) { return h("span", { class: "why-cell is-" + i }); }
    const one = items[0].kind === "bug" ? "issue" : items[0].kind, word = h("span", { class: "why-word", text: items.length === 1 ? one : one + "s" });
    const some = items.slice(0, items[0].status ? SYMBOLS : 1), more = items.length - some.length;
    const count = some.length < SYMBOLS ? items.length : "+" + more;
    return h("span", { class: "why-cell is-" + i }, word, some.map((t) => h("span", { class: "why-mark", "data-peek": more && !t.status ? null : t.id }, mark(t))), more ? h("span", { class: "ties-count", text: count }) : null);
  }
  // With no item open, a press drops the line down. Beside an open item the list is there to move by, so a press opens the next one.
  function press(it, key, shut) {
    return (e) => {
      const link = e.target.closest("a");
      if (e.metaKey || e.ctrlKey || (link && (state.id || !link.classList.contains("why-title")))) { return; }
      e.preventDefault();
      if (state.id) { PMO.go({ id: it.id }); return; }
      folded[key] = !shut;
      PMO.redraw();
    };
  }
  function line(it) {
    const key = "why:" + it.id, shut = isFolded(key, true);
    return h("div", { class: "why" + (shut ? "" : " is-down") + (isReplaced(it) ? " is-done" : ""), onclick: press(it, key, shut) },
      h("span", { class: "why-arrow" }, icon("chevron")),
      h("div", { class: "why-main" }, h("a", { class: "why-title", href: hashFor({ id: it.id }), "data-id": it.id, "aria-expanded": String(!shut) }, ticks(it.title)),
        it.summary ? PMO.sentence("div", "why-brief", it.summary) : null,
        shut ? null : [tree(it), h("a", { class: "why-open", href: hashFor({ id: it.id }) }, icon("docs"), "Read in full")]),
      shut ? affects(it).slice(0, CELLS).map(symbols) : null);
  }
  // A long list starts with its groups shut, so that all of them are seen at once, each with what its items affect together.
  function group(top, items, shut) {
    const key = "why-group:" + items[0].kind + ":" + (top ? top.id : ""), now = isFolded(key, shut && !items.some((it) => it.id === state.id));
    return h("section", { class: "why-group" },
      h("button", { class: "why-head", type: "button", "aria-expanded": String(!now), onclick: () => { folded[key] = !now; PMO.redraw(); } },
        h("span", { class: "why-arrow" }, icon("chevron")), h("span", { class: "why-group-name" }, top ? PMO.kindWord(top) : null, top ? ticks(top.title) : WHOLE, h("span", { class: "ties-count", text: PMO.plural(items.length, items[0].kind, items[0].kind + "s") })),
        now ? [0, 1, 2].map((i) => symbols(openFirst(uniq(items.flatMap((it) => affects(it)[i]))), i)) : null),
      now ? null : items.map(line));
  }
  function list(root, items) {
    const live = items.filter((it) => !isReplaced(it)), gone = items.filter(isReplaced);
    const tops = uniq(live.map(groupOf)).toSorted((a, b) => (a ? a.pos : Infinity) - (b ? b.pos : Infinity));
    add(root, [tops.map((t) => group(t, live.filter((it) => groupOf(it) === t), live.length > MANY)),
      block(items[0].kind + ":replaced", null, gone.map(line), { one: "replaced", shut: true })]);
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
