/* The open prerequisites of a selected checkpoint, milestone or release, as the owner chose them on 2026-12-14.
   On top, a graph from left to right: bare nodes, whose title shows on hover; only the waits that no other path of
   waits gives; a line changes row by a 45-degree slant with rounded bends; lines into a node curve level and meet on
   one short stub a gap before it, and lines out of a node leave along one stub a gap after it. Below, the tree of
   the walk from the stop, which keeps every wait. The engine lays both out (PrereqGraph); this only draws them. */
(function () {
  const { h, t, tk, byId, hashFor } = PMO;
  const NODE = 28, STEP = 124, ROW = 44, GAP = 7, STUB = 20, BEND = 11, PAD = 26, FRAME = 20;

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

  function geometry(w, target) {
    const top = Math.min(...w.nodes.map((n) => n.row)), bottom = Math.max(...w.nodes.map((n) => n.row));
    const cols = Math.max(...w.nodes.map((n) => n.col));
    const x = (col) => PAD + NODE / 2 + col * STEP, y = (row) => PAD + NODE / 2 + (row - top) * ROW;
    const half = (n) => (n.id === target ? FRAME : NODE / 2);
    const ins = {}, outs = {};
    w.edges.forEach((e) => { ins[e.to] = (ins[e.to] || 0) + 1; outs[e.from] = (outs[e.from] || 0) + 1; });
    return { x, y, half, ins, outs, width: 2 * PAD + NODE + cols * STEP, height: 2 * PAD + NODE + (bottom - top) * ROW, top };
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

  function node(n, target) {
    return h("a", { class: "wg-node" + (n.id === target ? " is-target" : ""), href: hashFor({ id: n.id }), "data-peek": n.id, "data-id": n.id }, markFor(byId[n.id]));
  }

  function graph(w, target) {
    const g = geometry(w, target), S = PMO.svg;
    const lines = S("svg", { class: "wg-lines", width: g.width, height: g.height, viewBox: "0 0 " + g.width + " " + g.height, "aria-hidden": "true" });
    const starts = w.nodes.filter((n) => n.col === 0);
    const first = Math.min(...starts.map((n) => n.row)), lastRow = Math.max(...starts.map((n) => n.row));
    lines.appendChild(S("rect", { class: "wg-start", x: g.x(0) - 22, y: g.y(first) - 24, width: 44, height: (lastRow - first) * ROW + 48, rx: 10 }));
    w.edges.forEach((e) => lines.appendChild(S("path", { class: "wg-line", d: rounded(linePoints(e, w, g)), "data-from": w.nodes[e.from].id, "data-to": w.nodes[e.to].id })));
    const nodes = w.nodes.map((n) => {
      const a = node(n, target);
      a.style.left = g.x(n.col) + "px";
      a.style.top = g.y(n.row) + "px";
      return a;
    });
    return h("div", { class: "wg-graph", style: "width:" + g.width + "px;height:" + g.height + "px" }, lines, nodes);
  }

  function markFor(it) { return it.kind === "checkpoint" ? PMO.cpSquare(it) : PMO.markOf(it); }
  function viaLabel(b) {
  const via = b.why === "shipped" ? "ships" : b.via;
  return via && via !== "waits-for" ? h("span", { class: "wg-via", text: tk("link", via) }) : null;
}
  // The stops a branch waits for that are drawn in full elsewhere, or that close a loop: their marks alone, on one quiet
  // line, each leading to its stop and naming it on hover.
  function againRow(bs) {
    return h("div", { class: "wg-row is-again" }, bs.map((b) => h("a", { class: "wg-ref", href: hashFor({ id: b.id }), "data-peek": b.id, "data-id": b.id },
      viaLabel(b), markFor(byId[b.id]), b.loop ? h("span", { class: "wg-again", text: "↺" }) : null)));
  }
  function fullRow(b, it, start) {
    return h("a", { class: "wg-row", href: hashFor({ id: b.id }), "data-peek": b.id, "data-id": b.id },
      viaLabel(b), markFor(it), h("span", { class: "wg-name" }, PMO.ticks(it.title)),
      start ? h("span", { class: "wg-go", title: t("waits.can_start", "Waits for nothing open: it can start") }) : null);
  }
  function branchRow(b, depth) {
    const it = byId[b.id];
    if (!it) { return null; }
    const kids = (b.children || []).filter((k) => byId[k.id]);
    const again = kids.filter((k) => k.shared || k.loop), whole = kids.filter((k) => !k.shared && !k.loop);
    const below = [again.length ? h("li", {}, againRow(again)) : null, whole.map((k) => branchRow(k, depth + 1))];
    return h("li", {}, fullRow(b, it, depth > 0 && kids.length === 0), kids.length ? h("ul", {}, below) : null);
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
    const block = h("section", { class: "wait-graph" },
      h("h2", { class: "b2-label", text: t("waits.title", "Open prerequisites") }),
      w.loop ? h("p", { class: "wg-loop", text: t("waits.loop", "Some of these wait for each other in a loop, so no order can be drawn; the tree shows where each loop closes.") }) : graph(w, it.id),
      h("ul", { class: "wg-tree" }, branchRow(w.tree, 0)));
    light(block);
    return block;
  }

  Object.assign(PMO, { waitGraph });
})();
