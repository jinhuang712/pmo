// The symbols of the page, drawn here so that the page loads nothing. A symbol says what a word would say, in less room.
(function () {
  "use strict";
  // The name of the SVG language, read from the empty drawing in the page.
  const NS = document.getElementById("blank").namespaceURI;
  const GRID = 16, CORNER = 0.27;
  const SOLID = { fill: "currentColor", stroke: "none" };

  // Each icon is a list of shapes on a 16 by 16 grid, drawn as a line unless the shape says otherwise.
  const circle = (r, more) => ["circle", Object.assign({ cx: 8, cy: 8, r: r }, more)];
  const path = (d, more) => ["path", Object.assign({ d: d }, more)];
  const rect = (x, y, w, tall, more) => ["rect", Object.assign({ x: x, y: y, width: w, height: tall, rx: 0.75 }, more)];
  // A priority is three bars, like the bars of a signal: the more that are full, the sooner to act.
  const bar = (i, on) => rect(2.5 + 4.25 * i, 10 - 3.5 * i, 2.5, 3.5 + 3.5 * i, Object.assign({ opacity: on ? 1 : 0.25 }, SOLID));
  const bars = (n) => [bar(0, n > 0), bar(1, n > 1), bar(2, n > 2)];
  const RING = 5.75;
  // A status is a square. The box is the same for every stage, and what is drawn in it says how far the item has come.
  const box = (more) => ["rect", Object.assign({ x: 2.75, y: 2.75, width: 10.5, height: 10.5, rx: 2.75 }, more)];

  // A goal is a target.
  const TARGET = [circle(RING), circle(2.6), circle(0.5, SOLID)];
  const ICONS = {
    // An idea is a box in broken lines, and an agreed item is a box. A spec is written lines, and work fills the box from the bottom.
    // A tick means the item is said to be done, and a full box with a tick means it is proven.
    "s-idea": [box({ "stroke-dasharray": "2.1 2.6" })],
    "s-agreed": [box()],
    "s-specced": [box(), path("M5.8 6.5h4.4M5.8 9.5h2.6")],
    "s-building": [box(), path("M3.5 8.2h9v2.3a2 2 0 0 1-2 2h-5a2 2 0 0 1-2-2z", SOLID)],
    "s-claimed": [box(), path("M5.5 8.2l1.8 1.8 3.3-3.8")],
    "s-verified": [box(SOLID), box(), path("M5.5 8.2l1.8 1.8 3.3-3.8", { stroke: "var(--bg)" })],
    "s-not-planned": [box(), path("M5.6 10.4l4.8-4.8")],
    p0: bars(3), p1: bars(3), p2: bars(2), p3: bars(1), p9: bars(0),
    bug: [path("M5.5 7a2.5 2.5 0 0 1 5 0v2.5a2.5 2.5 0 0 1-5 0z"), path("M5.5 8H3M13 8h-2.5M5.6 10.6L3.6 12M10.4 10.6l2 1.4M5.9 5.3L4.6 3.6M10.1 5.3l1.3-1.7")],
    // Beside the main line: on hold is a pause, halted is a cross, and archived is a box with a lid.
    "s-on-hold": [box(), path("M6.4 6v4M9.6 6v4")],
    "s-halted": [box(), path("M6 6l4 4M10 6l-4 4")],
    "s-archived": [path("M2.5 3.2h11v3h-11zM3.5 6.2v6.6h9V6.2M6.6 8.9h2.8")],
    // On the road: a milestone is a square in brackets, and a release is a tag.
    gate: [path("M3.7 3H1.8v10h1.9M12.3 3h1.9v10h-1.9"), rect(5.5, 5.5, 5, 5, Object.assign({ rx: 1.5 }, SOLID))],
    tag: [path("M2.5 2.5h5.2l5.8 5.8-5.2 5.2-5.8-5.8z"), path("M5.4 5.4h.01")],
    // The type of a feature: a wand, a pin for what must stay, and a thumb up. A file has a clip.
    "t-magical": [path("M2.4 13.6L8.8 7.2M4.6 3.2v2M3.6 4.2h2M13 10.8v2M12 11.8h2"), path("M11.2 1l1 2.8 2.8 1-2.8 1-1 2.8-1-2.8-2.8-1 2.8-1z", SOLID)],
    "t-must-have": [path("M5.4 2.2h5.2M6.3 2.2v4.3L4.2 9.2h7.6L9.7 6.5V2.2M8 9.2v4.8")],
    "t-good-to-have": [path("M5 7v6.7M10 3.9L9.4 6.8h3.8a1.3 1.3 0 0 1 1.3 1.7l-1.5 4.3a1.3 1.3 0 0 1-1.3.9H2.9a1.2 1.2 0 0 1-1.2-1.2V8.2A1.2 1.2 0 0 1 2.9 7h1.9a1.3 1.3 0 0 0 1.2-.7L8 1.9a2 2 0 0 1 2 2z")],
    // The type of an eval, which is how it is judged: by a person who agrees, by a rule that is a lock, by a clock, by two bars side by side, by a line to stay under, and by a ruler that only reads.
    "t-verdict": [circle(2.5, { cx: 6, cy: 5 }), path("M1.8 13.4c0-2.7 1.8-4.3 4.2-4.3 1 0 1.9.3 2.6.8M9.6 11.6l1.7 1.7 3-3.4")],
    "t-constraint": [rect(3.2, 7, 9.6, 6.6, { rx: 1.4 }), path("M5.3 7V5.3a2.7 2.7 0 0 1 5.4 0V7")],
    "t-benchmark": [circle(4.6, { cy: 9.2 }), path("M8 9.2V6.6M6.5 1.9h3M8 1.9v2.5")],
    "t-comparison": [rect(3.6, 3.4, 3, 8.2), rect(9.4, 7, 3, 4.6), path("M2.2 13.8h11.6")],
    "t-threshold": [path("M2.2 4h11.6", { "stroke-dasharray": "2.1 2.2" }), path("M2.2 13.2l3.6-4 2.8 2.2 5.2-4.6")],
    "t-measure": [rect(1.8, 5.4, 12.4, 5.2, { rx: 1 }), path("M4.6 5.4v2M7 5.4v2.8M9.4 5.4v2M11.8 5.4v2.8")],
    clip: [path("M12.8 7.4l-5 5a3 3 0 0 1-4.2-4.2l5.4-5.4a2 2 0 0 1 2.8 2.8l-5.3 5.3a1 1 0 0 1-1.4-1.4l4.7-4.7")],
    note: [path("M3 2.5h10v8l-3 3H3z"), path("M10 13.5v-3h3")],
    // A goal is a target, an eval is a gauge, and a taskset is a stack of cards. A value that nothing judges is a short line.
    goals: TARGET,
    eval: [path("M2.6 11.6a5.9 5.9 0 1 1 10.8 0M8 10.2l2.6-3.6")],
    taskset: [rect(2.5, 6.5, 11, 7, { rx: 1.5 }), path("M4.2 4.3h7.6M5.8 2.2h4.4")],
    recorded: [path("M4.5 8h7", { "stroke-width": 2.4 })],
    // The class of an issue: a discussion is a speech bubble, a todo is a pencil, and a bug is a bug.
    discussion: [path("M2.2 3.2h11.6v8H7.6l-3 2.6v-2.6H2.2z")],
    todo: [path("M3 13l.8-3.2 7-7 2.4 2.4-7 7zM9.2 4.4l2.4 2.4")],
    // The panels.
    tasks: [path("M2.5 4.6l1.3 1.3 2.2-2.6M2.5 11.1l1.3 1.3L6 9.8M8.8 4.8h4.7M8.8 11.3h4.7")],
    roadmap: [circle(1.6, { cx: 3.6, cy: 12.4 }), circle(1.6, { cx: 12.4, cy: 3.6 }), path("M5.2 12.4H10a2.2 2.2 0 0 0 0-4.4H6a2.2 2.2 0 0 1 0-4.4h4.8")],
    features: [path("M8 2.5l5.5 3-5.5 3-5.5-3z"), path("M2.5 9.5l5.5 3 5.5-3")],
    story: [path("M8 4.5c-1.5-1.5-3.5-2-6-1.5v9c2.5-.5 4.5 0 6 1.5 1.5-1.5 3.5-2 6-1.5V3c-2.5-.5-4.5 0-6 1.5zm0 0v9")],
    issues: [circle(RING), path("M8 5v3.4M8 10.9h.01")],
    // A decision is a fork where one way is taken, a design is a ruler, and a screen is a window.
    decisions: [path("M8 14V9.2M8 9.2L4 5.2V2.6M2.2 4.4L4 2.6l1.8 1.8"), path("M8 9.2l4-4V2.6", { opacity: 0.4 })],
    designs: [path("M2.3 10.4l8.1-8.1 3.3 3.3-8.1 8.1zM5 7.7l1.4 1.4M7.1 5.6l1.9 1.9M9.2 3.5l1.4 1.4")],
    uiux: [rect(2, 3, 12, 10, { rx: 1.5 }), path("M2 6.2h12M6.2 6.2V13")],
    docs: [path("M4 2.5h5l3 3v8H4z"), path("M9 2.5v3h3M6.2 9h3.6M6.2 11.3h3.6")],
    // The ways to look, and the small controls.
    list: [path("M5.5 4h8M5.5 8h8M5.5 12h8M2.5 4h.01M2.5 8h.01M2.5 12h.01")],
    sort: [path("M4.5 3v10M2.3 10.8L4.5 13l2.2-2.2M9 4h4.5M9 8h3.2M9 12h1.8")],
    // The fields that a list is grouped and sorted by. Each has a drawing of its own, since one value, such as P2, does not stand for its field.
    "f-status": [rect(1.5, 5, 5.5, 6, { rx: 1.5 }), rect(9, 5, 5.5, 6, { rx: 1.5, fill: "currentColor" })],
    "f-priority": [path("M4 14V2.6M4 3.2h8.4l-2.2 2.9 2.2 2.9H4")],
    "f-type": [path("M8 2l2.9 4.9H5.1z"), circle(2.4, { cx: 4.5, cy: 11.3 }), rect(9.3, 9, 4.6, 4.6)],
    "f-effort": [circle(1.7, { cy: 4 }), path("M5.2 6.2h5.6l2 7.3H3.2z")],
    "f-tree": [path("M3.5 2.5v8.7a1.3 1.3 0 0 0 1.3 1.3h2M3.5 6.5h3.3M9.3 6.5h4.2M9.3 12.5h4.2M3.5 2.5h6")],
    "f-checkpoint": [path("M1.2 8h13.6"), rect(4.6, 4.6, 6.8, 6.8, { rx: 1.8, fill: "currentColor" })],
    "f-objective": TARGET,
    "f-tag": [path("M6.4 2.5l-1.6 11M11.2 2.5l-1.6 11M2.8 5.8h10.8M2.4 10.2h10.8")],
    clock: [circle(RING), path("M8 4.8V8l2.2 1.6")],
    letters: [path("M3.5 12.5L8 3.5l4.5 9M5.2 9.5h5.6")],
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
  // sym is the name of the drawing, and word what it says here. The legend reads both.
  function named(s, sym, word) { s.dataset.sym = sym; if (word) { s.dataset.word = word; } return s; }
  // A name that has no drawing yet, such as a type that was added later, is drawn as the first letter of its title. The legend says the rest.
  function letter(word) {
    const e = el("text", { x: 8, y: 12, "text-anchor": "middle", "font-size": 11, "font-weight": 600, fill: "currentColor", stroke: "none" });
    e.textContent = word[0].toUpperCase();
    return e;
  }
  function icon(name, opts) {
    const s = frame(GRID, opts || {}, ICONS[name] || []), word = opts && opts.title;
    if (!ICONS[name] && word) { s.appendChild(letter(word)); }
    return named(s, name, word);
  }

  // A square whose edge closes as the parts of a whole are verified: 4 of 5 is four fifths of the way round.
  // The length of the edge is set to 1, so a part of the whole is the same part of the edge.
  function ring(done, total, size, title) {
    const part = total ? done / total : 0, edge = { x: 1, y: 1, width: size - 2, height: size - 2, rx: size * CORNER, pathLength: 1 };
    const track = ["rect", Object.assign({ class: "ring-track" }, edge)], arc = ["rect", Object.assign({ class: "ring-arc", "stroke-dasharray": part + " 1" }, edge)];
    // A round line of no length is still a dot, so an empty square gets no line at all.
    return named(frame(size, { title: title, cls: "ring" }, part ? [track, arc] : [track]), "ring");
  }
  // A count that has no stage of its own. A whole one is the square of a finished item, since a full ring looks like one that is part done.
  function portion(done, total, size, title) {
    if (!total || done < total) { return ring(done, total, size, title); }
    // Its title is a count, so the legend gets the word of the stage.
    return named(icon("s-verified", { title: title, cls: "st-verified" }), "s-verified", PMO.tk("status", "verified", "verified"));
  }

  Object.assign(PMO, { svg: el, icon, ring, portion });
})();
