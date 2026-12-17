// The drawing that opens the roadmap: the open stops of a road, what waits for what, and what can start now. A checkpoint is a box with its number and a milestone
// a small square in brackets. Its name shows while the pointer rests on it, and a press opens it. roadplan.js says where each one stands, and this file draws it.
(function () {
  "use strict";
  const { h, svg, hashFor, isOpen, t } = PMO;
  // In pixels: the half of a box, the room between a line and a box, and the distance from one row to the next.
  const BOX = 13, PORT = BOX + 8, ROW = 54;
  // A line runs LEVEL from where it starts before it slants, and REST from the end of its slant to where it ends, each with half of its bend.
  const LEVEL = 18, REST = 20, BEND = 9, BEND_SHARE = 0.24, STRAIGHT = 12;
  // From one column to the next: at least NEAR, and no more than WIDE when there is room. EDGE is the room around the drawing.
  const NEAR = 50, WIDE = 150, EDGE = 9, GROUND = 22, CLOSE_GROUND = 18, GROUND_RX = 10, FRAME = 20, FRAME_RX = 8, BOX_RX = 4;
  const ARM = 4, CORE = 5, CORE_RX = 1.5, BASELINE = 4, LEAST = 0.01;
  // Two bars behind a stop that is held: how long and how far apart they are, and how far from the middle of the stop the first one stands, also where the stops stand close.
  const BAR = 5, BARS = 5, BAR_FROM = PORT + 1, BAR_PACKED = BOX + 4, ROOM = 2;

  function px(n) { return Math.round(n * 100) / 100; }
  function rise(link) { return Math.abs(link.to.row - link.from.row) * ROW; }
  // The least width of a line. A level line that others meet or leave keeps its stop out of the way of their slants.
  function need(link) {
    if (rise(link)) { return LEVEL + rise(link) + REST; }
    if (link.shared) { return LEVEL + REST; }
    return link.from.joint || link.to.joint ? LEVEL : STRAIGHT;
  }
  // How far from the place of its column the point stands where a line ends, on the left, or where one leaves a stop or a pack, on the right.
  function shift(p) { return p.side === "in" ? -PORT : PORT + p.wide * ROW; }

  /* ---- how wide each column is ---- */
  // The least place of each column, so that every line into it has its width.
  function leastColumns(plan) {
    const at = [], least = (p) => (p.joint ? Math.max(...plan.links.filter((l) => l.to === p).map((l) => least(l.from) + need(l))) : at[p.col] + shift(p));
    for (let col = 0; col < plan.cols; col += 1) {
      const from = plan.links.filter((l) => l.to.col === col).map((l) => least(l.from) + need(l) - shift(l.to));
      const past = plan.steps.filter((s) => s.col === col && s.rows).map((s) => at[col - 1] + 2 * PORT + LEVEL + s.rows * ROW + REST);
      at.push(col ? Math.max(at[col - 1] + NEAR + wideOf(plan, col - 1), ...from, ...past) : 0);
    }
    return at;
  }
  // How far the widest pack of a column reaches past the box of a stop.
  function wideOf(plan, col) { return Math.max(0, ...plan.packs.filter((p) => p.col === col).map((p) => p.wide * ROW)); }
  // The room that is left goes to the narrowest gaps first, so that the columns come to stand evenly.
  function spread(gaps, room) {
    let free = room - gaps.reduce((a, b) => a + b, 0);
    while (free > LEAST && gaps.length) {
      const low = Math.min(...gaps), narrow = gaps.map((g, i) => (g < low + LEAST ? i : -1)).filter((i) => i >= 0);
      const step = Math.min(Math.min(WIDE, ...gaps.filter((g) => g >= low + LEAST)) - low, free / narrow.length);
      if (step < LEAST) { return; }
      narrow.forEach((i) => { gaps[i] += step; });
      free -= step * narrow.length;
    }
  }
  function setColumns(plan, width, right) {
    const least = leastColumns(plan), gaps = least.slice(1).map((x, i) => x - least[i]), xs = [BOX + EDGE], end = right + wideOf(plan, plan.cols - 1);
    spread(gaps, width - xs[0] - end);
    gaps.forEach((g) => xs.push(xs.at(-1) + g));
    plan.stops.concat(plan.packs).forEach((s) => { s.x = xs[s.col] + (s.aside || 0) * ROW; });
    plan.points.filter((p) => !p.joint).forEach((p) => { p.x = xs[p.col] + shift(p); });
    // A joint where lines part stands as far left as its lines allow, and one where they meet as far right.
    const place = (p) => {
      if (p.x !== undefined) { return p.x; }
      p.x = p.joint === "start"
        ? Math.max(...plan.links.filter((l) => l.to === p).map((l) => place(l.from) + need(l)))
        : Math.min(...plan.links.filter((l) => l.from === p).map((l) => place(l.to) - need(l)));
      return p.x;
    };
    plan.points.forEach(place);
    return xs.at(-1) + end;
  }

  /* ---- the drawing ---- */
  function pathOf(link, yOf) {
    const { from, to } = link, y0 = yOf(from.row), y1 = yOf(to.row), far = rise(link), way = Math.sign(y1 - y0);
    if (!far) { return "M" + px(from.x) + "," + y0 + " H" + px(to.x); }
    const x0 = link.late ? to.x - REST - far : from.x + LEVEL, x1 = x0 + far, q = Math.min(BEND, far * BEND_SHARE);
    return "M" + px(from.x) + "," + y0 + " H" + px(x0 - q) + " Q" + px(x0) + "," + y0 + " " + px(x0 + q) + "," + px(y0 + way * q)
      + " L" + px(x1 - q) + "," + px(y1 - way * q) + " Q" + px(x1) + "," + y1 + " " + px(x1 + q) + "," + y1 + " H" + px(to.x);
  }
  function square(x, y, half, rx, cls) { return svg("rect", { x: px(x - half), y: y - half, width: 2 * half, height: 2 * half, rx, class: cls }); }
  function bars(s, y) {
    const x = s.x + (s.packed ? BAR_PACKED : BAR_FROM), bar = (at) => "M" + px(at) + "," + (y - BAR) + " v" + 2 * BAR;
    return [svg("rect", { x: px(x - ROOM), y: y - BAR - ROOM, width: BARS + 2 * ROOM, height: 2 * (BAR + ROOM), class: "graph-gap" + (s.packed ? " is-packed" : "") }),
      svg("path", { d: bar(x) + " " + bar(x + BARS), class: "graph-ink graph-bars" })];
  }
  function brackets(x, y) {
    const side = (dir) => "M" + px(x + dir * (BOX - ARM)) + "," + (y - BOX) + " h" + dir * ARM + " v" + 2 * BOX + " h" + -dir * ARM;
    return side(-1) + " " + side(1);
  }
  // What the drawing says of a stop, in words: a milestone starts nothing, so it is said to be open alone.
  function nameOf(it) {
    const { fs, done } = PMO.progress(it), stopped = PMO.restrictionOf(it);
    const name = it.kind === "milestone" ? it.title + t("road.gate_not_cleared_suffix", ", not cleared yet") : t("road.node_aria", "{title}, {done} of {total} verified", { title: it.title, done, total: fs.length });
    const state = stopped ? stopped.label : it.kind !== "milestone" && PMO.startState(it);
    return state ? name + t("list.sep", ", ") + state : name;
  }
  function stopOf(s, y, loop) {
    const it = s.stop, a = svg("a", { class: "graph-stop", href: hashFor({ id: it.id }), "data-peek": it.id, "aria-label": nameOf(it) });
    a.appendChild(square(s.x, y, FRAME, FRAME_RX, "graph-frame" + (PMO.state.id === it.id ? " is-open" : "")));
    if (it.kind === "milestone") {
      a.appendChild(svg("path", { d: brackets(s.x, y), class: "graph-ink" }));
      a.appendChild(square(s.x, y, CORE, CORE_RX, "graph-ink"));
    } else {
      a.appendChild(square(s.x, y, BOX, BOX_RX, "graph-box" + (loop ? " is-loop" : "")));
      a.appendChild(svg("text", { x: px(s.x), y: y + BASELINE, "text-anchor": "middle" })).textContent = it.number;
    }
    return a;
  }
  // What can start now stands on one pale ground, which runs on from one row to the next while no other stop stands between them. A pack has a ground of its own.
  function ground(x0, y0, x1, y1, cls) { return svg("rect", { x: px(x0 - GROUND), y: px(y0 - GROUND), width: px(x1 - x0 + 2 * GROUND), height: px(y1 - y0 + 2 * GROUND), rx: GROUND_RX, class: cls }); }
  function grounds(plan, ready, yOf) {
    const groups = [], green = plan.stops.filter((s) => s.packed && ready(s.stop)), whole = green.length === plan.stops.filter((s) => s.packed).length;
    plan.stops.filter((s) => !s.packed).toSorted((a, b) => a.col - b.col || a.row - b.row).forEach((s, i, all) => {
      if (!ready(s.stop)) { return; }
      if (i && all[i - 1].col === s.col && ready(all[i - 1].stop)) { groups.at(-1).push(s); } else { groups.push([s]); }
    });
    return plan.packs.map((p) => ground(p.x, yOf(p.row - p.up), p.x + p.wide * ROW, yOf(p.row + p.up), "graph-pack" + (whole ? " graph-ready" : "")))
      .concat(whole ? [] : green.map((s) => square(s.x, yOf(s.row), CLOSE_GROUND, FRAME_RX, "graph-ready")),
        groups.map((g) => ground(g[0].x, yOf(g[0].row), g[0].x, yOf(g.at(-1).row), "graph-ready")));
  }
  // A stop at the right edge needs the room of what is drawn about it.
  function rightOf(plan, ready) {
    const last = plan.stops.filter((s) => s.col === plan.cols - 1);
    if (last.some((s) => PMO.restrictionOf(s.stop))) { return BAR_FROM + BARS + ROOM; }
    return last.some((s) => s.packed || ready(s.stop) || s.stop.id === PMO.state.id) ? GROUND : BOX + 1;
  }
  function draw(plan, width, ready) {
    plan.points.forEach((p) => { delete p.x; });
    const total = setColumns(plan, width, rightOf(plan, ready)), top = plan.up * ROW + BOX + EDGE, yOf = (row) => px(top + row * ROW), height = px(yOf(plan.down) + BOX + EDGE);
    const map = svg("svg", { class: "graph", width: px(total), height, viewBox: "0 0 " + px(total) + " " + height });
    map.append(...grounds(plan, ready, yOf), ...plan.links.map((l) => svg("path", { d: pathOf(l, yOf), class: "graph-line" })),
      ...plan.stops.filter((s) => PMO.restrictionOf(s.stop)).flatMap((s) => bars(s, yOf(s.row))),
      ...plan.stops.map((s) => { s.el = stopOf(s, yOf(s.row), plan.loop.has(s.stop)); return s.el; }));
    return map;
  }

  // road: the checkpoints and milestones of one road in order. Only the open ones are drawn, and a road that is all reached has no drawing.
  function roadGraph(root, said, road) {
    const stops = road.filter(isOpen);
    if (!stops.length) { return; }
    const plan = PMO.roadPlan(stops, (it) => PMO.waitsOf(it).filter(isOpen));
    const ready = (it) => !it.waits && !PMO.restrictionOf(it) && (it.kind === "milestone" || it.status !== "idea");
    const el = h("div", { class: "line", role: "group", "aria-label": said });
    let drawn = 0;
    const fit = () => {
      if (!el.clientWidth || el.clientWidth === drawn) { return; }
      drawn = el.clientWidth;
      el.replaceChildren(draw(plan, drawn, ready));
    };
    const marks = () => plan.stops.map((s) => ({ el: s.el, start: s.x - BOX, end: s.x + BOX, focus: s.stop.id === PMO.state.id }));
    PMO.slide(root, el, { fit, marks, cls: " is-graph" });
    if (plan.loop.size) { root.appendChild(h("p", { class: "graph-say", text: t("waits.loop", "Some of these wait for each other in a loop, so they stand in no order.") })); }
  }

  PMO.roadGraph = roadGraph;
})();
