// The pieces every panel is made of: a row, a row that has rows under it, and the sentence that opens a panel.
// A symbol or a place says what it can, and words are kept for names. Open always comes before completed, and completed goes quiet.
(function () {
  "use strict";
  const { h, state, hashFor, isClosed, isOpen, prio, icon } = PMO;

  // The signal colour means one thing on the whole page: open, and at P0 or P1.
  function urgent(it) { return isOpen(it) && prio(it) <= 1; }
  // A summary may name a command between backquotes: show it as code, and everything else as text.
  function ticks(text) { return text.split("`").map((s, i) => (i % 2 ? h("code", { text: s }) : s)); }
  function statusIcon(status) { return status ? icon("s-" + status, { title: status, cls: isClosed(status) ? "is-quiet" : "" }) : h("span", { class: "icon" }); }
  // A closed item shows no priority: there is nothing left to act on.
  function prioIcon(it) {
    if (!it.priority || !isOpen(it)) { return null; }
    return icon(it.priority.toLowerCase(), { title: it.priority, cls: urgent(it) ? "is-signal" : "is-quiet" });
  }

  /* ---- a row: one item on one line ---- */
  function rowClass(it, extra) {
    const cls = ["row"];
    if (it.status === "not-planned") { cls.push("is-dropped"); } else if (isClosed(it.status)) { cls.push("is-done"); }
    if (extra) { cls.push(extra); }
    return cls.join(" ");
  }
  function note(text) { return text ? h("span", { class: "row-note" }, ticks(text)) : null; }
  // opts: lead (a symbol in place of the status), note (quiet text after the title), meta (nodes before the priority), cls, depth.
  function row(it, opts) {
    opts = opts || {};
    return h("a", { class: rowClass(it, opts.cls), href: hashFor({ id: it.id }), "data-id": it.id, style: opts.depth ? "padding-left:" + (10 + 28 * opts.depth) + "px" : null },
      opts.lead || statusIcon(it.status),
      h("span", { class: "row-title" }, ticks(it.title)), note(opts.note),
      h("span", { class: "row-meta" }, opts.meta, prioIcon(it)));
  }

  /* ---- a row with rows under it: its arrow folds them away and brings them back ---- */
  // What the reader folded by hand, kept for as long as the page is open. Nothing starts folded.
  const folded = {};
  function isFolded(id) { return !!folded[id]; }
  function arrow(id) {
    return h("button", { class: "fold" + (isFolded(id) ? " is-folded" : ""), type: "button", "aria-expanded": String(!isFolded(id)), "aria-label": isFolded(id) ? "Unfold" : "Fold",
      onclick: () => { folded[id] = !isFolded(id); PMO.redraw(); } }, icon("chevron"));
  }
  // opts: lead, note, cls. The title opens the item, and the arrow folds its rows.
  function parent(it, opts) {
    return h("div", { class: rowClass(it, "is-parent" + (opts.cls ? " " + opts.cls : "")) },
      opts.lead,
      h("a", { class: "row-title", href: hashFor({ id: it.id }), "data-id": it.id }, ticks(it.title)), note(opts.note),
      h("span", { class: "row-meta" }, prioIcon(it), arrow(it.id)));
  }

  /* ---- what opens a panel: a sentence that says where things stand, then the ways to look ---- */
  function lead(root, first, more) {
    root.appendChild(h("p", { class: "lead" }, first, more ? [" ", h("span", { class: "lead-more", text: more })] : null));
  }
  // The eye hides what is completed. It starts open everywhere: a completed item is shown, lower down and quieter.
  function openOnly() { return state.open === "1"; }
  function choice(name, label, change, on) {
    return h("a", { class: "bar-view", href: hashFor(change), "aria-current": on ? "true" : null, title: label, "aria-label": label }, icon(name));
  }
  // views: the ways to look at this panel. hides: whether this view has completed items to hide.
  function bar(root, views, hides) {
    const now = state.view || views[0], on = openOnly();
    const eye = hides ? choice(on ? "eye-off" : "eye", on ? "Show completed items" : "Hide completed items", { open: on ? "" : "1" }, false) : null;
    root.appendChild(h("nav", { class: "bar", "aria-label": "View" },
      views.map((v) => choice(v, v[0].toUpperCase() + v.slice(1), { view: v === views[0] ? "" : v, id: "" }, v === now)), h("span", { class: "bar-gap" }), eye));
  }
  function head(nodes, cls) { return h("h2", { class: "head" + (cls ? " " + cls : "") }, nodes); }
  function empty(text, cmd) { return h("div", { class: "empty" }, h("p", { text: text }), cmd ? h("code", { class: "empty-cmd", text: cmd }) : null); }

  Object.assign(PMO, { urgent, ticks, statusIcon, prioIcon, row, parent, isFolded, lead, openOnly, bar, head, empty });
})();
