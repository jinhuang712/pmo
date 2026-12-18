// The pieces every panel is made of: a row, a row that has rows under it, and the sentence that opens a panel.
// A symbol or a place says what it can, and words are kept for names. Open always comes before completed, and completed goes quiet.
(function () {
  "use strict";
  const { h, state, byId, kids, hashFor, isClosed, isOpen, isAway, dated, icon, place, P, t, tp, tk } = PMO;
  const TIMED = PMO.DATA.items.some((it) => it.time);

  // A summary may name a command between backquotes: show it as code, and everything else as text.
  function ticks(text) { return text.split("`").map((s, i) => (i % 2 ? h("code", { text: s }) : dated(s))); }
  // Such a text as a sentence: it starts with a capital. Code, a flag, a name with a capital inside it and the name of the project keep their letters.
  function keepsLetters(text) {
    const word = text.split(/\s/)[0].replace(/['’]s$|[,;:.]+$/u, "");
    return /^[^\p{L}\p{N}]/u.test(word) || (/^\p{Ll}/u.test(word) && (word === PMO.DATA.project || !/^[\p{Ll}'’-]+$/u.test(word)));
  }
  function sentence(tag, cls, text) { return h(tag, { class: cls + (keepsLetters(text) ? " is-as-is" : "") }, ticks(text)); }
  // What an item is, in a word: outside its own panel a symbol alone does not tell an issue from a feature. A feature at the top that holds others is a group.
  const KINDS = { story: "user story" };
  function kindName(it) {
    const top = it.kind === "feature" && !(byId[it.parent] && byId[it.parent].kind === "feature");
    if (top && (kids[it.id] || []).some((k) => k.kind === "feature")) { return t("kind.feature-group", "feature group"); }
    return tk("kind", it.kind, KINDS[it.kind] || it.kind);
  }
  function kindMany(kind) { return tk("kind_many", kind, kindName({ kind }).replace(/y$/, "ie") + "s"); }
  function kindWord(it) { return h("span", { class: "kind", text: kindName(it) + t("colon", ": ") }); }
  // An item of another level says whose it is: the page shows one level at a time, so a row from elsewhere would pass for one of its own.
  // home: the module that the words around the item have named already. It is the level being read, and in an opened item its own.
  function moduleWord(it, home = state.module) {
    return PMO.MODULES.length && it.kind !== "module" && it.module !== home ? h("span", { class: "kind", text: PMO.levelTitle(it.module) + " · " }) : null;
  }
  function homeOf(it) { return it.kind === "module" ? it.id : it.module; }
  // Each stage has its own drawing and its own colour, and each priority its own colour: red is the soonest.
  function statusIcon(status) { return status ? icon("s-" + status, { title: tk("status", status, status.replace("-", " ")), cls: "st-" + status }) : h("span", { class: "icon" }); }
  function stepPin(number) { return h("span", { class: "b2-step-pin", text: number }); }
  function prioMark(p) { return icon(p.toLowerCase(), { title: p, cls: "pr-" + p.toLowerCase() }); }
  // A closed item shows no priority: there is nothing left to act on.
  function prioIcon(it) {
    return it.priority && isOpen(it) ? prioMark(it.priority) : null;
  }

  // The type of a feature, or the class of an issue: a bug is one by its kind, and an issue that names no class is a todo. A row shows the symbol, and the item in full says the word too.
  function classOf(it) {
    if (it.kind === "issue") { return it.class || "todo"; }
    return it.kind === "bug" ? "bug" : it.class;
  }
  // The plain type has no symbol. Only a feature, an issue and a bug have a type in a row of work. The goals draw the type of an eval themselves.
  const ISSUE_CLASSES = ["discussion", "bug", "todo"], TYPED = P.classKinds.concat(["issue", "bug"]);
  function typeIcon(name) { return name && name !== P.plainClass ? icon(ISSUE_CLASSES.indexOf(name) >= 0 ? name : "t-" + name, { title: tk("type", name, name), cls: "is-quiet" }) : null; }
  function typeMark(it) { return TYPED.indexOf(it.kind) >= 0 ? typeIcon(classOf(it)) : null; }
  // How soon and what it is worth stand first in a row, and the status stands beside the title. Each has a place of its own, also where a row has none, so that the titles stand under one another.
  // said: what the groups of the list say already. Where they say the type, a closed item has its type in the place of the priority that it no longer has.
  function labels(it, said) {
    const slot = (name, mark) => h("span", { class: "slot slot-" + name }, mark);
    if (said === "type") { return slot("prio", isOpen(it) ? prioIcon(it) : typeMark(it)); }
    return [said === "prio" ? null : slot("prio", prioIcon(it)), slot("type", typeMark(it))];
  }
  // Roadmap rows leave change times to the detail. Other lists align them when Git history is available.
  function when(it) {
    if (!TIMED || state.panel === "roadmap") { return null; }
    if (!it.time) { return h("span", { class: "when" }); }
    if (PMO.asFirstCommitted(it)) { return h("time", { class: "when", title: t("time.first_commit", "since the first commit, {day}", { day: PMO.day(it.time.changed) }) }); }
    return h("time", { class: "when", title: t("time.changed_prefix", "changed ") + PMO.moment(it.time.changed), text: PMO.ago(it.time.changed) });
  }
  function clip(it) { return it.files.length ? h("span", { class: "type", title: tp("files.count", it.files.length, "{n} file", "{n} files") }, icon("clip"), it.files.length) : null; }
  function noteMark(it) { return it.note ? h("span", { class: "type", title: t("note.has", "Has model note") }, icon("note")) : null; }

  /* ---- a row: one item, its title on one line and its summary under it ---- */
  function rowClass(it, extra) {
    const cls = ["row"];
    if (it.status === "not-planned") { cls.push("is-dropped"); } else if (isClosed(it.status)) { cls.push("is-done"); }
    if (extra) { cls.push(extra); }
    return cls.join(" ");
  }
  function note(text) { return text ? sentence("span", "row-note", text) : null; }
  // A summary stands under its title, whole, and what the item holds back under that. A title alone has the same block, since it may wrap too: the symbols stay level with its first line.
  function titled(title, said, ties) { return h("span", { class: "row-text" }, title, said, ties); }
  // opts: lead (a symbol in place of the status), said (what the groups of the list say already), note (quiet text under the title), ties (lines under that, for what the item holds back), meta (nodes at the end), cls, depth, and kind for a row that says what it is.
  // The labels of every row stand under one another, and the status and the title step in with the tree. They are its first step.
  function row(it, opts) {
    opts = opts || {};
    return h(
      "a",
      {
        class: rowClass(it, opts.cls),
        href: hashFor({ id: it.id }),
        "data-id": it.id,
        "data-peek": opts.peek || null,
        "data-peek-from": opts.peekFrom || null,
        "data-peek-rel": opts.peekRel || null,
      },
      labels(it, opts.said),
      opts.depth > 1 ? h("span", { style: "width:calc(var(--col) * " + (opts.depth - 1) + " - var(--gap))" }) : null,
      opts.lead || statusIcon(it.status),
      titled(
        h(
          "span",
          { class: "row-title" },
          moduleWord(it),
          opts.kind ? kindWord(it) : null,
          ticks(it.title),
        ),
        note(opts.note),
        opts.ties,
      ),
      h("span", { class: "row-meta" }, opts.meta, noteMark(it), clip(it), when(it)),
    );
  }

  /* ---- a row with rows under it: its arrow folds them away and brings them back ---- */
  // What the reader folded or opened by hand, kept for as long as the page is open. Only what is put away starts shut.
  const folded = {};
  function isFolded(id, shut) { return id in folded ? folded[id] : !!shut; }
  function arrow(id, shut) {
    const now = isFolded(id, shut);
    return h("button", { class: "fold" + (now ? " is-folded" : ""), type: "button", "aria-expanded": String(!now), "aria-label": now ? t("action.unfold", "Unfold") : t("action.fold", "Fold"),
      onclick: () => { folded[id] = !now; PMO.redraw(); } }, icon("chevron"));
  }
  // opts: lead, note, meta, cls, flat for one with nothing to fold, and shut for one that starts folded. It starts at the edge, so a label of its own stands after its symbol, in a place that each of its kind keeps. The title opens the item, and the arrow folds its rows.
  function parent(it, opts) {
    return h(
      "div",
      { class: rowClass(it, "is-parent" + (opts.cls ? " " + opts.cls : "")) },
      opts.lead,
      h("span", { class: "slot own-prio" }, prioIcon(it)),
      h("span", { class: "slot own-type" }, typeMark(it)),
      titled(
        h("a", { class: "row-title", href: hashFor({ id: it.id }), "data-id": it.id }, opts.kind ? kindWord(it) : null, ticks(it.title)),
        note(opts.note),
      ),
      h("span", { class: "row-meta" }, noteMark(it), opts.meta, opts.flat ? h("span", { class: "icon" }) : arrow(it.id, opts.shut)),
    );
  }

  /* ---- a block: rows under a quiet line that says how many there are, and of what ---- */
  // The contents name a block with an edge as a part of what it stands in, and one that stands alone as a group of its own.
  function partPlace(box, count, name) { return place(box, { name: count + " " + name, sub: true }); }
  function groupPlace(line, count, name, mark) { return place(line, { mark: mark && mark.cloneNode(true), name: name[0].toUpperCase() + name.slice(1), count, done: true }); }
  // opts: one and many (the name of the rows), cls (for the line), shut for a block that shows its line only until its arrow opens it, and box for a block with an edge: its classes, "block" and with it "is-work" where the rows keep the places of their labels.
  function block(key, mark, rows, opts) {
    opts = opts || {};
    if (!rows.length) { return null; }
    const name = rows.length === 1 ? opts.one : opts.many || opts.one;
    const line = head([mark, h("span", { text: rows.length + " " + name }), opts.shut ? arrow(key, true) : null], opts.cls);
    const all = [line, opts.shut && isFolded(key, true) ? null : rows];
    if (opts.box) { return partPlace(h("div", { class: opts.box }, all), rows.length, name); }
    if (!opts.cls) { groupPlace(line, rows.length, name, mark); }
    return all;
  }
  // What is put away: a shut block for what is not planned, and one for what is archived, in the words of the legend.
  function awayBlocks(key, items, toRow, look) {
    return [["not-planned", tk("status", "not-planned", "not planned")], ["archived", t("block.archived", "archived")]].map(([status, name]) =>
      block(key + ":" + status, statusIcon(status), items.filter((it) => isAway(it) && it.status === status).map(toRow), Object.assign({ one: name, shut: true }, look)));
  }

  /* ---- what opens a panel: a bar cut into parts, then the ways to look ---- */
  // said: the sentence that the bar stands for, for a reader who cannot see the bar.
  // A part is as wide as the items it holds, and wears the colour of their stage or priority. The parts stand in the order of the keys under them, so what is open comes first.
  // The keys filter the work and the eye hides what is completed, and what they leave out pales in the bar.
  // seg: items, cls, title.
  function meter(root, said, segs, keys) {
    const full = ({ items }) => 100 * items.filter((it) => PMO.keeps(it) && (!openOnly() || isOpen(it))).length / items.length;
    root.appendChild(h("div", { class: "meter" },
      h("div", { class: "meter-bar", role: "img", "aria-label": said }, segs.filter((s) => s.items.length).map((s) => h("span", { class: "part " + s.cls, title: s.title, style: "flex-grow:" + s.items.length + ";--full:" + full(s) + "%" }))),
      h("div", { class: "meter-key" }, keys)));
  }
  // A panel with no bar opens with a sentence: the search does, since it has to say what it looked for.
  function lead(root, first, more) {
    root.appendChild(h("p", { class: "lead" }, first, more ? [" ", h("span", { class: "lead-more", text: more })] : null));
  }
  // The eye hides what is completed. It starts open everywhere: a completed item is shown, lower down and quieter.
  function openOnly() { return state.open === "1"; }
  function choice(name, label, change, on) {
    return h("a", { class: "bar-view", href: hashFor(change), "aria-current": on ? "true" : null, title: label, "aria-label": label }, icon(name));
  }
  // views: the ways to look at this panel. hides: whether this view has completed items to hide. tools: the buttons that arrange it.
  function bar(root, views, hides, tools) {
    const now = state.view || views[0], on = openOnly();
    const eye = hides ? choice(on ? "eye-off" : "eye", on ? t("action.show_completed", "Show completed items") : t("action.hide_completed", "Hide completed items"), { open: on ? "" : "1" }, false) : null;
    root.appendChild(h("nav", { class: "bar", "aria-label": t("aria.view", "View") },
      views.map((v) => choice(v === "stories" ? "story" : v, tk("view", v, v[0].toUpperCase() + v.slice(1)), { view: v === views[0] ? "" : v, id: "" }, v === now)), tools, h("span", { class: "bar-gap" }), eye));
  }
  // A name that turns bold when it is picked keeps the room of the bold one, so that the names beside it stay where they are.
  function steady(name) { return h("span", { class: "steady", "data-name": name, text: name }); }
  function head(nodes, cls) { return h("h2", { class: "head" + (cls ? " " + cls : "") }, nodes); }
  // A person reads this page and never runs pmo, so an empty panel names no command.
  function empty(text) { return h("div", { class: "empty" }, h("p", { text: text })); }

  Object.assign(PMO, { folded, titled, kindName, kindMany, kindWord, moduleWord, homeOf, ticks, sentence, classOf, ISSUE_CLASSES, typeIcon, typeMark, labels, rowClass, when, statusIcon, stepPin, prioMark, prioIcon, row, parent, block, awayBlocks, arrow, isFolded, lead, meter, openOnly, choice, bar, steady, head, empty });
})();
