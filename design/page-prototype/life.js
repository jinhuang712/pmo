// The life of an item, drawn as a line. The full state machine has more states and more ways between them than the page shows:
// a reader needs the main line, and a state beside it only when the item is there.
(function () {
  "use strict";
  const { icon, svg } = PMO;
  const WIDTH = 384, LEFT = 28, RIGHT = 354;
  // Heights: the main line, where a branch leaves it, where the branch lands, and the state at its end.
  const LINE_Y = 15, LEAVE_Y = 47, LAND_Y = 60, SIDE_Y = 75, SHORT = 46, TALL = 106;
  const HALF = 8, CLEAR = 13, LABEL = 26, ROUND = 7;
  const SIDES = ["on-hold", "halted", "not-planned", "archived"];
  const PHASE_MARKS = { planning: "specced", implementation: "building", testing: "claimed", delivery: "agreed", delivered: "verified" };
  const KINDS = ["feature", "task", "issue", "bug", "checkpoint"];

  function way(d, cls) { return svg("path", { d: d, class: "way " + cls }); }
  // look: now, past or ahead. Only what the item has been through wears its colour.
  function state(name, status, x, y, look) {
    const g = svg("g", { class: "state is-" + look }), mark = icon("s-" + status, { cls: look === "ahead" ? "is-quiet" : "st-" + status });
    if (look === "now") { g.appendChild(svg("rect", { x: x - CLEAR, y: y - CLEAR, width: 2 * CLEAR, height: 2 * CLEAR, rx: ROUND, class: "state-now" })); }
    mark.setAttribute("x", x - HALF);
    mark.setAttribute("y", y - HALF);
    g.appendChild(mark);
    g.appendChild(svg("text", { x: x, y: y + LABEL, "text-anchor": "middle" })).textContent = name.replace("-", " ");
    return g;
  }

  // Where an item is: the stages of its line, the place it has reached on it, and the state beside the line it went to, if any.
  function where(it) {
    const cp = it.kind === "checkpoint", line = cp ? PMO.PHASES : PMO.LINE;
    const at = line.indexOf(cp ? PMO.phase(it) : it.from || it.status);
    return { line, at: Math.max(0, at), side: SIDES.find((s) => s === it.status) || "", mark: (name) => (cp ? PHASE_MARKS[name] : name) };
  }
  function lookOf(i, w) {
    if (i === w.at && !w.side) { return "now"; }
    return i <= w.at ? "past" : "ahead";
  }
  // The branch hangs from the stage that the item left.
  function branch(w, x) { return w.side ? [way("M" + x + " " + LEAVE_Y + "V" + LAND_Y, "is-lit"), state(w.side, w.side, x, SIDE_Y, "now")] : []; }
  function life(it) {
    const w = where(it), gap = (RIGHT - LEFT) / (w.line.length - 1), xs = w.line.map((_, i) => LEFT + gap * i);
    const said = w.side ? w.side.replace("-", " ") + ", after " + w.line[w.at] : w.line[w.at];
    const map = svg("svg", { viewBox: "0 0 " + WIDTH + " " + (w.side ? TALL : SHORT), class: "life", role: "img", "aria-label": "Status: " + said });
    const line = xs.slice(1).map((x, i) => way("M" + (xs[i] + CLEAR) + " " + LINE_Y + "H" + (x - CLEAR), i < w.at ? "is-lit" : "is-ahead"));
    const stages = w.line.map((name, i) => state(name, w.mark(name), xs[i], LINE_Y, lookOf(i, w)));
    line.concat(stages, branch(w, xs[w.at])).forEach((x) => map.appendChild(x));
    return map;
  }
  function hasLife(it) { return !!it.status && KINDS.indexOf(it.kind) >= 0; }

  Object.assign(PMO, { life, hasLife });
})();
