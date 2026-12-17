"use strict";

// Reads the drawing of every road as a person does, from the boxes and the lines alone, and holds what it says against what each stop waits for.
const BOX = 13, PORT = 21, FRAME = 20, GROUND = 22, SAMPLE = 3;
const all = (selector) => Array.from(document.querySelectorAll(selector));
const number = (el, name) => Number(el.getAttribute(name));
const near = (a, b) => Math.abs(a[0] - b[0]) < 0.1 && Math.abs(a[1] - b[1]) < 0.1;
const sorted = (set) => Array.from(set).toSorted().join(" ");
const go = (hash) => new Promise((resolve) => {
  window.addEventListener("hashchange", () => setTimeout(resolve, 0), { once: true });
  location.hash = hash;
});
const { isOpen, waitsOf } = PMO;
const said = [];

// What the plan says: the open stops that a stop waits for, and how long the longest chain of them is.
function before(it) {
  const found = new Set(), rest = [it];
  while (rest.length) { waitsOf(rest.pop()).filter(isOpen).forEach((w) => { if (!found.has(w)) { found.add(w); rest.push(w); } }); }
  return found;
}
const deep = (it) => Math.max(0, ...waitsOf(it).filter(isOpen).map((w) => deep(w) + 1));

// What the drawing says: each stop with the points where its lines end and start, and the lines as their two ends.
function read() {
  const packs = all(".graph-pack").map((r) => {
    const x = number(r, "x"), y = number(r, "y"), w = number(r, "width"), h = number(r, "height"), middle = y + h / 2;
    return { holds: (s) => s.x > x && s.x < x + w && s.y > y && s.y < y + h, into: [x + GROUND - PORT, middle], out: [x + w - GROUND + PORT, middle] };
  });
  const stops = all(".graph-stop").map((a) => {
    const frame = a.querySelector(".graph-frame"), s = { id: a.dataset.peek, x: number(frame, "x") + FRAME, y: number(frame, "y") + FRAME };
    const pack = packs.find((p) => p.holds(s));
    return Object.assign(s, pack ? { into: pack.into, out: pack.out, packed: true } : { into: [s.x - PORT, s.y], out: [s.x + PORT, s.y] });
  });
  const lines = all(".graph-line").map((el) => {
    const d = el.getAttribute("d"), ends = d.match(/^M([\d.]+),([\d.]+) H.*?(?:,([\d.]+) )?H?([\d.]+)$/);
    if (!ends) { said.push("a line does not start and end level: " + d); return { el, from: [0, 0], to: [0, 0] }; }
    return { el, from: [Number(ends[1]), Number(ends[2])], to: [Number(ends[4]), Number(ends[3] || ends[2])] };
  });
  return { stops, lines };
}
function drawnBefore(stop, { stops, lines }) {
  const found = new Set(), seen = new Set(), rest = [stop.into];
  while (rest.length) {
    const at = rest.pop();
    lines.filter((l) => near(l.to, at) && !seen.has(l)).forEach((l) => {
      seen.add(l);
      rest.push(l.from);
      stops.filter((s) => near(s.out, l.from)).forEach((s) => { found.add(s.id); rest.push(s.into); });
    });
  }
  return found;
}
function checkRoad(name, module) {
  const items = PMO.DATA.items.filter((it) => it.module === module && (it.kind === "checkpoint" || it.kind === "milestone") && isOpen(it)), byId = new Map(items.map((it) => [it.id, it]));
  const drawn = read(), { stops, lines } = drawn, wrong = (what) => said.push(name + ": " + what);
  if (sorted(stops.map((s) => s.id)) !== sorted(items.map((it) => it.id))) { wrong("draws " + sorted(stops.map((s) => s.id))); return; }
  const levels = new Set(), column = new Map(), green = all(".graph-ready").map((r) => [number(r, "x"), number(r, "y"), number(r, "width"), number(r, "height")]);
  stops.forEach((s) => {
    const it = byId.get(s.id), waits = before(it), want = sorted(Array.from(waits, (w) => w.id)), got = sorted(drawnBefore(s, drawn));
    if (want !== got) { wrong(s.id + " waits for [" + want + "], and the lines lead to it from [" + got + "]"); }
    if (it.kind === "milestone") { levels.add(s.y); }
    if (!s.packed) {
      const depth = deep(it);
      if (column.has(depth) && Math.abs(column.get(depth) - s.x) > 0.1) { wrong(s.id + " stands out of its column"); }
      column.set(depth, s.x);
    }
    const free = !waits.size && !PMO.isHeld(it), shown = green.some(([x, y, w, h]) => s.x > x && s.x < x + w && s.y > y && s.y < y + h);
    if (free !== shown) { wrong(s.id + (shown ? " is said to be free to start" : " is not said to be free to start")); }
    if (stops.some((o) => o !== s && Math.abs(o.x - s.x) < 2 * BOX && Math.abs(o.y - s.y) < 2 * BOX)) { wrong(s.id + " stands on another stop"); }
  });
  if (levels.size > 1) { wrong("the milestones stand on " + levels.size + " levels"); }
  lines.forEach((l) => {
    for (let at = 0, end = l.el.getTotalLength(); at <= end; at += SAMPLE) {
      const p = l.el.getPointAtLength(at), hit = stops.find((s) => Math.abs(s.x - p.x) < BOX && Math.abs(s.y - p.y) < BOX);
      if (hit) { wrong("a line runs through " + hit.id); return; }
    }
  });
}

const modules = PMO.DATA.items.filter((it) => it.kind === "module").map((m) => m.id);
// One road after another, since the page shows one at a time.
modules.reduce((done, id) => done.then(() => go("module=" + id)).then(() => checkRoad(id, id)), Promise.resolve())
  .then(() => (said.length ? said.slice(0, 12).join(" | ") : "passed " + modules.length)).catch((error) => "failed " + error.stack).then((text) => {
  const out = document.createElement("output");
  out.id = "graph-result";
  out.textContent = text;
  document.body.appendChild(out);
});
