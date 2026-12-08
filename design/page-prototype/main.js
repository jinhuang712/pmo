// The bar on top, the loop that draws the page from the URL, and the keys.
(function () {
  "use strict";
  const { h, state, hashFor, DATA } = PMO;
  const app = document.getElementById("app"), top = document.getElementById("top"), mid = document.getElementById("mid"), side = document.getElementById("side");
  const narrow = window.matchMedia("(max-width: 900px)"), dark = window.matchMedia("(prefers-color-scheme: dark)");
  const PANELS = ["roadmap", "features", "tasks", "issues", "designs", "docs"];
  const FRESH = { id: "", view: "", q: "", open: "" };
  let search = null, theme = null;

  function isDark() { return state.theme ? state.theme === "dark" : dark.matches; }
  function buildTop() {
    search = h("input", { class: "search-box", type: "search", placeholder: "Search", "aria-label": "Search every item", oninput: () => {
      history.replaceState(null, "", hashFor(Object.assign({}, FRESH, { panel: search.value ? "search" : "roadmap", q: search.value })));
      draw();
    } });
    theme = h("button", { class: "top-theme", type: "button", onclick: () => PMO.go({ theme: isDark() ? "light" : "dark" }) }, PMO.icon("sun", { cls: "theme-sun" }), PMO.icon("moon", { cls: "theme-moon" }));
    top.appendChild(h("a", { class: "top-name", href: "#", text: DATA.project }));
    top.appendChild(h("nav", { class: "top-nav", "aria-label": "Panels" }, PANELS.map((p) => h("a", { class: "tab", "data-nav": p }, PMO.icon(p), p[0].toUpperCase() + p.slice(1)))));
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
    theme.setAttribute("aria-label", isDark() ? "Use the light theme" : "Use the dark theme");
    theme.classList.toggle("is-dark", isDark());
    if (state.theme) { document.documentElement.dataset.theme = state.theme; } else { delete document.documentElement.dataset.theme; }
  }

  // The shape of the page: a list beside its item, a wide view whose item opens beside it, or a doc to read.
  function shapeOf(panel) {
    if (panel.read) { return "read"; }
    return panel.wide && panel.wide() ? "wide" : "two";
  }
  function selected(panel, shape) {
    if (state.id || shape === "wide" || narrow.matches) { return state.id; }
    const first = mid.querySelector("[data-id]");
    return (panel.pick && panel.pick()) || (first ? first.dataset.id : "");
  }
  function foot() {
    return h("p", { class: "foot" }, h("span", { text: "Written from project.pmo on " + DATA.generated }),
      h("span", { text: "j and k move, / searches, 1 to 6 switch the panel, t changes the theme" }), h("span", { text: window.PMO_PLAN.note }));
  }
  function draw() {
    PMO.readHash();
    const panel = PMO.panels[state.panel] || PMO.panels.roadmap, shape = shapeOf(panel);
    app.dataset.shape = shape;
    app.toggleAttribute("data-open", !!state.id);
    markTop();
    PMO.clear(mid);
    panel.render(mid);
    mid.appendChild(foot());
    const id = selected(panel, shape);
    mid.querySelectorAll("[data-id]").forEach((a) => { if (a.dataset.id === id) { a.setAttribute("aria-current", "true"); } });
    PMO.clear(side);
    PMO.inspector(side, id);
    side.scrollTop = 0;
  }

  /* ---- keys: j and k move, / searches, 1 to 6 switch the panel, t changes the theme, Esc closes ---- */
  function step(by) {
    const rows = Array.from(mid.querySelectorAll("[data-id]")).filter((a) => a.offsetParent);
    const at = rows.findIndex((a) => a.getAttribute("aria-current")), next = rows[Math.max(0, Math.min(rows.length - 1, at + by))];
    if (next) { location.hash = next.getAttribute("href"); next.scrollIntoView({ block: "nearest" }); }
  }
  const MOVES = { j: 1, ArrowDown: 1, k: -1, ArrowUp: -1 };
  // What a key does, or nothing when the key has no meaning here.
  function keyAction(key) {
    const panel = PANELS[Number(key) - 1];
    if (MOVES[key]) { return () => step(MOVES[key]); }
    if (panel) { return () => PMO.go(Object.assign({}, FRESH, { panel: panel })); }
    return { "/": () => search.focus(), t: () => theme.click(), Escape: () => PMO.go({ id: "" }) }[key];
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
