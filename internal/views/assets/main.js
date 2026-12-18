// The bar on top, the loop that draws the page from the URL, and the keys.
(function () {
  "use strict";
  const { h, state, hashFor, DATA, t } = PMO;
  const app = document.getElementById("app"), top = document.getElementById("top"), mid = document.getElementById("mid"), side = document.getElementById("side");
  const narrow = window.matchMedia("(max-width: 900px)"), dark = window.matchMedia("(prefers-color-scheme: dark)");
  const PANELS = {
    roadmap: t("panel.roadmap", "Roadmap"), goals: t("panel.goals", "Goals"), features: t("panel.features", "Features"), tasks: t("panel.tasks", "Tasks"),
    issues: t("panel.issues", "Issues"), decisions: t("panel.decisions", "Decisions"), designs: t("panel.designs", "Designs"), uiux: t("panel.uiux", "UI/UX"), docs: t("panel.docs", "Docs"),
  };
  const FRESH = { id: "", view: "", q: "", open: "", group: "", sort: "", pick: "", screenFilter: "" };
  // HEAD is the height of a group's name, which may lie over the top of the list.
  const HEAD = 40, RING = 16;
  // held: the row that last kept the list in its place.
  // kept: the panel and the view on the page, which say whether the list stays where the reader left it.
  let search = null, theme = null, scope = null, kept = "", held = "";

  function isDark() { return state.theme ? state.theme === "dark" : dark.matches; }
  // A project with modules is read one level at a time. The top left says which: the project, and after it the module.
  // Its arrow opens the short list of them, the project first.
  function levelRow(id) {
    const useWaves = !id && PMO.isProjectRoad && PMO.isProjectRoad();
    const road = useWaves ? PMO.projectGates() : DATA.items.filter((it) => it.module === id && (id ? it.kind === "checkpoint" : it.kind === "milestone"));
    const count = { done: road.filter((it) => PMO.isClosed(it.status)).length, total: road.length };
    const label = levelProgress(id, road, count);
    return h("a", { class: "toc toc-top", role: "menuitem", href: hashFor(Object.assign({}, FRESH, { module: id })), "aria-current": id === state.module ? "true" : null },
      PMO.portion(count.done, road.length, RING, label), h("span", { class: "toc-name", text: PMO.levelTitle(id) }),
      h("span", { class: "ties-count", text: road.length || "" }));
  }
  function levelProgress(id, road, count) {
    if (id) { return t("level.checkpoints_reached", "{done} of {total} checkpoints reached", count); }
    if (road.some((it) => it.kind === "release")) { return t("level.gates_cleared", "{done} of {total} gates cleared", count); }
    return t("level.milestones_cleared", "{done} of {total} milestones cleared", count);
  }
  function markScope() {
    if (!scope) { return; }
    const open = scope.dataset.open === "true", at = PMO.byId[state.module];
    PMO.clear(scope);
    PMO.add(scope, [h("a", { class: "top-name", href: hashFor(Object.assign({}, FRESH, { module: "" })), text: DATA.project }),
      at ? [h("span", { class: "level-sep", text: "/" }), h("span", { class: "level-at", text: at.title })] : null,
      h("button", { class: "level-open", type: "button", "aria-label": t("aria.choose_level", "Choose the project or a module"), "aria-expanded": String(open),
        onclick: (e) => { e.stopPropagation(); scope.dataset.open = String(!open); markScope(); } }, PMO.icon("chevron")),
      open ? h("div", { class: "level-menu", role: "menu" }, [""].concat(PMO.MODULES.map((m) => m.id)).map(levelRow)) : null]);
  }
  function buildScope() {
    if (!PMO.MODULES.length) { top.appendChild(h("a", { class: "top-name", href: "#", text: DATA.project })); return; }
    scope = top.appendChild(h("div", { class: "level" }));
    document.addEventListener("click", () => { if (scope.dataset.open === "true") { scope.dataset.open = "false"; markScope(); } });
  }
  function buildTop() {
    side.setAttribute("aria-label", t("aria.selected_item", "The selected item"));
    search = h("input", { class: "search-box", type: "search", placeholder: t("search.placeholder", "Search"), "aria-label": t("search.aria", "Search every item"), oninput: () => {
      history.replaceState(null, "", hashFor(Object.assign({}, FRESH, { panel: search.value ? "search" : "roadmap", q: search.value })));
      draw();
    } });
    theme = h("button", { class: "top-theme", type: "button", onclick: () => PMO.go({ theme: isDark() ? "light" : "dark" }) }, PMO.icon("sun", { cls: "theme-sun" }), PMO.icon("moon", { cls: "theme-moon" }));
    buildScope();
    top.appendChild(h("nav", { class: "top-nav", "aria-label": t("aria.panels", "Panels") }, Object.keys(PANELS).map((p) => h("a", { class: "tab", "data-nav": p }, PMO.icon(p), PMO.steady(PANELS[p])))));
    top.appendChild(h("label", { class: "search" }, PMO.icon("search", { cls: "search-icon" }), search, h("kbd", { class: "search-key", text: "/" })));
    top.appendChild(theme);
  }
  // The links of the bar are set again at every draw, so that they keep the theme the reader chose.
  function markTop() {
    top.querySelectorAll("[data-nav]").forEach((a) => {
      a.setAttribute("href", hashFor(Object.assign({}, FRESH, { panel: a.dataset.nav })));
      if (a.dataset.nav === state.panel) { a.setAttribute("aria-current", "page"); } else { a.removeAttribute("aria-current"); }
    });
    if (document.activeElement !== search) { search.value = state.q; }
    if (scope) { scope.dataset.open = "false"; markScope(); }
    // The open panel stays in sight where the bar is wider than the window. The name of the level has taken its room by now.
    const nav = top.querySelector(".top-nav"), now = nav.querySelector("[aria-current]");
    if (now) { nav.scrollLeft += now.getBoundingClientRect().left - nav.getBoundingClientRect().left - (nav.clientWidth - now.offsetWidth) / 2; }
    theme.setAttribute("aria-label", isDark() ? t("theme.use_light", "Use the light theme") : t("theme.use_dark", "Use the dark theme"));
    theme.classList.toggle("is-dark", isDark());
    if (state.theme) { document.documentElement.dataset.theme = state.theme; } else { delete document.documentElement.dataset.theme; }
  }

  // A panel has the whole page until an item is opened beside it. The docs are there to be read, so one is always open.
  function selected(panel) {
    const first = panel.read && !narrow.matches ? mid.querySelector("[data-id]") : null;
    return state.id || (first ? first.dataset.id : "");
  }
  function foot() {
    return h("p", { class: "foot" }, h("span", { text: t("foot.written", "Written from project.pmo on {date}", { date: DATA.generated }) }),
      h("span", { text: t("foot.keys", "j and k move, / searches, 1 to 9 switch the panel, t changes the theme") }));
  }
  // Where the list stands before it is drawn again: how far it is scrolled, and the height of the row that the reader opens or closes.
  // A checkpoint stands on the road and again under a milestone that waits for it. The row in sight is the one being read, and else its own place on the road is.
  function inSight(a) { const at = a.getBoundingClientRect().top; return a.offsetParent && at >= mid.getBoundingClientRect().top + HEAD && at < innerHeight; }
  function rowOf(id) {
    const rows = Array.from(mid.querySelectorAll("[data-id]")).filter((a) => a.dataset.id === id);
    return rows.find(inSight) || rows.find((a) => !a.matches(".twig")) || rows[0];
  }
  function whereNow() {
    const row = rowOf(state.id) || mid.querySelector("[aria-current=true][data-id]") || [rowOf(held)].concat(Array.from(mid.querySelectorAll("[data-id]"))).find((a) => a && inSight(a));
    held = row ? row.dataset.id : "";
    return { scroll: mid.scrollTop, id: held, top: row ? row.getBoundingClientRect().top : 0 };
  }
  // That row stays under the pointer while the rest of the list changes round it, and an item opened from elsewhere is brought into sight.
  function settle(at) {
    const now = [state.panel, state.view, state.q, state.module, state.group, state.sort, state.pick, state.screenFilter].join(" "), same = now === kept, hold = same && rowOf(at.id), row = rowOf(state.id);
    mid.scrollTop = same ? at.scroll : 0;
    if (hold) { mid.scrollTop += hold.getBoundingClientRect().top - at.top; }
    kept = now;
    if (state.id && row && !narrow.matches) { row.scrollIntoView({ block: inSight(row) ? "nearest" : "center" }); }
  }
  // The same item can be linked from several places. Remember the specific
  // link and scroll position on the history entry the reader is leaving.
  const DETAIL_LINK = 'a[data-peek][href^="#"]';
  side.addEventListener("click", (e) => {
    const link = e.target.closest(DETAIL_LINK);
    if (!link || link.href === location.href || e.defaultPrevented || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) { return; }
    const index = Array.from(side.querySelectorAll(DETAIL_LINK)).indexOf(link);
    const reading = { index, target: link.dataset.peek, top: side.scrollTop };
    history.replaceState({ ...history.state, reading }, "");
  });
  function restoreDetail() {
    const reading = history.state?.reading;
    const link = reading && side.querySelectorAll(DETAIL_LINK)[reading.index];
    if (!link || link.dataset.peek !== reading.target) { side.scrollTop = 0; return; }
    link.focus({ preventScroll: true });
    side.scrollTop = reading.top;
    link.scrollIntoView({ block: "nearest" });
  }
  function draw() {
    PMO.readHash();
    const panel = PMO.panels[state.panel] || PMO.panels.roadmap, body = h("div", { class: "body" }), at = whereNow();
    app.dataset.shape = panel.read ? "read" : "list";
    app.toggleAttribute("data-open", !!state.id);
    markTop();
    PMO.clear(mid);
    panel.render(body);
    PMO.moduleRows(body, state.panel);
    body.appendChild(foot());
    mid.appendChild(PMO.withContents(typeof panel.contents === "function" ? panel.contents() : panel.contents, body));
    PMO.settleLines();
    const id = selected(panel);
    mid.querySelectorAll("[data-id]").forEach((a) => { if (a.dataset.id === id) { a.setAttribute("aria-current", "true"); } });
    PMO.clear(side);
    PMO.inspector(side, id);
    PMO.legend(app);
    restoreDetail();
    settle(at);
    PMO.follow();
    document.documentElement.dataset.ready = DATA.items.length;
  }

  /* ---- keys: j and k move, / searches, 1 to 9 switch the panel, t changes the theme, Esc closes ---- */
  function step(by) {
    const rows = Array.from(mid.querySelectorAll("[data-id]")).filter((a) => a.offsetParent);
    const at = rows.findIndex((a) => a.getAttribute("aria-current")), next = rows[Math.max(0, Math.min(rows.length - 1, at + by))];
    if (next) { location.hash = next.getAttribute("href"); next.scrollIntoView({ block: "nearest" }); }
  }
  const MOVES = { j: 1, ArrowDown: 1, k: -1, ArrowUp: -1 };
  // What a key does, or nothing when the key has no meaning here.
  function keyAction(key) {
    const panel = Object.keys(PANELS)[Number(key) - 1];
    if (MOVES[key]) {
      return () => step(MOVES[key]);
    }
    if (panel) {
      return () => PMO.go(Object.assign({}, FRESH, { panel: panel }));
    }
    return {
      "/": () => search.focus(),
      t: () => theme.click(),
      Escape: () =>
        (PMO.closeExpanded && PMO.closeExpanded()) || PMO.closeMenu() || PMO.go({ id: "" }),
    }[key];
  }
  function onKey(e) {
    if (e.target === search) { if (e.key === "Escape") { search.blur(); } return; }
    if (e.metaKey || e.ctrlKey || e.altKey) { return; }
    const act = keyAction(e.key);
    if (act) { e.preventDefault(); act(); }
  }

  PMO.redraw = draw;
  PMO.readHash();
  buildTop();
  draw();
  window.addEventListener("hashchange", draw);
  narrow.addEventListener("change", draw);
  dark.addEventListener("change", draw);
  document.addEventListener("keydown", onKey);
})();
