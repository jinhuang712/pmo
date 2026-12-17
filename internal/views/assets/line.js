// The line that opens the roadmap of a project with modules: its milestones and releases in order, each a small square held by brackets, with its name and how far it is.
// Green is reached, and ink is the next one. A drawing wider than its room scrolls, and a cue at each end counts the stops out of sight.
(function () {
  "use strict";
  const { h, hashFor, isClosed, t } = PMO;
  // EDGE_PX is the room a cue takes at an end of the line.
  const OVERFLOW_PX = 4, EDGE_PX = 44, STEP_MIN_PX = 220, STEP_RATIO = 0.6;

  function look(it, next) {
    if (isClosed(it.status)) { return " is-past"; }
    return it === next ? " is-aim" : "";
  }
  function held(m, next) { return h("a", { class: "held" + look(m, next), href: hashFor({ id: m.id }), "data-peek": m.id, "aria-label": m.title + (isClosed(m.status) ? t("road.gate_cleared_suffix", ", cleared") : t("road.gate_not_cleared_suffix", ", not cleared yet")) }, h("span", { class: "held-in" })); }
  // Clean slim gapped rails: solid green for completed stops, quiet neutral grey for open and upcoming stops.
  function way(it) {
    return h("span", { class: "way-on" + (isClosed(it.status) ? " is-done" : "") });
  }
  function leg(it, { next, last, counts }) {
    const end = it === last;
    return h("div", { class: "leg" + look(it, next) + (end ? " is-end" : "") },
      h("div", { class: "run" }, held(it, next), end ? null : way(it)),
      h("div", { class: "leg-meta" },
        h("a", { class: "leg-name", href: hashFor({ id: it.id }), "data-peek": it.id, tabindex: "-1" }, PMO.ticks(it.title)),
        h("span", { class: "leg-frac", text: counts.get(it) })));
  }
  // stops: the milestones and releases in order, and counts: how far each is.
  function line(root, said, { stops, counts }) {
    const next = stops.find((it) => !isClosed(it.status)), at = { next, last: stops.at(-1), counts };
    const el = h("div", { class: "line", role: "group", "aria-label": said }, stops.map((it) => leg(it, at)));
    slide(root, el, { marks: () => Array.from(el.children, (g, i) => ({ el: g, start: g.offsetLeft, end: g.offsetLeft + g.firstChild.firstChild.offsetWidth, focus: stops[i] === next })) });
  }

  // A drawing of stops that scrolls when it is wider than its room. marks: where each stop starts and ends and the one to start at, and fit: draws it for the room it has.
  function slide(root, el, { marks, fit, cls }) {
    const leftBtn = h("button", { type: "button", class: "line-cue is-left", hidden: true, "aria-label": t("road.earlier", "Show earlier stops") });
    const rightBtn = h("button", { type: "button", class: "line-cue is-right", hidden: true, "aria-label": t("road.later", "Show later stops") });
    const wrap = root.appendChild(h("div", { class: "line-wrap" + (cls || "") }, leftBtn, el, rightBtn));
    const center = () => {
      const now = marks().find((m) => m.focus);
      if (now && el.scrollWidth > el.clientWidth + OVERFLOW_PX) { el.scrollLeft = Math.max(0, (now.start + now.end - el.clientWidth) / 2); }
    };
    // A stop that the edge or a cue would cut in half is hidden whole, and the cue counts it.
    function sync() {
      const sl = el.scrollLeft, cw = el.clientWidth, sw = el.scrollWidth, wide = sw > cw + OVERFLOW_PX;
      const hasLeft = wide && sl > OVERFLOW_PX, hasRight = wide && sl + cw < sw - OVERFLOW_PX;
      const from = sl + (hasLeft ? EDGE_PX : 0), to = sl + cw - (hasRight ? EDGE_PX : 0);
      let leftHidden = 0, rightHidden = 0;
      marks().forEach((m) => {
        const before = m.start < from, after = m.end > to;
        leftHidden += Number(before);
        rightHidden += Number(after && !before);
        m.el.classList.toggle("is-cut", before || after);
      });
      wrap.classList.toggle("has-left", hasLeft && leftHidden > 0);
      wrap.classList.toggle("has-right", hasRight && rightHidden > 0);
      leftBtn.hidden = !(hasLeft && leftHidden > 0);
      rightBtn.hidden = !(hasRight && rightHidden > 0);
      leftBtn.textContent = "‹ " + leftHidden;
      rightBtn.textContent = rightHidden + " ›";
    }
    const stepBy = (dir) => { el.scrollBy({ left: dir * Math.max(STEP_MIN_PX, el.clientWidth * STEP_RATIO), behavior: "smooth" }); };
    const settle = () => { if (fit) { fit(); } };
    leftBtn.addEventListener("click", () => stepBy(-1));
    rightBtn.addEventListener("click", () => stepBy(1));
    el.addEventListener("scroll", sync, { passive: true });
    if (typeof ResizeObserver === "function") { new ResizeObserver(() => { settle(); sync(); }).observe(el); }
    // It is drawn before the page holds it, so it has no width yet. It is placed as soon as the page holds it, and again at the next frame, once fonts have settled.
    pending.push(() => { settle(); center(); sync(); });
    if (typeof requestAnimationFrame === "function") { requestAnimationFrame(() => { center(); sync(); }); }
  }
  const pending = [];
  function settleLines() { pending.splice(0).forEach((place) => place()); }

  Object.assign(PMO, { line, slide, settleLines });
})();
