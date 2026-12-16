// The data of the page, the state kept in the URL, and safe building of nodes.
(function () {
  "use strict";
  const DATA = JSON.parse(document.getElementById("pmo-data").textContent), P = DATA.preset;
  const byId = {}, kids = {}, incoming = {}, statusIdx = {}, inverse = {};
  const state = { panel: "", view: "", id: "", q: "", open: "", group: "", sort: "", pick: "", theme: "", module: "", screenFilter: "" };
  const DEFAULTS = { panel: "roadmap" };

  const I18N = (DATA.i18n && DATA.i18n.strings) || {}, LANG = (DATA.i18n && DATA.i18n.lang) || "en";
  function hasKey(k) { return Object.prototype.hasOwnProperty.call(I18N, k) && I18N[k] !== ""; }
  function format(s, vars) {
    return vars ? String(s).replace(/\{([a-zA-Z0-9_.]+)\}/g, (_, k) => (vars[k] !== undefined ? String(vars[k]) : "{" + k + "}")) : String(s);
  }
  function t(key, fallback, vars) { return format(hasKey(key) ? I18N[key] : fallback, vars); }
  function tp(key, n, one, many, vars) {
    const v = Object.assign({ n }, vars);
    return hasKey(key) ? format(I18N[key], v) : t(n === 1 ? key + ".one" : key + ".many", n === 1 ? one : many, v);
  }
  function tk(prefix, name, fallback) { return t(prefix + "." + name, fallback !== undefined ? fallback : String(name).replaceAll("-", " ")); }

  DATA.items.forEach((it, i) => { it.pos = i; byId[it.id] = it; });
  DATA.items.forEach((it) => {
    if (it.parent && byId[it.parent]) {
      (kids[it.parent] = kids[it.parent] || []).push(it);
    }
    it.links.forEach((l) => {
      (incoming[l.target] = incoming[l.target] || []).push({
        type: l.type,
        from: it.id,
        result: l.result || "",
        trigger: l.trigger || "",
        step: l.step || "",
        accepted: l.accepted || null,
      });
    });
  });
  P.statuses.forEach((s, i) => { statusIdx[s.name] = i; });
  P.linkTypes.forEach((l) => { inverse[l.name] = l.inverse; });

  // Text goes in as text and never as markup, so nothing in the store can become code.
  function setProp(e, k, v) {
    if (k === "class") { e.className = v; }
    else if (k === "text") { e.textContent = v; }
    else if (k === "href") { e.setAttribute("href", safeHref(v)); }
    else if (k.slice(0, 2) === "on") { e.addEventListener(k.slice(2), v); }
    else { e.setAttribute(k, String(v)); }
  }
  function h(tag, props, ...children) {
    const e = document.createElement(tag);
    Object.keys(props || {}).forEach((k) => {
      const v = props[k];
      if (v !== null && v !== undefined && v !== false) { setProp(e, k, v); }
    });
    children.forEach((c) => add(e, c));
    return e;
  }
  function add(e, kid) {
    if (kid === null || kid === undefined || kid === false) { return; }
    if (Array.isArray(kid)) { kid.forEach((x) => add(e, x)); }
    else if (kid instanceof Node) { e.appendChild(kid); }
    else { e.appendChild(document.createTextNode(String(kid))); }
  }
  function safeHref(u) {
    u = String(u).trim();
    const m = /^([a-zA-Z][a-zA-Z0-9+.-]*):/.exec(u);
    return m && ["http", "https", "mailto"].indexOf(m[1].toLowerCase()) < 0 ? "#" : u;
  }
  function protoHref(path) {
    // Reserved URL characters in a file name must stay part of the path.
    return (
      (DATA.baseHref || "") +
      encodeURI(path).replaceAll("#", "%23").replaceAll("?", "%3F").replaceAll(":", "%3A")
    );
  }
  function clear(e) { while (e.firstChild) { e.removeChild(e.firstChild); } }

  function readHash() {
    const q = new URLSearchParams(location.hash.slice(1));
    Object.keys(state).forEach((k) => { state[k] = q.get(k) || DEFAULTS[k] || ""; });
  }
  function hashFor(change) {
    const q = new URLSearchParams(), next = Object.assign({}, state, change);
    Object.keys(next).forEach((k) => { if (next[k] && next[k] !== DEFAULTS[k]) { q.set(k, next[k]); } });
    return "#" + q.toString();
  }
  function go(change) { location.hash = hashFor(change); }

  function isClosed(status) { const s = P.statuses[statusIdx[status]]; return !!(s && s.closed); }
  function isOpen(it) { return !!it.status && !isClosed(it.status); }
  // Away: closed and beside the main line, which is dropped or archived. Such an item is kept, out of the way.
  const AWAY = P.statuses.filter((s) => s.side && s.closed).map((s) => s.name);
  function isAway(it) { return AWAY.indexOf(it.status) >= 0; }
  // Held: open and beside the main line, which is on hold or halted. Such an item cannot be acted on until it is let go.
  const HELD = P.statuses.filter((s) => s.side && !s.closed).map((s) => s.name);
  function isHeld(it) { return HELD.indexOf(it.status) >= 0; }
  // The main line of an item. The other states lie beside it.
  const LINE = P.statuses.filter((s) => !s.side).map((s) => s.name);
  function prio(it) { const i = P.priorities.indexOf(it.priority); return i < 0 ? P.priorities.length : i; }
  // A project with modules is read one level at a time: the project itself, which is what lies in no module, or one module.
  // The work is done in the modules, so their rows are never run together.
  const MODULES = DATA.items.filter((it) => it.kind === "module");
  function levelTitle(module) { return byId[module] ? byId[module].title : DATA.project; }
  // The items of these kinds on the level that the reader picked.
  function ofKind(...names) {
    return DATA.items.filter(
      (it) => names.indexOf(it.kind) >= 0 && (!MODULES.length || it.module === state.module),
    );
  }
  function out(it, type) {
    return it.links
      .filter((l) => l.type === type)
      .map((l) => byId[l.target])
      .filter(Boolean);
  }
  function into(it, type) {
    return (incoming[it.id] || [])
      .filter((l) => l.type === type)
      .map((l) => byId[l.from])
      .filter(Boolean);
  }
  function edge(l, item) {
    return {
      item,
      result: l.result || "",
      trigger: l.trigger || "",
      step: l.step || "",
      accepted: l.accepted || null,
    };
  }
  function outEdges(it, type) {
    return it.links
      .filter((l) => l.type === type && byId[l.target])
      .map((l) => edge(l, byId[l.target]));
  }
  function inEdges(it, type) {
    return (incoming[it.id] || [])
      .filter((l) => l.type === type && byId[l.from])
      .map((l) => edge(l, byId[l.from]));
  }
  // Steps are ranks. Unnumbered links follow in tree order, as they do on the roadmap.
  function compareSteps(a, b) {
    if (!a.step || !b.step) { return Number(!a.step) - Number(!b.step) || a.item.pos - b.item.pos; }
    return (a.step < b.step ? -1 : Number(a.step > b.step)) || a.item.pos - b.item.pos;
  }
  function coverEdges(it) { return outEdges(it, "covers").toSorted(compareSteps); }
  function storyScreens(it) {
    return coverEdges(it).filter((e) => e.item.kind === "screen").map((e, i) => ({ item: e.item, number: i + 1 }));
  }
  function isActiveCP(cp) {
    if (cp.status === "building" || cp.status === "claimed") { return true; }
    return out(cp, "delivers").some((it) => !isAway(it) && (it.status === "building" || it.status === "claimed"));
  }
  // The checkpoint that a road is at: the first open one with active work, else the first open one, else the last reached.
  function current(road) {
    const cps = road.filter((it) => it.kind === "checkpoint"), open = cps.filter(isOpen);
    return open.find(isActiveCP) || open[0] || cps.at(-1);
  }
  // Open first, then what is done, and what is put away last.
  function openFirst(items) { return items.toSorted((a, b) => isClosed(a.status) - isClosed(b.status) || isAway(a) - isAway(b) || a.pos - b.pos); }
  /* ---- times, kept in seconds ---- */
  const MINUTE = 60, HOUR = 3600, DAY = 86400, WEEK = 604800, MS = 1000;
  function day(at) { return new Date(at * MS).toLocaleDateString(LANG, { month: "short", day: "numeric" }); }
  function moment(at) { return day(at) + ", " + new Date(at * MS).toLocaleTimeString(LANG, { hour: "2-digit", minute: "2-digit", hour12: false }); }
  // How long ago, in as few letters as will do. After a week the date says more.
  function ago(at) {
    const gone = Date.now() / MS - at, step = [[MINUTE, 1, ""], [HOUR, MINUTE, "time.minutes", "{n}m"], [DAY, HOUR, "time.hours", "{n}h"], [WEEK, DAY, "time.days", "{n}d"]].find((s) => gone < s[0]);
    if (!step) { return day(at); }
    return step[2] ? t(step[2], step[3], { n: Math.floor(gone / step[1]) }) : t("time.now", "now");
  }
  // The first commit of the store records what a project brought to pmo, so its moment is no moment of work: an item
  // it brought in was not added then, nor came to its first status, and one that stands as it left it did not change then.
  function cameIn(it) { return !!(it.time && it.time.initial); }
  function asFirstCommitted(it) { return cameIn(it) && it.time.changed === it.time.added; }
  // A date in a text stays on one line.
  function dated(text) { return text.split(/(\d{4}-\d{2}-\d{2})/).map((s, i) => (i % 2 ? h("span", { class: "date", text: s }) : s)); }
  function plural(n, one, many) { return n + " " + (n === 1 ? one : many); }
  // How far along an item is: the place of its status among the stages, and -1 for an item with no status.
  function stage(it) { const i = statusIdx[it.status]; return i === undefined ? -1 : i; }
  // "4 at building, 1 at claimed": how many of the items sit at each stage, in the order of the stages.
  function byStage(items) {
    return P.statuses.map((s) => ({ name: s.name, n: items.filter((it) => it.status === s.name).length }))
      .filter((s) => s.n).map((s) => t("summary.at_stage", "{n} at {stage}", { n: s.n, stage: tk("status", s.name) })).join(t("list.sep", ", "));
  }

  window.PMO = {
    DATA,
    P,
    LANG,
    t,
    tp,
    tk,
    byId,
    kids,
    inverse,
    state,
    h,
    add,
    clear,
    readHash,
    hashFor,
    go,
    protoHref,
    MODULES,
    levelTitle,
    LINE,
    isClosed,
    isOpen,
    isAway,
    isHeld,
    isActiveCP,
    prio,
    ofKind,
    out,
    into,
    outEdges,
    inEdges,
    coverEdges,
    storyScreens,
    current,
    openFirst,
    dated,
    plural,
    day,
    moment,
    ago,
    cameIn,
    asFirstCommitted,
    stage,
    byStage,
    panels: {},
  };
})();
