// The life of an item, drawn as a line. The full state machine has more states and more ways between them than the page shows:
// a reader needs the main line, and a state beside it only when the item is there.
(function () {
  "use strict";
  const { icon, svg, P, t, tk } = PMO;
  const WIDTH = 384, LEFT = 8, RIGHT = 376;
  // Heights: the main line, where a branch leaves it, where the branch lands, and the state at its end.
  const LINE_Y = 15, LEAVE_Y = 61, LAND_Y = 73, SIDE_Y = 88, SHORT = 60, TALL = 132, DATE = 14;
  const HALF = 8, CLEAR = 13, LABEL = 26, ROUND = 7;
  const SIDES = P.statuses.filter((s) => s.side).map((s) => s.name);
  const PHASE_MARKS = { planning: "specced", implementation: "building", testing: "claimed", delivery: "agreed", delivered: "verified" };
  const KINDS = ["feature", "task", "issue", "bug", "checkpoint", "screen", "story"];

  function way(d, cls) { return svg("path", { d: d, class: "way " + cls }); }
  // what: name, status (its symbol), date, and look, which is now, past or ahead. Only what the item has been through wears its colour.
  // The first stage starts at the edge of the text under it, and the last one ends where the line does, names and all.
  function anchor(x) {
    if (x === LEFT) { return { x: x - HALF, "text-anchor": "start" }; }
    return x === RIGHT ? { x: x + HALF, "text-anchor": "end" } : { x, "text-anchor": "middle" };
  }
  function state(what, x, y) {
    const { label, status, look, date } = what, at = anchor(x), g = svg("g", { class: "state is-" + look }), mark = icon("s-" + status, { cls: look === "ahead" ? "is-quiet" : "st-" + status });
    if (look === "now") { g.appendChild(svg("rect", { x: x - CLEAR, y: y - CLEAR, width: 2 * CLEAR, height: 2 * CLEAR, rx: ROUND, class: "state-now" })); }
    mark.setAttribute("x", x - HALF);
    mark.setAttribute("y", y - HALF);
    g.appendChild(mark);
    g.appendChild(svg("text", Object.assign({ y: y + LABEL }, at))).textContent = label;
    if (date) { g.appendChild(svg("text", Object.assign({ y: y + LABEL + DATE, class: "state-date" }, at))).textContent = date; }
    return g;
  }

  // The day an item last came to a stage. A checkpoint has phases, which are read from its work and have no day of their own,
  // and the stage that an item came in with, in the first commit of the store, has no day either.
  function dateOf(it, name) {
    const move = it.time && it.kind !== "checkpoint" ? it.time.moves.findLast((m) => m[0] === name) : null;
    return move && !(PMO.cameIn(it) && move[1] === it.time.added) ? PMO.day(move[1]) : "";
  }

  // Where an item is: the stages of its line, the place it has reached on it, and the state beside the line it went to, if any.
  function where(it) {
    const cp = it.kind === "checkpoint", line = cp ? P.phases : PMO.LINE;
    const at = line.indexOf(cp ? it.phase : it.from || it.status);
    return { cp, line, at: Math.max(0, at), side: SIDES.find((s) => s === it.status) || "", mark: (name) => (cp ? PHASE_MARKS[name] : name) };
  }
  function lookOf(i, w) {
    if (i === w.at && !w.side) { return "now"; }
    return i <= w.at ? "past" : "ahead";
  }
  function stageText(w, name) { return w.cp ? tk("phase", name, name) : tk("status", name, name.replace("-", " ")); }
  // The branch hangs from the stage that the item left.
  function branch(it, w, x) { return w.side ? [way("M" + x + " " + LEAVE_Y + "V" + LAND_Y, "is-lit"), state({ label: tk("status", w.side, w.side.replace("-", " ")), status: w.side, look: "now", date: dateOf(it, w.side) }, x, SIDE_Y)] : []; }
  function life(it) {
    const w = where(it), gap = (RIGHT - LEFT) / (w.line.length - 1), xs = w.line.map((_, i) => LEFT + gap * i);
    const cur = stageText(w, w.line[w.at]), said = w.side ? t("life.after", "{side}, after {stage}", { side: tk("status", w.side, w.side.replace("-", " ")), stage: cur }) : cur;
    const short = w.line.some((name) => dateOf(it, name)) ? SHORT : SHORT - DATE;
    const map = svg("svg", { viewBox: "0 0 " + WIDTH + " " + (w.side ? TALL : short), class: "life", role: "img", "aria-label": t("life.status", "Status: {said}", { said }) });
    const line = xs.slice(1).map((x, i) => way("M" + (xs[i] + CLEAR) + " " + LINE_Y + "H" + (x - CLEAR), i < w.at ? "is-lit" : "is-ahead"));
    const stages = w.line.map((name, i) => state({ label: stageText(w, name), status: w.mark(name), look: lookOf(i, w), date: i > w.at ? "" : dateOf(it, name) }, xs[i], LINE_Y));
    line.concat(stages, branch(it, w, xs[w.at])).forEach((x) => map.appendChild(x));
    return map;
  }
  function hasLife(it) { return !!it.status && KINDS.indexOf(it.kind) >= 0; }

  Object.assign(PMO, { life, hasLife });
})();
