// The small pieces every panel is made of: a status mark, a row, a header, a group.
(function () {
  "use strict";
  const { h, state, hashFor, isClosed, isOpen } = PMO;

  // A mark is a pie that fills as an item moves through the stages.
  function mark(status) { return h("i", { class: "mk mk-" + (status || "none"), title: status || null }); }
  // A priority says how soon to act, so a closed item shows none.
  function prioTag(it) { return it.priority && isOpen(it) ? h("span", { class: "tag " + it.priority.toLowerCase(), text: it.priority }) : null; }
  // A summary may name a command between backquotes: show it as code, and everything else as text.
  function ticks(text) { return text.split("`").map((s, i) => (i % 2 ? h("code", { text: s }) : s)); }
  function pips(done, total) {
    const box = h("span", { class: "pips", title: done + " of " + total + " verified" });
    for (let i = 0; i < Math.min(total, 12); i++) { box.appendChild(h("i", { class: i < done ? null : "off" })); }
    return box;
  }

  // opts: lead (text in place of the number), note (muted text after the title), meta (nodes before the status), cls, depth.
  function row(it, opts) {
    opts = opts || {};
    const cls = "row" + (isClosed(it.status) ? " done" : "") + (opts.cls ? " " + opts.cls : "");
    return h("a", { class: cls, href: hashFor({ id: it.id }), "data-id": it.id, style: opts.depth ? "padding-left:" + (12 + 22 * opts.depth) + "px" : null },
      mark(it.status),
      h("span", { class: "num", text: opts.lead === undefined ? it.number : opts.lead }),
      h("span", { class: "title" }, ticks(it.title), opts.note ? h("small", { class: "note" }, ticks(opts.note)) : null),
      h("span", { class: "meta" }, opts.meta, prioTag(it), it.status ? h("span", { class: "st", text: it.status }) : null));
  }

  function seg(views) {
    const now = state.view || views[0];
    return h("nav", { class: "seg", "aria-label": "View" }, views.map((v) =>
      h("a", { href: hashFor({ view: v === views[0] ? "" : v, id: "" }), "aria-current": v === now ? "true" : null, text: v[0].toUpperCase() + v.slice(1) })));
  }
  // "Open only" hides what is verified or not planned. A board starts with it on, and a list with it off.
  function openOnly(byDefault) { return state.open ? state.open === "1" : byDefault; }
  function openToggle(byDefault) {
    const on = openOnly(byDefault);
    return h("a", { class: "toggle", href: hashFor({ open: on ? "0" : "1" }), role: "button", "aria-pressed": String(on), text: "Open only" });
  }
  function head(root, title, ...tools) { root.appendChild(h("header", { class: "head" }, h("h1", { text: title }), tools)); }
  function group(title, rows, note) {
    return h("section", { class: "group" }, h("h2", null, title, h("small", { text: note || String(rows.length) })), rows);
  }
  function empty(text, cmd) { return h("div", { class: "empty" }, h("p", { text: text }), cmd ? h("code", { text: cmd }) : null); }
  function shown(items, byDefault) { return openOnly(byDefault) ? items.filter(isOpen) : items; }

  Object.assign(PMO, { mark, prioTag, ticks, pips, row, seg, openOnly, openToggle, head, group, empty, shown });
})();
