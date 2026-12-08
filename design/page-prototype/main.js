// The left rail, the loop that draws the page from the URL, and the keys.
(function () {
  "use strict";
  const { h, state, hashFor, isOpen, ofKind, DATA } = PMO;
  const app = document.getElementById("app"), rail = document.getElementById("rail"), mid = document.getElementById("mid"), side = document.getElementById("side");
  const narrow = window.matchMedia("(max-width: 900px)");
  const PANELS = ["roadmap", "features", "issues", "designs", "docs"];
  let search = null;

  function counts() {
    const open = (...k) => ofKind(...k).filter(isOpen).length + " open";
    return {
      roadmap: String(ofKind("checkpoint").length), features: open("feature"), issues: open("issue", "bug"),
      designs: String(window.PMO_DESIGNS.designs.length), docs: String(ofKind("doc", "page").length),
    };
  }
  function navLink(key, label, count, change) {
    return h("a", { class: "nav-a", href: hashFor(Object.assign({ id: "", view: "", q: "", open: "" }, change)), "data-nav": key }, label, h("b", { class: "nav-n", text: count }));
  }
  function buildRail() {
    const c = counts();
    search = h("input", { type: "search", placeholder: "Search items", "aria-label": "Search items", oninput: () => {
      history.replaceState(null, "", hashFor({ panel: search.value ? "search" : "roadmap", q: search.value, id: "", view: "", open: "" }));
      draw();
    } });
    rail.appendChild(h("p", { class: "name", text: DATA.project }));
    rail.appendChild(h("p", { class: "stamp", text: "Written " + DATA.generated }));
    rail.appendChild(search);
    rail.appendChild(h("nav", { "aria-label": "Panels" }, PANELS.map((p) => navLink(p, p[0].toUpperCase() + p.slice(1), c[p], { panel: p }))));
    rail.appendChild(h("h2", { text: "Questions" }));
    rail.appendChild(h("nav", { "aria-label": "Questions" }, Object.keys(PMO.QUESTIONS).map((k) =>
      navLink("ask:" + k, PMO.QUESTIONS[k].title, String(PMO.answer(k).length), { panel: "ask", view: k }))));
  }
  function markRail() {
    const now = state.panel === "ask" ? "ask:" + (state.view || "p1") : state.panel;
    rail.querySelectorAll("[data-nav]").forEach((a) => {
      if (a.dataset.nav === now) { a.setAttribute("aria-current", "page"); } else { a.removeAttribute("aria-current"); }
    });
    if (document.activeElement !== search) { search.value = state.q; }
  }

  // The shape of the page: three panes, a wide middle with the item in a drawer, or a narrow list with a wide reader.
  function shapeOf(panel) {
    if (panel.read) { return "read"; }
    return panel.wide && panel.wide() ? "wide" : "three";
  }
  function selected(panel, shape) {
    if (state.id || shape === "wide" || narrow.matches) { return state.id; }
    const first = mid.querySelector("[data-id]");
    return (panel.pick && panel.pick()) || (first ? first.dataset.id : "");
  }
  function draw() {
    PMO.readHash();
    const panel = PMO.panels[state.panel] || PMO.panels.roadmap, shape = shapeOf(panel);
    document.documentElement.dataset.skin = state.skin;
    app.dataset.shape = shape;
    app.toggleAttribute("data-open", !!state.id);
    markRail();
    PMO.clear(mid);
    panel.render(mid);
    const id = selected(panel, shape);
    mid.querySelectorAll("[data-id]").forEach((a) => { if (a.dataset.id === id) { a.setAttribute("aria-current", "true"); } });
    PMO.clear(side);
    PMO.inspector(side, id);
    side.scrollTop = 0;
    drawProto();
  }

  /* ---- keys: j and k move, / searches, 1 to 5 switch the panel, Esc closes ---- */
  function step(by) {
    const rows = Array.from(mid.querySelectorAll("[data-id]")).filter((a) => a.offsetParent);
    const at = rows.findIndex((a) => a.getAttribute("aria-current")), next = rows[Math.max(0, Math.min(rows.length - 1, at + by))];
    if (next) { location.hash = next.getAttribute("href"); next.scrollIntoView({ block: "nearest" }); }
  }
  function onKey(e) {
    if (e.target === search) { if (e.key === "Escape") { search.blur(); } return; }
    if (e.metaKey || e.ctrlKey || e.altKey) { return; }
    const moves = { j: 1, ArrowDown: 1, k: -1, ArrowUp: -1 };
    if (moves[e.key]) { e.preventDefault(); step(moves[e.key]); }
    else if (e.key === "/") { e.preventDefault(); search.focus(); }
    else if (e.key === "Escape") { PMO.go({ id: "" }); }
    else if (PANELS[Number(e.key) - 1]) { PMO.go({ panel: PANELS[Number(e.key) - 1], id: "", view: "", q: "" }); }
  }

  // A control of the prototype and not a part of the page: it switches the skin.
  function drawProto() {
    const bar = document.getElementById("proto");
    PMO.clear(bar);
    bar.appendChild(h("span", { text: "原型控件｜配色" }));
    ["enamel", "paper", "slate"].forEach((s) => bar.appendChild(h("a", { href: hashFor({ skin: s }), "aria-current": state.skin === s ? "true" : null, text: s })));
  }

  PMO.readHash();
  buildRail();
  draw();
  window.addEventListener("hashchange", draw);
  narrow.addEventListener("change", draw);
  document.addEventListener("keydown", onKey);
})();
