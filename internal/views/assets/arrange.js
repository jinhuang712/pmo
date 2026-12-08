// How a list of work is arranged: what it keeps, what it is grouped by and what it is sorted by. Each is a button in the bar, with a menu under it.
// The choice is kept in the URL, so a page that is loaded again or sent to someone shows the same list.
(function () {
  "use strict";
  const { h, add, state, hashFor, byId, isOpen, isClosed, isAway, prio, stage, into, out, openFirst, icon, statusIcon, prioMark, classOf, place, P } = PMO;
  const ISSUE_CLASSES = ["discussion", "bug", "todo"], LIST = ["status", "priority", "type", "checkpoint", "effort", "tag"];

  /* ---- the fields of an item ---- */
  function capital(s) { return s && s[0].toUpperCase() + s.slice(1); }
  function noPrio() { return icon("p9", { title: "no priority", cls: "is-quiet" }); }
  // The checkpoint that an item belongs to: the one that delivers it, the one it blocks, or that of the item it sits under.
  function checkpointOf(it) {
    const own = into(it, "delivers").concat(out(it, "blocks")).find((x) => x.kind === "checkpoint");
    return own || (byId[it.parent] ? checkpointOf(byId[it.parent]) : null);
  }
  function checkpoints(items) { return openFirst(Array.from(new Set(items.map(checkpointOf).filter(Boolean)))).map((cp) => cp.id).concat([""]); }
  function typesOf(items) { return items.some((it) => it.kind === "feature") ? P.classes : ISSUE_CLASSES; }
  // The plain type has no symbol, in a row or over a group.
  function typeMark(c) { return c === P.plainClass ? statusIcon("") : icon(ISSUE_CLASSES.indexOf(c) >= 0 ? c : "t-" + c, { title: c, cls: "is-quiet" }); }
  // many: the name of the groups. values: the groups in order. of: the groups an item is in. mark and name: how a group is shown. word: the group has no symbol that says it.
  // apart: a closed item has no place in these groups, since nothing is left to act on, so the closed ones follow in a block of their own.
  const FIELDS = {
    status: { one: "Status", many: "Stages", sym: "f-status", values: () => P.statuses.map((s) => s.name), of: (it) => [it.status], mark: statusIcon, name: (s) => capital(s.replace("-", " ")) },
    priority: { one: "Priority", many: "Priorities", sym: "f-priority", values: () => P.priorities.concat([""]), of: (it) => (isOpen(it) ? [it.priority] : []), mark: (p) => (p ? prioMark(p) : noPrio()), name: (p) => p || "No priority", apart: true, said: "prio" },
    type: { one: "Type", many: "Types", sym: "f-type", values: typesOf, of: (it) => [classOf(it) || P.plainClass], mark: typeMark, name: capital, apart: true, said: "type" },
    checkpoint: { one: "Checkpoint", many: "Checkpoints", sym: "roadmap", values: checkpoints, of: (it) => [(checkpointOf(it) || { id: "" }).id], mark: (id) => (id ? PMO.markOf(byId[id]) : statusIcon("")), name: (id) => (id ? PMO.ticks(byId[id].title) : "No checkpoint"), word: true, said: "checkpoint" },
    effort: { one: "Effort", many: "Efforts", sym: "f-effort", values: () => P.efforts.concat([""]), of: (it) => [it.effort], mark: () => statusIcon(""), name: (e) => e || "No effort", word: true },
    tag: { one: "Tag", many: "Tags", sym: "f-tag", values: (items) => Array.from(new Set(items.flatMap((it) => it.tags))).toSorted().concat([""]), of: (it) => (it.tags.length ? it.tags : [""]), mark: () => statusIcon(""), name: (t) => t || "No tag", word: true },
    tree: { one: "Feature group", many: "Feature groups", sym: "features" },
    none: { one: "No group", many: "Items", sym: "list", values: () => ["all"], of: () => ["all"] },
  };
  // A field by which every item is the same arranges nothing.
  function varies(field, items) { return new Set(items.flatMap(FIELDS[field].of)).size > 1; }
  function groupsOf(field, items) {
    const f = FIELDS[field];
    return f.values(items).map((key) => ({ key, rows: items.filter((it) => f.of(it).indexOf(key) >= 0) })).filter((g) => g.rows.length);
  }

  /* ---- what the list keeps: any of the values picked for a field, in every field that has a pick ---- */
  // A pick is a field and a value, such as "priority.P1". One that names no field here comes from an old link and counts for nothing.
  function fieldOf(pick) { return pick.split(".")[0]; }
  function picks() { return state.pick.split(",").filter((p) => LIST.indexOf(fieldOf(p)) >= 0); }
  function keeps(it) {
    const all = picks();
    return all.every((p) => all.some((q) => fieldOf(q) === fieldOf(p) && FIELDS[fieldOf(q)].of(it).indexOf(q.slice(q.indexOf(".") + 1)) >= 0));
  }
  // not: fields whose picks go with this one.
  function toggled(pick, not) {
    const all = picks().filter((p) => !not || not.indexOf(fieldOf(p)) < 0);
    return (all.indexOf(pick) >= 0 ? all.filter((p) => p !== pick) : all.concat([pick])).join(",");
  }

  /* ---- the order: one field after another, each up or down ---- */
  function last(i) { return i < 0 ? Infinity : i; }
  const RANKS = {
    priority: (it) => (isOpen(it) ? prio(it) : Infinity), status: stage, type: (it) => last(P.classes.concat(ISSUE_CLASSES).indexOf(classOf(it))), effort: (it) => last(P.efforts.indexOf(it.effort)),
    changed: (it) => (it.time ? -it.time.changed : Infinity),
  };
  const SORTS = { priority: "Priority", status: "Status", type: "Type", effort: "Effort", changed: "Last change", title: "Title" }, SORT_SYMBOLS = { changed: "clock", title: "letters" };
  function sorts() { return state.sort.split(",").map((s) => ({ field: s.replace("-", ""), down: s[0] === "-" })).filter((s) => SORTS[s.field]); }
  function compare(field, a, b) {
    if (field === "title") { return a.title.localeCompare(b.title); }
    const x = RANKS[field](a), y = RANKS[field](b);
    return x === y ? 0 : x - y;
  }
  // Open comes before completed, unless the reader sorts by status. usual: the fields that sort a list when the reader has picked none.
  function ordered(items, usual) {
    const by = sorts().length ? sorts() : (usual || []).map((field) => ({ field })), staged = by.some((s) => s.field === "status");
    return items.toSorted((a, b) => {
      const first = staged ? 0 : isClosed(a.status) - isClosed(b.status);
      return first || by.reduce((d, s) => d || (s.down ? -1 : 1) * compare(s.field, a, b), 0) || a.pos - b.pos;
    });
  }
  function canSort(field, items) {
    if (field === "title") { return true; }
    return field === "changed" ? items.some((it) => it.time) : varies(field, items);
  }
  // A press sorts by the field, the next turns it round, and the third lets it go.
  function nextSort(field) {
    const all = state.sort ? state.sort.split(",") : [], at = all.findIndex((s) => s.replace("-", "") === field);
    if (at < 0) { return all.concat([field]).join(","); }
    return (all[at] === field ? all.with(at, "-" + field) : all.toSpliced(at, 1)).join(",");
  }

  /* ---- the menus ---- */
  // shown: the menu that is open. touched: the line that was pressed last, which keeps the focus when the page is drawn again. scrolled: how far down its menu was.
  let shown = "", touched = "", scrolled = 0;
  function closeMenu() {
    const was = shown, menu = document.querySelector(".menu");
    shown = "";
    if (menu) {
      menu.previousSibling.setAttribute("aria-expanded", "false");
      if (menu.contains(document.activeElement)) { menu.previousSibling.focus(); }
      menu.remove();
    }
    return !!was;
  }
  function line(key, change, on, parts) {
    const a = h("a", { class: "menu-line", href: hashFor(change), "aria-current": on ? "true" : null, onclick: () => { touched = key; scrolled = a.parentNode.scrollTop; } }, parts);
    if (key && touched === key) { touched = ""; queueMicrotask(() => { a.parentNode.scrollTop = scrolled; a.focus({ preventScroll: true }); }); }
    return a;
  }
  function label(text) { return h("span", { class: "menu-name fades" }, text); }
  function filterMenu(items, fields) {
    const on = picks();
    return [line("clear", { pick: "" }, !on.length, [icon("list"), label("Everything"), h("span", { class: "ties-count", text: items.length })]),
      fields.filter((f) => varies(f, items)).map((f) => [h("p", { class: "menu-head", text: FIELDS[f].one }),
        groupsOf(f, items).map((g) => line(f + "." + g.key, { pick: toggled(f + "." + g.key) }, on.indexOf(f + "." + g.key) >= 0, [FIELDS[f].mark(g.key), label(FIELDS[f].name(g.key)), h("span", { class: "ties-count", text: g.rows.length })]))])];
  }
  // A list has one grouping, so a press settles it and shuts the menu.
  function groupMenu(items, fields, now) {
    const all = fields.filter((f) => !FIELDS[f].values || f === "none" || varies(f, items)).map((f) => line("", { group: f === fields[0] ? "" : f }, f === now, [icon(FIELDS[f].sym), label(FIELDS[f].one)]));
    all.forEach((a) => a.addEventListener("click", () => { shown = ""; if (a.hasAttribute("aria-current")) { PMO.redraw(); } }));
    return all;
  }
  function sortMenu(items) {
    const by = sorts();
    return Object.keys(SORTS).filter((f) => canSort(f, items)).map((f) => {
      const at = by.findIndex((s) => s.field === f);
      return line("sort." + f, { sort: nextSort(f) }, at >= 0, [icon(SORT_SYMBOLS[f] || FIELDS[f].sym), label(SORTS[f]), at < 0 ? null : [h("span", { class: "ties-count", text: by.length > 1 ? at + 1 : "" }), icon("chevron", { cls: by[at].down ? "is-up" : "" })]]);
    });
  }
  function press(key) {
    const again = shown === key;
    closeMenu();
    shown = again ? "" : key;
    PMO.redraw();
    document.querySelector("[data-tool=" + key + "]").focus({ preventScroll: true });
  }
  // The arrows go through the open menu, and not through the list behind it.
  function walk(e) {
    const by = { ArrowDown: 1, ArrowUp: -1 }[e.key], lines = Array.from(e.currentTarget.querySelectorAll(".menu-line"));
    if (!by || !lines.length) { return; }
    e.preventDefault();
    e.stopPropagation();
    lines[Math.max(0, Math.min(lines.length - 1, lines.indexOf(document.activeElement) + by))].focus();
  }
  // says: the name of the button. lit: what it does now, as a number or a symbol, or nothing.
  function tool(key, says, lit, fill) {
    const open = shown === key;
    return h("div", { class: "tool", onkeydown: walk },
      h("button", { class: "bar-view", type: "button", "data-tool": key, title: says, "aria-label": says, "aria-expanded": String(open), "aria-current": lit ? "true" : null, onclick: () => press(key) },
        icon(key), lit ? h("span", { class: "tool-count" }, lit) : null),
      open ? h("div", { class: "menu", role: "group", "aria-label": says }, fill()) : null);
  }
  // fields: what the list can be grouped by, its usual one first. A view with no such field, which is the matrix, can only be filtered.
  function groupBy(fields) { return fields.indexOf(state.group) >= 0 ? state.group : fields[0]; }
  function tools(items, fields) {
    const now = groupBy(fields), filter = tool("filter", "Filter", picks().length, () => filterMenu(items, LIST));
    return h("div", { class: "tools" }, filter, now ? [tool("group", "Group", now === fields[0] ? "" : icon(FIELDS[now].sym), () => groupMenu(items, fields, now)), tool("sort", "Sort", sorts().length, () => sortMenu(items))] : null);
  }
  document.addEventListener("click", (e) => { if (shown && !e.target.closest(".tool")) { closeMenu(); } });

  /* ---- a list in groups ---- */
  function nothing() { return PMO.empty(picks().length ? "Nothing here passes the filter." : "Nothing here is open."); }
  // key: the name of the list. usual: the fields that sort it. toRow: draws an item, and is told what its group says already.
  function grouped(root, { key, all, fields, usual, toRow }) {
    const by = groupBy(fields), f = FIELDS[by], kept = all.filter((it) => keeps(it) && (!PMO.openOnly() || isOpen(it))), live = kept.filter((it) => !isAway(it));
    if (!kept.length) { root.appendChild(nothing()); return; }
    const draw = (items) => ordered(items, usual).map((it) => toRow(it, f.said));
    groupsOf(by, f.apart ? live.filter(isOpen) : live).forEach((g) => {
      const say = { mark: f.mark && f.mark(g.key), name: f.name && f.name(g.key), count: g.rows.length, done: by === "checkpoint" && !!g.key && !isOpen(byId[g.key]) };
      add(root, [f.name ? place(PMO.head([f.mark(g.key), h("span", null, by === "checkpoint" && g.key ? PMO.kindWord(byId[g.key]) : null, f.name(g.key))]), say) : null, draw(g.rows)]);
    });
    add(root, [f.apart ? PMO.block(key + ":closed", statusIcon("verified"), draw(live.filter((it) => !isOpen(it))), { one: "verified" }) : null,
      PMO.awayBlocks(key, kept, (it) => toRow(it, f.said))]);
  }

  Object.assign(PMO, { FIELDS, noPrio, nothing, groupsOf, groupBy, picks, keeps, toggled, sorts, ordered, tools, grouped, closeMenu });
})();
