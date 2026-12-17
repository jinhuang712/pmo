// How a list of work is arranged. What it keeps and what it is grouped by lie open on the page, and only the order has a menu, which is short.
// The choice is kept in the URL, so a page that is loaded again or sent to someone shows the same list.
(function () {
  "use strict";
  const { h, add, state, hashFor, byId, isOpen, isClosed, isAway, prio, stage, into, out, openFirst, icon, statusIcon, prioMark, classOf, typeIcon, ISSUE_CLASSES, place, choice, openOnly, P, t, tk } = PMO;
  // PICKED are the fields that filter: each value of theirs has a symbol. They stand in the order that a row has them in.
  const PICKED = ["priority", "type", "status"], GROUPS = ["tree"].concat(PICKED, ["checkpoint", "effort", "tag"]);

  /* ---- the fields of an item ---- */
  function capital(s) { return s && s[0].toUpperCase() + s.slice(1); }
  function noPrio() { return icon("p9", { title: t("priority.none", "no priority"), cls: "is-quiet" }); }
  // The checkpoint that an item belongs to: the one that delivers it, the one it blocks, or that of the item it sits under.
  function checkpointOf(it) {
    const own = into(it, "delivers").concat(out(it, "blocks")).find((x) => x.kind === "checkpoint");
    return own || (byId[it.parent] ? checkpointOf(byId[it.parent]) : null);
  }
  function checkpoints(items) { return openFirst(Array.from(new Set(items.map(checkpointOf).filter(Boolean)))).map((cp) => cp.id).concat([""]); }
  // The types in their order, and after them any that the page does not know, so that no item is left out.
  function typesOf(items) { return Array.from(new Set((items.some((it) => it.kind === "feature") ? P.classes : ISSUE_CLASSES).concat(items.map(classOf).filter(Boolean)))); }
  // many: the name of the groups. values: the groups in order. of: the groups an item is in. mark and name: how a group is shown. word: the group has no symbol that says it.
  // apart: a closed item has no place in these groups, since nothing is left to act on, so the closed ones follow in a block of their own.
  const FIELDS = {
    status: { one: t("field.status", "status"), many: t("field.stages", "Stages"), values: () => P.statuses.map((s) => s.name), of: (it) => [it.status], mark: statusIcon, name: (s) => tk("status", s, capital(s.replace("-", " "))) },
    priority: { one: t("field.priority", "priority"), many: t("field.priorities", "Priorities"), values: () => P.priorities.concat([""]), of: (it) => (isOpen(it) ? [it.priority] : []), mark: (p) => (p ? prioMark(p) : noPrio()), name: (p) => p || t("field.no_priority", "No priority"), apart: true, said: "prio" },
    type: { one: t("field.type", "type"), many: t("field.types", "Types"), values: typesOf, of: (it) => [classOf(it) || P.plainClass], mark: (c) => typeIcon(c) || statusIcon(""), name: (c) => tk("type", c, capital(c)), apart: true, said: "type" },
    checkpoint: { one: t("field.checkpoint", "checkpoint"), many: t("field.checkpoints", "Checkpoints"), values: checkpoints, of: (it) => [(checkpointOf(it) || { id: "" }).id], mark: (id) => (id ? PMO.markOf(byId[id]) : statusIcon("")), name: (id) => (id ? PMO.ticks(byId[id].title) : t("field.no_checkpoint", "No checkpoint")), word: true, said: "checkpoint" },
    effort: { one: t("field.effort", "effort"), many: t("field.efforts", "Efforts"), values: () => P.efforts.concat([""]), of: (it) => [it.effort], mark: () => statusIcon(""), name: (e) => (e ? tk("effort", e, e) : t("field.no_effort", "No effort")), word: true },
    tag: { one: t("field.tag", "tag"), many: t("field.tags", "Tags"), values: (items) => Array.from(new Set(items.flatMap((it) => it.tags))).toSorted().concat([""]), of: (it) => (it.tags.length ? it.tags : [""]), mark: () => statusIcon(""), name: (tag) => tag || t("field.no_tag", "No tag"), word: true },
    tree: { one: t("field.feature_group", "feature group"), many: t("field.feature_groups", "Feature groups") },
    none: { many: t("field.items", "Items"), values: () => ["all"], of: () => ["all"] },
  };
  function isIn(it, field, key) { return FIELDS[field].of(it).indexOf(key) >= 0; }
  // A field by which every item is the same arranges nothing.
  function varies(field, items) { return new Set(items.flatMap(FIELDS[field].of)).size > 1; }
  function groupsOf(field, items) { return FIELDS[field].values(items).map((key) => ({ key, rows: items.filter((it) => isIn(it, field, key)) })).filter((g) => g.rows.length); }

  /* ---- what the list keeps: any of the values picked in one field, and that for every field with a pick ---- */
  // A pick is a field and a value, such as "priority.P1". One that names no field here comes from an old link and counts for nothing.
  function fieldOf(pick) { return pick.split(".")[0]; }
  function picks() { return state.pick.split(",").filter((p) => PICKED.indexOf(fieldOf(p)) >= 0); }
  function passes(it, all) { return all.every((p) => all.some((q) => fieldOf(q) === fieldOf(p) && isIn(it, fieldOf(q), q.split(".")[1]))); }
  function keeps(it) { return passes(it, picks()); }
  // How many of these items the list would show. It follows the picks in the other fields. The priority and the type count what is open, until the reader asks for a stage.
  function countOf(field, here) {
    const others = picks().filter((p) => fieldOf(p) !== field), all = field === "status" || others.some((p) => fieldOf(p) === "status");
    return here.filter((it) => passes(it, others) && (isOpen(it) || (all && !openOnly()))).length;
  }
  // A value with its number, which a press picks and the next lets go. It stays in its place, pale, while the picks leave nothing of it, and its number keeps its room, so that nothing moves under the pointer.
  function keyOf(field, key, items) {
    const on = picks(), pick = field + "." + key, lit = on.indexOf(pick) >= 0, here = items.filter((it) => isIn(it, field, key)), n = countOf(field, here);
    if (!lit && !here.some((it) => field === "status" || isOpen(it))) { return null; }
    const pale = !lit && (!n || on.some((p) => fieldOf(p) === field)), next = lit ? on.filter((p) => p !== pick) : on.concat([pick]);
    return h("a", { class: "key" + (pale ? " is-off" : ""), href: hashFor({ pick: next.join(",") }), "aria-current": lit ? "true" : null, title: n + " " + FIELDS[field].name(key) }, FIELDS[field].mark(key), h("b", { class: "key-num", style: "min-width:" + String(here.length).length + "ch", text: n }));
  }
  function keys(items) {
    const open = items.filter(isOpen), on = picks().map(fieldOf), shown = PICKED.filter((f) => f === "status" || on.indexOf(f) >= 0 || varies(f, open));
    return shown.map((f) => h("span", { class: "keys", role: "group", "aria-label": t("aria.filter_by", "Filter by {field}", { field: FIELDS[f].one }) }, FIELDS[f].values(items).filter((v) => v !== P.plainClass).map((v) => keyOf(f, v, items))));
  }

  /* ---- the order: one field, up or down. What it leaves equal stays in the usual order of the list. ---- */
  function last(i) { return i < 0 ? Infinity : i; }
  const RANKS = { priority: (it) => (isOpen(it) ? prio(it) : Infinity), status: stage, effort: (it) => last(P.efforts.indexOf(it.effort)), changed: (it) => (it.time ? -it.time.changed : Infinity) };
  const SORTS = { priority: [t("sort.priority", "Priority"), "f-priority"], status: [t("sort.status", "Status"), "f-status"], effort: [t("sort.effort", "Effort"), "f-effort"], changed: [t("sort.changed", "Last change"), "clock"], title: [t("sort.title", "Title"), "letters"] };
  function sorted() {
    const field = state.sort.replace("-", "");
    return SORTS[field] ? { field, down: state.sort[0] === "-" } : null;
  }
  function compare(field, a, b) {
    if (field === "title") { return a.title.localeCompare(b.title); }
    const x = RANKS[field](a), y = RANKS[field](b);
    return x === y ? 0 : x - y;
  }
  // Open comes before completed, unless the reader sorts by status.
  function ordered(items, usual) {
    const now = sorted(), by = (now ? [now] : []).concat((usual || []).map((field) => ({ field }))), staged = now && now.field === "status";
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
  function nextSort(field) { return { [field]: "-" + field, ["-" + field]: "" }[state.sort] ?? field; }

  // shown: whether the menu is open. touched: the line that was pressed last, which keeps the focus when the page is drawn again.
  let shown = false, touched = "";
  function closeMenu() {
    const was = shown, menu = document.querySelector(".menu");
    shown = false;
    if (menu) {
      menu.previousSibling.setAttribute("aria-expanded", "false");
      if (menu.contains(document.activeElement)) { menu.previousSibling.focus(); }
      menu.remove();
    }
    return was;
  }
  function sortLine(field, now) {
    const [name, sym] = SORTS[field], on = now && now.field === field;
    const a = h("a", { class: "menu-line", href: hashFor({ sort: nextSort(field) }), "aria-current": on ? "true" : null, onclick: () => { touched = field; } }, icon(sym), h("span", { class: "menu-name", text: name }), on ? icon("chevron", { cls: now.down ? "is-up" : "" }) : null);
    if (touched === field) { touched = ""; queueMicrotask(() => a.focus({ preventScroll: true })); }
    return a;
  }
  function press() {
    if (!closeMenu()) { shown = true; }
    PMO.redraw();
    document.querySelector(".tool > button").focus({ preventScroll: true });
  }
  // The arrows go through the open menu, and not through the list behind it.
  function walk(e) {
    const by = { ArrowDown: 1, ArrowUp: -1 }[e.key], lines = Array.from(e.currentTarget.querySelectorAll(".menu-line"));
    if (!by || !lines.length) { return; }
    e.preventDefault();
    e.stopPropagation();
    lines[Math.max(0, Math.min(lines.length - 1, lines.indexOf(document.activeElement) + by))].focus();
  }
  const SHORT_FIELD = {
    tree: t("field.short.tree", "Tree"),
    priority: t("field.short.priority", "Priority"),
    type: t("field.short.type", "Type"),
    status: t("field.short.status", "Status"),
    checkpoint: t("field.short.checkpoint", "Checkpoint"),
    effort: t("field.short.effort", "Effort"),
    tag: t("field.short.tag", "Tag"),
  };
  function sortTool(items) {
    const now = sorted(), sortText = now ? t("sort.short_by", "Sort: {field}", { field: SORTS[now.field][0] }) : t("sort.short", "Sort");
    return h("div", { class: "tool", onkeydown: walk },
      h("button", { class: "bar-view has-label", type: "button", title: t("action.sort", "Sort"), "aria-label": t("action.sort", "Sort"), "aria-expanded": String(shown), "aria-current": now ? "true" : null, onclick: press },
        icon("sort", { cls: now && now.down ? "is-flipped" : "" }), h("span", { class: "bar-label", text: sortText })),
      shown ? h("div", { class: "menu", role: "group", "aria-label": t("action.sort", "Sort") }, Object.keys(SORTS).filter((f) => canSort(f, items)).map((f) => sortLine(f, now))) : null);
  }
  document.addEventListener("click", (e) => { if (shown && !e.target.closest(".tool")) { closeMenu(); } });

  /* ---- the groups: a button for each field, and one more press on the lit one takes the groups away ---- */
  // usual: what the view is grouped by at first. A tree is offered only where it is the usual one, and a board always has its columns.
  function groupBy(items, usual) {
    const board = state.view === "board", offered = GROUPS.filter((f) => f === usual || (f !== "tree" && varies(f, items)));
    return { board, offered, usual, now: offered.concat(board ? [] : ["none"]).indexOf(state.group) < 0 ? usual : state.group };
  }
  function groupButton(f, { board, usual, now }) {
    const text = f === now ? SHORT_FIELD[f] : null;
    if (f === now && !board) { return choice("f-" + f, t("action.no_groups", "No groups"), { group: "none" }, true, text); }
    return choice("f-" + f, t("action.group_by", "Group by {field}", { field: FIELDS[f].one }), { group: f === usual ? "" : f }, f === now, text);
  }
  function tools(items, groups) {
    return [h("div", { class: "tools", role: "group", "aria-label": t("aria.group", "Group") }, h("span", { class: "tools-label", text: t("action.group_prefix", "Group") }), groups.offered.map((f) => groupButton(f, groups))), h("div", { class: "tools" }, sortTool(items))];
  }

  /* ---- a list in groups ---- */
  function nothing() { return PMO.empty(picks().length ? t("empty.filtered", "No matching items.") : t("empty.open", "No open items."), picks().length ? "search" : "eye-off"); }
  // key: the name of the list. by: the field of its groups. usual: the fields that sort it. toRow: draws an item, and is told what its group says already.
  function grouped(root, by, { key, all, usual, toRow }) {
    const f = FIELDS[by], kept = all.filter((it) => keeps(it) && (!openOnly() || isOpen(it))), live = kept.filter((it) => !isAway(it));
    if (!kept.length) { root.appendChild(nothing()); return; }
    const draw = (items) => ordered(items, usual).map((it) => toRow(it, f.said));
    groupsOf(by, f.apart ? live.filter(isOpen) : live).forEach((g) => {
      const say = { mark: f.mark && f.mark(g.key), name: f.name && f.name(g.key), count: g.rows.length, done: by === "checkpoint" && !!g.key && !isOpen(byId[g.key]) };
      add(root, [f.name ? place(PMO.head([f.mark(g.key), h("span", null, by === "checkpoint" && g.key ? PMO.kindWord(byId[g.key]) : null, f.name(g.key))]), say) : null, draw(g.rows)]);
    });
    add(root, [f.apart ? PMO.block(key + ":closed", statusIcon("verified"), draw(live.filter((it) => !isOpen(it))), { one: tk("status", "verified", "verified") }) : null,
      PMO.awayBlocks(key, kept, (it) => toRow(it, f.said))]);
  }

  Object.assign(PMO, { FIELDS, nothing, groupsOf, groupBy, keeps, keys, sorted, ordered, tools, grouped, closeMenu, checkpointOf });
})();
