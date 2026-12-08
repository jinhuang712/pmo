// The symbols of the page, drawn here so that the page loads nothing. A symbol says what a word would say, in less room.
(function () {
  "use strict";
  const NS = "http://www.w3.org/2000/svg";
  const GRID = 16, STROKE = 1.5, TURN = 2 * Math.PI;
  const SOLID = { fill: "currentColor", stroke: "none" };

  // Each icon is a list of shapes on a 16 by 16 grid, drawn as a line unless the shape says otherwise.
  const circle = (r, more) => ["circle", Object.assign({ cx: 8, cy: 8, r: r }, more)];
  const path = (d, more) => ["path", Object.assign({ d: d }, more)];
  const rect = (x, y, w, tall, more) => ["rect", Object.assign({ x: x, y: y, width: w, height: tall, rx: 0.75 }, more)];
  // A priority is three bars, like the bars of a signal: the more that are full, the sooner to act.
  const bar = (i, on) => rect(2.5 + 4.25 * i, 10 - 3.5 * i, 2.5, 3.5 + 3.5 * i, Object.assign({ opacity: on ? 1 : 0.25 }, SOLID));
  const bars = (n) => [bar(0, n > 0), bar(1, n > 1), bar(2, n > 2)];
  const RING = 5.75;

  const ICONS = {
    // A status is a circle that fills as the item moves on. A tick means it is said to be done, and a full disc means it is proven.
    "s-idea": [circle(RING, { "stroke-dasharray": "1.6 2.4" })],
    "s-agreed": [circle(RING)],
    "s-specced": [circle(RING), circle(1.6, SOLID)],
    "s-building": [circle(RING), path("M8 4.6a3.4 3.4 0 0 1 0 6.8z", SOLID)],
    "s-claimed": [circle(RING), path("M5.4 8.3l1.8 1.8 3.4-3.9")],
    "s-verified": [circle(6.5, SOLID), path("M5.2 8.3l1.9 1.9 3.7-4.2", { stroke: "var(--bg)" })],
    "s-not-planned": [circle(RING), path("M5.9 5.9l4.2 4.2M10.1 5.9l-4.2 4.2")],
    p0: bars(3), p1: bars(3), p2: bars(2), p3: bars(1),
    // What stands in the way of a checkpoint.
    ban: [circle(RING), path("M3.95 3.95l8.1 8.1")],
    bug: [path("M5.5 7a2.5 2.5 0 0 1 5 0v2.5a2.5 2.5 0 0 1-5 0z"), path("M5.5 8H3M13 8h-2.5M5.6 10.6L3.6 12M10.4 10.6l2 1.4M5.9 5.3L4.6 3.6M10.1 5.3l1.3-1.7")],
    // The panels.
    roadmap: [circle(1.6, { cx: 3.6, cy: 12.4 }), circle(1.6, { cx: 12.4, cy: 3.6 }), path("M5.2 12.4H10a2.2 2.2 0 0 0 0-4.4H6a2.2 2.2 0 0 1 0-4.4h4.8")],
    features: [path("M8 2.5l5.5 3-5.5 3-5.5-3z"), path("M2.5 9.5l5.5 3 5.5-3")],
    issues: [circle(RING), path("M8 5v3.4M8 10.9h.01")],
    designs: [path("M5 2.5v11M11 2.5v11M2.5 5h11M2.5 11h11")],
    docs: [path("M4 2.5h5l3 3v8H4z"), path("M9 2.5v3h3M6.2 9h3.6M6.2 11.3h3.6")],
    // The ways to look, and the small controls.
    list: [path("M5.5 4h8M5.5 8h8M5.5 12h8M2.5 4h.01M2.5 8h.01M2.5 12h.01")],
    board: [rect(2, 2.5, 3.2, 11, SOLID), rect(6.4, 2.5, 3.2, 6.5, SOLID), rect(10.8, 2.5, 3.2, 9, SOLID)],
    matrix: [rect(2.5, 2.5, 4.5, 4.5, { rx: 1 }), rect(9, 2.5, 4.5, 4.5, { rx: 1 }), rect(2.5, 9, 4.5, 4.5, { rx: 1 }), rect(9, 9, 4.5, 4.5, { rx: 1 })],
    eye: [path("M1.5 8s2.4-4.5 6.5-4.5S14.5 8 14.5 8s-2.4 4.5-6.5 4.5S1.5 8 1.5 8z"), circle(1.9)],
    "eye-off": [path("M1.5 8s2.4-4.5 6.5-4.5S14.5 8 14.5 8s-2.4 4.5-6.5 4.5S1.5 8 1.5 8z"), circle(1.9), path("M2.5 2.5l11 11")],
    chevron: [path("M4 6l4 4 4-4")],
    search: [circle(4.25, { cx: 7, cy: 7 }), path("M10.2 10.2l3.3 3.3")],
    sun: [circle(2.75), path("M8 1.5V3M8 13v1.5M1.5 8H3M13 8h1.5M3.4 3.4l1.1 1.1M11.5 11.5l1.1 1.1M3.4 12.6l1.1-1.1M11.5 4.5l1.1-1.1")],
    moon: [path("M13.2 9.6A5.6 5.6 0 1 1 6.4 2.8a4.5 4.5 0 0 0 6.8 6.8z")],
    copy: [rect(5.5, 5.5, 8, 8, { rx: 1.5 }), path("M10.5 5.5v-2a1 1 0 0 0-1-1h-6a1 1 0 0 0-1 1v6a1 1 0 0 0 1 1h2")],
    back: [path("M13 8H3M7 4L3 8l4 4")],
    check: [path("M3.8 8.4l2.7 2.7 5.7-6.2")],
  };

  function el(tag, attrs) {
    const e = document.createElementNS(NS, tag);
    Object.keys(attrs).forEach((k) => e.setAttribute(k, attrs[k]));
    return e;
  }
  // A symbol with a title is read out by its title. Without one it is decoration, and a screen reader skips it.
  function frame(size, opts, shapes) {
    const s = el("svg", { viewBox: "0 0 " + size + " " + size, width: size, height: size, class: "icon" + (opts.cls ? " " + opts.cls : "") });
    if (opts.title) { s.setAttribute("role", "img"); s.appendChild(el("title", {})).textContent = opts.title; } else { s.setAttribute("aria-hidden", "true"); }
    shapes.forEach((shape) => s.appendChild(el(shape[0], shape[1])));
    return s;
  }
  function icon(name, opts) { return frame(GRID, opts || {}, ICONS[name] || []); }

  // A ring that closes as the parts of a whole are verified: 4 of 5 is four fifths of a turn.
  function ring(done, total, size, title) {
    const r = size / 2 - STROKE, round = TURN * r, part = total ? done / total : 0, mid = size / 2;
    const arc = { cx: mid, cy: mid, r: r, class: "ring-arc", "stroke-dasharray": part * round + " " + round, transform: "rotate(-90 " + mid + " " + mid + ")" };
    return frame(size, { title: title, cls: "ring" }, [["circle", { cx: mid, cy: mid, r: r, class: "ring-track" }], ["circle", arc]]);
  }

  Object.assign(PMO, { icon, ring });
})();
