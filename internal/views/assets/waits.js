/* The open prerequisites of a selected checkpoint, milestone or release, as the owner chose them on 2026-12-14 and
   2026-12-15. On top, a graph from left to right, one stop to a column in the order of the road: bare nodes, whose
   title shows on hover; what can be acted on now on a soft green ground; only the waits that no other path of waits
   gives; a line changes row by a 45-degree slant with rounded bends; lines into a node curve level and meet on one
   short stub a gap before it, and lines out of a node leave along one stub a gap after it. A gap between two columns
   widens to fit the slants in it. The road is cut into segments, each tied off by its milestone: a dashed rule after
   each, lines within a segment or from its milestone into the next, and a small quiet mark above a stop for a wait
   that reaches across a segment. Below, one block to a segment: its stops as a small tree, a rail falling onto the
   milestone that ties it off, and what a stop waits for outside its segment after its name. The engine lays it all
   out (PrereqGraph); this only draws it. */
(function () {
  const { h, t, tk, byId, hashFor } = PMO;
  const NODE = 28, STEP = 60, ROW = 44, GAP = 7, STUB = 20, BEND = 11, PAD = 26, FRAME = 20, CHIP = 18;
  // A mark across a segment sits this far left of the centre of its stop and this far above it, the next one a step on.
  const CHIP_LEFT = 6, CHIP_STEP = 20, CHIP_RISE = 28;

  function corner(a, b, c, r) {
    const sign = (v) => (v > 0) - (v < 0);
    const r1 = Math.min(r, (Math.abs(b[0] - a[0]) + Math.abs(b[1] - a[1])) / 2, (Math.abs(c[0] - b[0]) + Math.abs(c[1] - b[1])) / 2);
    const [sx, sy, tx, ty] = [sign(b[0] - a[0]), sign(b[1] - a[1]), sign(c[0] - b[0]), sign(c[1] - b[1])];
    return " L" + (b[0] - sx * r1) + "," + (b[1] - sy * r1) + " Q" + b[0] + "," + b[1] + " " + (b[0] + tx * r1) + "," + (b[1] + ty * r1);
  }
  // A path through the points, each bend rounded.
  function rounded(pts) {
    let d = "M" + pts[0][0] + "," + pts[0][1];
    for (let i = 1; i < pts.length - 1; i++) { d += corner(pts[i - 1], pts[i], pts[i + 1], BEND); }
    return d + " L" + pts[pts.length - 1][0] + "," + pts[pts.length - 1][1];
  }

  // The gap after each column: STEP, or wider where a line changes rows in it, to fit the slant, one stub and the
  // gaps at both ends.
  function gaps(w, half) {
    const out = Array(Math.max(...w.nodes.map((n) => n.col))).fill(STEP);
    w.edges.forEach((e) => {
      const from = w.nodes[e.from], to = w.nodes[e.to], last = e.rows.length - 2;
      e.rows.slice(0, -1).forEach((a, k) => {
        const left = k === 0 ? half(from) : NODE / 2, right = k === last ? half(to) : NODE / 2;
        const need = Math.abs(e.rows[k + 1] - a) * ROW + left + right + 2 * GAP + STUB;
        out[from.col + k] = Math.max(out[from.col + k], need);
      });
    });
    return out;
  }

  function geometry(w, target) {
    // A line can detour outside the outermost nodes to pass an occupied column.
    let top = 0, bottom = 0;
    function include(row) { top = Math.min(top, row); bottom = Math.max(bottom, row); }
    w.nodes.forEach((n) => include(n.row));
    w.edges.forEach((e) => e.rows.forEach(include));
    const lift = w.nodes.some((n) => n.across && n.row === top) ? CHIP : 0;
    const half = (n) => (n.id === target ? FRAME : NODE / 2);
    const at = [PAD + NODE / 2];
    gaps(w, half).forEach((g) => at.push(at[at.length - 1] + g));
    const x = (col) => at[col], y = (row) => PAD + lift + NODE / 2 + (row - top) * ROW;
    const ins = {}, outs = {};
    w.edges.forEach((e) => { ins[e.to] = (ins[e.to] || 0) + 1; outs[e.from] = (outs[e.from] || 0) + 1; });
    return { x, y, half, ins, outs, width: at[at.length - 1] + NODE / 2 + PAD, height: 2 * PAD + lift + NODE + (bottom - top) * ROW, top };
  }

  // The points of one line: level along its rows, a slant at each change of row, placed where it merges into the
  // node it reaches, where it forks from the node it leaves, or else in the middle of the gap between two columns.
  function linePoints(e, w, g) {
    const from = w.nodes[e.from], to = w.nodes[e.to], last = e.rows.length - 2;
    const start = [g.x(from.col) + g.half(from) + GAP, g.y(e.rows[0])], end = [g.x(to.col) - g.half(to) - GAP, g.y(e.rows[last + 1])];
    const pts = [start];
    e.rows.slice(0, -1).forEach((a, k) => {
      const b = e.rows[k + 1], d = Math.abs(b - a) * ROW;
      if (a === b) { return; }
      const fork = k === 0 && g.outs[e.from] > 1 && (k < last || g.ins[e.to] === 1);
      let at;
      if (fork) { at = start[0] + STUB; }
      else if (k === last) { at = end[0] - STUB - d; }
      else { at = (g.x(from.col + k) + g.x(from.col + k + 1) - d) / 2; }
      pts.push([at, g.y(a)], [at + d, g.y(b)]);
    });
    pts.push(end);
    return pts;
  }

  // The phase of a checkpoint, so that what is under way or awaits its proof reads apart from what has not started.
  function phaseOf(it) { return it && it.kind === "checkpoint" && it.phase ? it.phase : ""; }
  function node(n, target, ready) {
    const cls = "wg-node" + (n.id === target ? " is-target" : "") + (ready ? " is-ready" : ""), it = byId[n.id], phase = phaseOf(it);
    return h("a", { class: cls, href: hashFor({ id: n.id }), "data-peek": n.id, "data-id": n.id }, markFor(it), restriction(it, false),
      phase ? h("span", { class: "wg-pips" }, PMO.phasePips(phase)) : null);
  }

  // A small quiet mark just above a stop for each stop it waits for across a segment, leading to that stop.
  function chips(n, g) {
    return (n.across || []).map((id, i) => {
      const a = h("a", { class: "wg-chip", href: hashFor({ id }), "data-peek": id, "data-id": id }, markFor(byId[id]));
      a.style.left = (g.x(n.col) - CHIP_LEFT + i * CHIP_STEP) + "px";
      a.style.top = (g.y(n.row) - CHIP_RISE) + "px";
      return a;
    });
  }

  function graph(w, target, ready) {
    const g = geometry(w, target), S = PMO.svg;
    const lines = S("svg", { class: "wg-lines", width: g.width, height: g.height, viewBox: "0 0 " + g.width + " " + g.height, "aria-hidden": "true" });
    const cols = Math.max(...w.nodes.map((n) => n.col));
    (w.segments || []).forEach((s) => {
      const end = w.nodes.find((n) => n.id === s.end);
      if (end && end.col < cols) {
        const at = (g.x(end.col) + g.x(end.col + 1)) / 2;
        lines.appendChild(S("path", { class: "wg-cut", d: "M" + at + "," + (PAD / 2) + " V" + (g.height - PAD / 2) }));
      }
    });
    w.edges.forEach((e) => lines.appendChild(S("path", { class: "wg-line", d: rounded(linePoints(e, w, g)), "data-from": w.nodes[e.from].id, "data-to": w.nodes[e.to].id })));
    const nodes = w.nodes.map((n) => {
      const a = node(n, target, ready.has(n.id));
      a.style.left = g.x(n.col) + "px";
      a.style.top = g.y(n.row) + "px";
      return a;
    });
    const box = h("div", { class: "wg-graph", style: "width:" + g.width + "px;height:" + g.height + "px" }, lines, nodes, w.nodes.map((n) => chips(n, g)));
    // A graph wider than the pane scrolls, and fades at the edge it scrolls toward.
    const wide = () => box.classList.toggle("is-wide", box.scrollWidth - box.scrollLeft > box.clientWidth + 1);
    requestAnimationFrame(wide);
    box.addEventListener("scroll", wide);
    return box;
  }

  function markFor(it) { return it.kind === "checkpoint" ? PMO.cpSquare(it) : PMO.markOf(it); }
  function restriction(it, full) {
    const state = PMO.restrictionOf(it);
    if (!state) { return null; }
    const { label, status } = state;
    const mark = status ? PMO.statusIcon(status) : PMO.icon("issues", { title: label });
    return h("span", { class: "wg-restriction", title: label }, mark, full ? label : null);
  }
  // A release names what it ships in the tree of a loop, which walks back from it.
  function viaLabel(b) { return b.why === "shipped" ? h("span", { class: "wg-via", text: tk("link", "ships") }) : null; }
  // The stops a branch waits for that are drawn in full elsewhere, or that close a loop: their marks alone, on one quiet
  // line, each leading to its stop and naming it on hover.
  function againRow(bs) {
    return h("div", { class: "wg-row is-again" }, bs.map((b) => h("a", { class: "wg-ref", href: hashFor({ id: b.id }), "data-peek": b.id, "data-id": b.id },
      viaLabel(b), markFor(byId[b.id]), b.loop ? h("span", { class: "wg-again", text: "↺" }) : null)));
  }
  // What a stop waits for outside its segment, quiet after its name. The row is a link already, so each mark names its
  // stop on hover and lights it, and the mark above the stop in the graph leads to it.
  function after(ids) {
    return ids && ids.length ? h("span", { class: "wg-after" }, "←", ids.map((id) =>
      h("span", { class: "wg-ref", "data-peek": id, "data-id": id }, markFor(byId[id])))) : null;
  }
  function fullRow(b, it, ctx, cls) {
    const ready = ctx.ready.has(b.id);
    return h("a", { class: "wg-row" + (cls || "") + (ready ? " is-ready" : ""), href: hashFor({ id: b.id }), "data-peek": b.id, "data-id": b.id,
      title: ready ? t("waits.can_start", "Waits for nothing open: it can be acted on now") : null },
    viaLabel(b), markFor(it), h("span", { class: "wg-name" }, PMO.ticks(it.title)), restriction(it, true), phaseWord(it), after(ctx.outside[b.id]));
  }
  // At the end of a row, the phase of a checkpoint in pips and in a word.
  function phaseWord(it) {
    const phase = phaseOf(it);
    return phase ? h("span", { class: "wg-phase" }, PMO.phasePips(phase), h("span", { text: tk("phase", phase, phase) })) : null;
  }
  function branchRow(b, ctx) {
    const it = byId[b.id];
    if (!it) { return null; }
    const kids = (b.children || []).filter((k) => byId[k.id]);
    const again = kids.filter((k) => k.shared || k.loop), whole = kids.filter((k) => !k.shared && !k.loop);
    const below = [again.length ? h("li", {}, againRow(again)) : null, whole.map((k) => branchRow(k, ctx))];
    return h("li", {}, fullRow(b, it, ctx), kids.length ? h("ul", {}, below) : null);
  }
  // One block of the list: the stops of a segment as a small tree, tied off by the stop that ends it.
  function segmentBlock(s, ctx, target) {
    const tree = (s.tree || []).filter((b) => byId[b.id]);
    return h("div", { class: "wg-seg" + (tree.length ? "" : " is-bare") },
      tree.length ? h("ul", { class: "wg-tree" }, tree.map((b) => branchRow(b, ctx))) : null,
      fullRow({ id: s.end }, byId[s.end], ctx, " wg-end" + (s.end === target ? " is-target" : "")));
  }
  // The stops that can be acted on now, and what each waits for outside its own segment.
  function context(w, target) {
    const at = {}, outside = {}, ready = new Set();
    w.nodes.forEach((n) => { at[n.id] = n; });
    w.edges.forEach((e) => {
      const from = w.nodes[e.from], to = w.nodes[e.to];
      if (from.seg !== to.seg) { (outside[to.id] = outside[to.id] || []).push(from.id); }
    });
    w.nodes.forEach((n, i) => {
      outside[n.id] = (outside[n.id] || []).concat(n.across || []);
      const free = !w.edges.some((e) => e.to === i) && !(n.across || []).length;
      if (n.id !== target && free && byId[n.id] && !PMO.restrictionOf(byId[n.id])) { ready.add(n.id); }
    });
    return { ready, outside, at };
  }

  // Lights a node's lines and its rows in the tree while the pointer is on the node or on one of its rows.
  function light(block) {
    const set = (id, on) => block.querySelectorAll('[data-id="' + id + '"], [data-from="' + id + '"], [data-to="' + id + '"]')
      .forEach((e) => e.classList.toggle("is-hot", on));
    block.addEventListener("mouseover", (e) => { const a = e.target.closest("[data-id]"); if (a) { set(a.dataset.id, true); } });
    block.addEventListener("mouseout", (e) => { const a = e.target.closest("[data-id]"); if (a) { set(a.dataset.id, false); } });
  }

  function waitGraph(it) {
    const w = it.waits;
    if (!w) { return null; }
    const title = h("h2", { class: "b2-label", text: t("waits.title", "Open prerequisites") });
    let block;
    if (w.loop) {
      const none = { ready: new Set(), outside: {} };
      block = h("section", { class: "wait-graph" }, title,
        h("p", { class: "wg-loop", text: t("waits.loop", "Some of these wait for each other in a loop, so no order can be drawn; the tree shows where each loop closes.") }),
        h("ul", { class: "wg-tree" }, (w.tree || []).map((b) => branchRow(b, none))));
    } else {
      const ctx = context(w, it.id);
      block = h("section", { class: "wait-graph" }, title, graph(w, it.id, ctx.ready),
        h("div", { class: "wg-list" }, (w.segments || []).map((s) => segmentBlock(s, ctx, it.id))));
    }
    light(block);
    return block;
  }

  Object.assign(PMO, { waitGraph });
})();
