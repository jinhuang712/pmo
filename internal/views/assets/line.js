// The line that opens the roadmap, as a map of the road. A checkpoint is a square with its number, and a milestone is a small square held by brackets.
// Green is reached, an active progress ring plus verified count marks the checkpoint the project is at, and muted outlines mark what lies ahead.
// Each stop keeps even room; long roads scroll centred on the active stop, and a cue at each end counts the stops out of sight.
(function () {
  "use strict";
  const { h, hashFor, isClosed, t } = PMO;
  const RING_D = "M 14 1 H 20 A 7 7 0 0 1 27 8 V 20 A 7 7 0 0 1 20 27 H 8 A 7 7 0 0 1 1 20 V 8 A 7 7 0 0 1 8 1 Z";
  const RING_BOX = 28, RING_GAP = 5, RING_MIN = 2, RING_MAX = 88, RING_INSET = 1.5, RING_FILL = 25, RING_RX = 6.5, RING_PCT = 100;
  const RING_STROKE = 2, RING_EMPTY_STROKE = 1.75;
  // EDGE_PX is the room a cue takes at an end of the line.
  const OVERFLOW_PX = 4, EDGE_PX = 44, STEP_MIN_PX = 220, STEP_RATIO = 0.6;

  function look(it, at) {
    if (isClosed(it.status)) { return " is-past"; }
    return it === at.here || it === at.next ? " is-aim" : "";
  }
  function activeRing(share) {
    const s = PMO.svg("svg", { class: "node-ring", viewBox: "0 0 " + RING_BOX + " " + RING_BOX, width: "100%", height: "100%", fill: "none", "stroke-linecap": "round", "stroke-width": RING_STROKE, "aria-hidden": "true" });
    s.appendChild(PMO.svg("rect", { x: RING_INSET, y: RING_INSET, width: RING_FILL, height: RING_FILL, rx: RING_RX, fill: "var(--wash)" }));
    if (share <= 0) {
      s.appendChild(PMO.svg("path", { stroke: "var(--ink)", "stroke-width": RING_EMPTY_STROKE, d: RING_D }));
      return s;
    }
    if (share >= 1) {
      s.appendChild(PMO.svg("path", { stroke: "var(--verified)", d: RING_D }));
      return s;
    }
    const half = RING_GAP / 2, green = Math.max(RING_MIN, Math.min(RING_MAX, share * RING_PCT - RING_GAP));
    const greyAt = half + green + RING_GAP, grey = Math.max(RING_MIN, RING_PCT - greyAt - half);
    s.appendChild(PMO.svg("path", { stroke: "var(--verified)", pathLength: RING_PCT, d: RING_D, "stroke-dasharray": green + " " + RING_PCT, "stroke-dashoffset": -half }));
    s.appendChild(PMO.svg("path", { class: "node-ring-rest", pathLength: RING_PCT, d: RING_D, "stroke-dasharray": grey + " " + RING_PCT, "stroke-dashoffset": -greyAt }));
    return s;
  }
  function node(cp, at) {
    const { fs, done } = PMO.progress(cp), cls = look(cp, at), isAim = cls === " is-aim";
    const attrs = { class: "node" + cls, href: hashFor({ id: cp.id }), "data-peek": cp.id, "aria-label": t("road.node_aria", "{title}, {done} of {total} verified", { title: cp.title, done, total: fs.length }) };
    if (isAim) { return h("a", attrs, activeRing(PMO.share(cp)), h("span", { class: "node-num", text: cp.number })); }
    return h("a", Object.assign(attrs, { text: cp.number }));
  }
  function held(m, at) { return h("a", { class: "held" + look(m, at), href: hashFor({ id: m.id }), "data-peek": m.id, "aria-label": m.title + (isClosed(m.status) ? t("road.gate_cleared_suffix", ", cleared") : t("road.gate_not_cleared_suffix", ", not cleared yet")) }, h("span", { class: "held-in" })); }
  // Clean slim gapped rails: solid green for completed stops, quiet neutral grey for open and upcoming stops.
  function way(it) {
    return h("span", { class: "way-on" + (isClosed(it.status) ? " is-done" : "") });
  }
  function legCount(cp) {
    const { fs, done } = PMO.progress(cp);
    if (!fs.length) { return null; }
    return h("a", { class: "leg-name leg-count", href: hashFor({ id: cp.id }), "data-peek": cp.id, tabindex: "-1" },
      h("span", { class: "st-verified", text: done }), "/" + fs.length);
  }
  function legSub(it, at, gate) {
    if (at.counts) {
      return h("div", { class: "leg-meta" },
        h("a", { class: "leg-name", href: hashFor({ id: it.id }), "data-peek": it.id, tabindex: "-1" }, PMO.ticks(it.title)),
        h("span", { class: "leg-frac", text: at.counts.get(it) }));
    }
    if (gate) { return h("a", { class: "leg-name", href: hashFor({ id: it.id }), "data-peek": it.id, tabindex: "-1" }, PMO.ticks(it.title)); }
    if (it === at.here) { return legCount(it); }
    return null;
  }
  function leg(it, at) {
    const gate = at.counts || it.kind === "milestone", end = it === at.last;
    return h("div", { class: "leg" + look(it, at) + (gate ? " is-gate" : "") + (end ? " is-end" : "") },
      h("div", { class: "run" }, gate ? held(it, at) : node(it, at), end ? null : way(it)),
      legSub(it, at, gate));
  }
  // road: the checkpoints and milestones in order. here: the checkpoint the project is at.
  function line(root, said, { road, here, counts }) {
    const next = road.find((it) => (counts || it.kind === "milestone") && !isClosed(it.status));
    const at = { here: here || (counts && next), next, last: road[road.length - 1], counts };
    const leftBtn = h("button", { type: "button", class: "line-cue is-left", hidden: true, "aria-label": t("road.earlier", "Show earlier stops") });
    const rightBtn = h("button", { type: "button", class: "line-cue is-right", hidden: true, "aria-label": t("road.later", "Show later stops") });
    const el = h("div", { class: "line", role: "group", "aria-label": said }, road.map((it) => leg(it, at)));
    const wrap = root.appendChild(h("div", { class: "line-wrap" }, leftBtn, el, rightBtn)), now = el.children[road.indexOf(at.here)];
    const center = () => { if (now && el.scrollWidth > el.clientWidth + OVERFLOW_PX) { el.scrollLeft = Math.max(0, now.offsetLeft - (el.clientWidth - now.offsetWidth) / 2); } };
    // A stop that the edge or a cue would cut in half is hidden whole, and the cue counts it.
    function sync() {
      const sl = el.scrollLeft, cw = el.clientWidth, sw = el.scrollWidth, wide = sw > cw + OVERFLOW_PX;
      const hasLeft = wide && sl > OVERFLOW_PX, hasRight = wide && sl + cw < sw - OVERFLOW_PX;
      const from = sl + (hasLeft ? EDGE_PX : 0), to = sl + cw - (hasRight ? EDGE_PX : 0);
      let leftHidden = 0, rightHidden = 0;
      Array.from(el.children).forEach((g) => {
        const start = g.offsetLeft, end = start + g.firstChild.firstChild.offsetWidth, before = start < from, after = end > to;
        leftHidden += Number(before);
        rightHidden += Number(after && !before);
        g.classList.toggle("is-cut", before || after);
      });
      wrap.classList.toggle("has-left", hasLeft && leftHidden > 0);
      wrap.classList.toggle("has-right", hasRight && rightHidden > 0);
      leftBtn.hidden = !(hasLeft && leftHidden > 0);
      rightBtn.hidden = !(hasRight && rightHidden > 0);
      leftBtn.textContent = "‹ " + leftHidden;
      rightBtn.textContent = rightHidden + " ›";
    }
    const stepBy = (dir) => { el.scrollBy({ left: dir * Math.max(STEP_MIN_PX, el.clientWidth * STEP_RATIO), behavior: "smooth" }); };
    leftBtn.addEventListener("click", () => stepBy(-1));
    rightBtn.addEventListener("click", () => stepBy(1));
    el.addEventListener("scroll", sync, { passive: true });
    if (typeof ResizeObserver === "function") { new ResizeObserver(sync).observe(el); }
    // The line is drawn before the page holds it, so it has no width yet. It is placed as soon as the page holds it, and again at the next frame, once fonts have settled.
    pending.push(() => { center(); sync(); });
    if (typeof requestAnimationFrame === "function") { requestAnimationFrame(() => { center(); sync(); }); }
  }
  const pending = [];
  function settleLines() { pending.splice(0).forEach((place) => place()); }

  PMO.line = line;
  PMO.settleLines = settleLines;
})();
