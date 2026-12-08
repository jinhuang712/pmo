// The life of an item, drawn as a map: the main line on top, the states beside it below, and the way the item took lit up.
(function () {
  "use strict";
  const { icon, svg } = PMO;
  const WIDTH = 384, HEIGHT = 134, LEFT = 28, RIGHT = 354;
  // Heights on the map: the main line, where a way leaves it, the rail that the open stages share, and the states beside the line.
  const LINE_Y = 30, LEAVE_Y = 60, RAIL_Y = 68, LAND_Y = 88, SIDE_Y = 102;
  const HALF = 8, CLEAR = 13, LABEL = 22, TIP = 3.5;
  const SIDES = { "on-hold": 60, halted: 158.4, "not-planned": 256.8, archived: RIGHT };
  const PHASE_MARKS = { planning: "specced", implementation: "building", testing: "claimed", delivery: "agreed", delivered: "verified" };
  const KINDS = ["feature", "task", "issue", "bug", "checkpoint"];

  function way(d, cls) { return svg("path", { d: d, class: "way" + (cls ? " " + cls : "") }); }
  function down(x, y) { return "M" + (x - TIP) + " " + (y - TIP) + "L" + x + " " + y + "L" + (x + TIP) + " " + (y - TIP); }
  function up(x, y) { return "M" + (x - TIP) + " " + (y + TIP) + "L" + x + " " + y + "L" + (x + TIP) + " " + (y + TIP); }
  function right(x, y) { return "M" + (x - TIP) + " " + (y - TIP) + "L" + x + " " + y + "L" + (x - TIP) + " " + (y + TIP); }

  // look: now, past or ahead. Only what the item has been through wears its colour.
  function state(name, status, x, y, look) {
    const g = svg("g", { class: "state is-" + look }), mark = icon("s-" + status, { cls: look === "ahead" ? "is-quiet" : "st-" + status });
    if (look === "now") { g.appendChild(svg("rect", { x: x - CLEAR, y: y - CLEAR, width: 2 * CLEAR, height: 2 * CLEAR, rx: 7, class: "state-now" })); }
    mark.setAttribute("x", x - HALF);
    mark.setAttribute("y", y - HALF);
    g.appendChild(mark);
    g.appendChild(svg("text", { x: x, y: y + LABEL + 4, "text-anchor": "middle" })).textContent = name.replace("-", " ");
    return g;
  }

  // Where an item is: the stages of its line, the place it has reached on it, and the state beside the line it went to, if any.
  function where(it) {
    const cp = it.kind === "checkpoint", line = cp ? PMO.PHASES : PMO.LINE, side = SIDES[it.status] ? it.status : "";
    const at = line.indexOf(cp ? PMO.phase(it) : it.from || it.status);
    return { line, at: Math.max(0, at), side, mark: (name) => (cp ? PHASE_MARKS[name] : name), back: cp ? [2, 1] : [4, 3] };
  }
  function ways(w, xs) {
    const last = xs.length - 1, [from, to] = w.back, arc = LINE_Y - CLEAR - 1;
    const line = xs.slice(1).map((x, i) => way("M" + (xs[i] + CLEAR) + " " + LINE_Y + "H" + (x - CLEAR), i < w.at ? "is-lit" : "is-ahead"));
    const both = ["on-hold", "halted"].map((s) => way("M" + SIDES[s] + " " + RAIL_Y + "V" + LAND_Y + down(SIDES[s], LAND_Y) + up(SIDES[s], RAIL_Y + 1)));
    const away = SIDES["not-planned"], end = SIDES.archived;
    return line.concat(both, [
      // A claim that fails its proof goes back to work.
      way("M" + (xs[from] - 4) + " " + arc + "Q" + (xs[from] + xs[to]) / 2 + " " + (arc - 16) + " " + (xs[to] + 4) + " " + arc + "l5 .4m-5 -.4l2.1 -4.5"),
      // Every stage but the last can leave the line, so they share one rail.
      way("M" + xs[0] + " " + LEAVE_Y + "V" + RAIL_Y + "H" + xs[last - 1] + "V" + LEAVE_Y),
      way("M" + away + " " + RAIL_Y + "V" + LAND_Y + down(away, LAND_Y)),
      way("M" + end + " " + LEAVE_Y + "V" + LAND_Y + down(end, LAND_Y)),
      way("M" + (away + CLEAR + 2) + " " + SIDE_Y + "H" + (end - CLEAR - 2) + right(end - CLEAR - 2, SIDE_Y))]);
  }
  // The way from the stage the item left to the state it is in.
  function taken(w, xs) {
    if (!w.side) { return []; }
    const x = xs[w.at], to = SIDES[w.side], straight = Math.abs(x - to) < 1;
    return [way("M" + x + " " + LEAVE_Y + (straight ? "" : "V" + RAIL_Y + "H" + to) + "V" + LAND_Y + down(to, LAND_Y), "is-lit")];
  }
  function lookOf(i, w) {
    if (i === w.at && !w.side) { return "now"; }
    return i <= w.at ? "past" : "ahead";
  }
  function life(it) {
    const w = where(it), gap = (RIGHT - LEFT) / (w.line.length - 1), xs = w.line.map((_, i) => LEFT + gap * i);
    const said = w.side ? it.status + ", after " + w.line[w.at] : w.line[w.at];
    const map = svg("svg", { viewBox: "0 0 " + WIDTH + " " + HEIGHT, class: "life", role: "img", "aria-label": "Status: " + said });
    ways(w, xs).concat(taken(w, xs)).forEach((x) => map.appendChild(x));
    w.line.forEach((name, i) => map.appendChild(state(name, w.mark(name), xs[i], LINE_Y, lookOf(i, w))));
    Object.keys(SIDES).forEach((s) => map.appendChild(state(s, s, SIDES[s], SIDE_Y, s === w.side ? "now" : "ahead")));
    return map;
  }
  function hasLife(it) { return !!it.status && KINDS.indexOf(it.kind) >= 0; }

  Object.assign(PMO, { life, hasLife });
})();
