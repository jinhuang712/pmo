// Where each open stop of a road stands in the drawing that opens the roadmap, read from what waits for what. Stops that can go side by side share a column,
// each on a row of its own, and where one stop waits for all of them they come together again. A milestone is such a stop, so every one stands on the middle row.
// This file knows no pixel: a column and a row are counted, and roadgraph.js gives them their size and draws them.
(function () {
  "use strict";
  // Beyond MOST_SORTED rows a tangle keeps the order it is found in, since every order is tried. A line across another costs as much as CROSSING rows.
  const MOST_SORTED = 6, CROSSING = 3, HALF = 0.5;
  // More than MOST_BESIDE rows would push the list off the screen, so single stops side by side then stand close together in one pack, CLOSE of a row apart and
  // PACK_SHAPE times as wide as it is high, and the road leads into the pack and out of it as if it were one stop.
  const MOST_BESIDE = 5, CLOSE = 0.75, PACK_SHAPE = 2;

  function sum(list) { return list.reduce((a, b) => a + b, 0); }
  function most(list, from) { return list.reduce((a, b) => Math.max(a, b), from || 0); }

  /* ---- what comes before what ---- */
  // The stops of the road that each one waits for, through any number of others. In a loop none comes before another, so they stand side by side, and the drawing says so.
  function orderOf(stops, waits) {
    const before = new Map(), loop = new Set();
    stops.forEach((s) => {
      const found = new Set(), rest = [s];
      while (rest.length) { waits(rest.pop()).forEach((w) => { if (!found.has(w)) { found.add(w); rest.push(w); } }); }
      before.set(s, found);
    });
    const order = new Map(stops.map((s) => [s, new Set(stops.filter((o) => o !== s && before.get(s).has(o) && !before.get(o).has(s)))]));
    stops.forEach((s) => { if (before.get(s).has(s)) { loop.add(s); } });
    return { order, loop };
  }
  // The parts of a set of stops that have no wait between them.
  function apart(stops, order) {
    const left = new Set(stops), parts = [];
    while (left.size) {
      const [first] = left, part = [first];
      left.delete(first);
      for (let i = 0; i < part.length; i += 1) {
        left.forEach((s) => { if (order.get(s).has(part[i]) || order.get(part[i]).has(s)) { left.delete(s); part.push(s); } });
      }
      parts.push(stops.filter((s) => part.includes(s)));
    }
    return parts;
  }
  // The parts that come one after another, each stop of one waiting for every stop of the one before.
  function inTurn(stops, order) {
    const within = (s) => stops.filter((o) => order.get(s).has(o)).length;
    const line = stops.map((s) => ({ s, n: within(s) })).toSorted((a, b) => a.n - b.n).map((x) => x.s);
    // The stops at the head of the line that a stop waits for without a gap.
    const lead = line.map((s) => { const i = line.findIndex((o) => !order.get(s).has(o)); return i < 0 ? line.length : i; });
    const parts = [];
    let least = line.length, end = line.length;
    for (let k = line.length - 1; k >= 0; k -= 1) {
      least = Math.min(least, lead[k]);
      if (least >= k) { parts.unshift(stops.filter((s) => line.slice(k, end).includes(s))); end = k; }
    }
    return parts;
  }

  /* ---- a tangle: stops that are neither side by side nor one after another ---- */
  function orders(list) {
    if (list.length < 2) { return [list]; }
    return list.flatMap((x, i) => orders(list.toSpliced(i, 1)).map((rest) => [x].concat(rest)));
  }
  function crosses(a, b) { return a.from !== b.from && a.to !== b.to && a.from.col < b.to.col && b.from.col < a.to.col && (a.from.row - b.from.row) * (a.to.row - b.to.row) < 0; }
  function tidyRows(all, lines, rows) {
    if (rows > MOST_SORTED) { return; }
    const own = new Map(all.map((p) => [p, p.row]));
    const settle = (at) => all.forEach((p) => { p.row = at.indexOf(own.get(p)); });
    const cost = () => sum(lines.map((l) => Math.abs(l.from.row - l.to.row))) + CROSSING * sum(lines.map((l, i) => lines.slice(i + 1).filter((o) => crosses(l, o)).length));
    let best = null, least = Infinity;
    orders(Array.from({ length: rows }, (_, i) => i)).forEach((at) => { settle(at); const c = cost(); if (c < least) { best = at; least = c; } });
    settle(best);
  }
  // The row a line runs on between its two ends: that of one end while no other stop stands in the way, or else between two rows, where no stop stands.
  function routeOf(line, all, taken) {
    const { from, to } = line, free = (row) => !all.some((p) => p.row === row && p.col > from.col && p.col < to.col);
    if (from.row === to.row) { return; }
    const ways = line.parts ? [[to.row, false], [from.row, true]] : [[from.row, true], [to.row, false]], way = ways.find(([row]) => free(row));
    if (way) { line.late = way[1]; return; }
    const far = (row) => Math.abs(row - from.row) + Math.abs(row - to.row);
    const gaps = Array.from({ length: most(all.map((p) => p.row)) + 2 }, (_, i) => i - HALF).toSorted((a, b) => far(a) - far(b));
    const open = (row) => !taken.some((o) => o.row === row && o.from !== from && o.to !== to && o.from.col < to.col && from.col < o.to.col);
    line.row = gaps.find(open) ?? gaps[0];
    taken.push(line);
  }
  function tangle(stops, order) {
    const at = new Map(), lines = [], taken = [], ends = [];
    stops.toSorted((a, b) => order.get(a).size - order.get(b).size).forEach((s) => {
      const all = stops.filter((o) => order.get(s).has(o)), next = all.filter((o) => !all.some((p) => order.get(p).has(o)));
      const p = { stop: s, col: most(all.map((o) => at.get(o).col + 1)), row: -1 }, from = next.map((o) => at.get(o)), straight = from.find((o) => ends[o.row] === o);
      p.row = straight ? straight.row : ends.length;
      ends[p.row] = p;
      at.set(s, p);
      from.forEach((o) => lines.push({ from: o, to: p }));
    });
    const all = Array.from(at.values());
    tidyRows(all, lines, ends.length);
    lines.forEach((l) => { l.parts = lines.some((o) => o !== l && o.from === l.from); });
    lines.forEach((l) => routeOf(l, all, taken));
    return { tangle: all, lines, rows: ends.length };
  }

  /* ---- the shape of a road ---- */
  function beside(parts, order) {
    const single = parts.filter((part) => part.length === 1).map(([s]) => s);
    if (parts.length <= MOST_BESIDE || single.length < 2) { return { side: parts.map((part) => shapeOf(part, order)) }; }
    // The pack stands where the first of its stops does among the rest.
    const pack = { pack: single, across: Math.ceil(Math.sqrt(single.length * PACK_SHAPE)) };
    const side = parts.filter((part) => part.length > 1 || part[0] === single[0]).map((part) => (part.length > 1 ? shapeOf(part, order) : pack));
    return side.length > 1 ? { side } : pack;
  }
  function shapeOf(stops, order) {
    if (stops.length === 1) { return { stop: stops[0] }; }
    const side = apart(stops, order);
    if (side.length > 1) { return beside(side, order); }
    const turn = inTurn(stops, order);
    return turn.length > 1 ? { turn: turn.map((part) => shapeOf(part, order)) } : tangle(stops, order);
  }
  // How far a shape reaches above and below its middle row, and where the rows of what stands side by side lie from there.
  function reach(shape) {
    if (shape.side) {
      const each = shape.side.map(reach), at = [0];
      each.slice(1).forEach((r, i) => at.push(at[i] + each[i].down + 1 + r.up));
      const middle = at.at(-1) / 2;
      return { up: middle + each[0].up, down: middle + each.at(-1).down, at: at.map((y) => y - middle) };
    }
    if (shape.turn) { const each = shape.turn.map(reach); return { up: most(each.map((r) => r.up)), down: most(each.map((r) => r.down)) }; }
    if (shape.tangle) {
      const middle = (shape.rows - 1) / 2, run = shape.lines.map((l) => l.row ?? 0);
      return { up: middle + Math.max(0, -Math.min(...run)), down: middle + Math.max(0, Math.max(...run) - shape.rows + 1), middle };
    }
    const half = shape.pack ? (Math.ceil(shape.pack.length / shape.across) - 1) * CLOSE * HALF : 0;
    return { up: half, down: half };
  }

  /* ---- the points of the drawing and the lines between them ---- */
  // A plan holds the stops, the packs, the points where lines end and start, the links between those, and the steps: the rows that a line climbs on its way into
  // a column. Lines that part do it at their start, and lines that meet do it at their end: late says that a line changes its row at its end.
  function pointIn(plan, p) { plan.points.push(p); return p; }
  function link(plan, from, to, late) { plan.links.push({ from, to, late: !!late }); }
  // wide: how far a pack reaches to the right of its column, in rows.
  function ports(plan, col, row, wide) { return { ins: [pointIn(plan, { row, col, side: "in" })], outs: [pointIn(plan, { row, col, wide, side: "out" })], end: col + 1 }; }
  function stand(plan, stop, col, row) { plan.stops.push({ stop, col, row, aside: 0 }); return ports(plan, col, row, 0); }
  function join(plan, outs, ins, row) {
    if (outs.length > 1 && ins.length > 1) {
      const all = pointIn(plan, { row, joint: "start" });
      outs.forEach((o) => link(plan, o, all, true));
      ins.forEach((i) => link(plan, all, i));
    } else { outs.forEach((o) => ins.forEach((i) => link(plan, o, i, outs.length > 1))); }
  }
  // What stands side by side inside a part that itself stands beside others gathers first on the row of that part.
  function gather(plan, ends, row, joint) {
    if (ends.length < 2) { return ends; }
    const one = pointIn(plan, { row, joint });
    ends.forEach((e) => (joint === "end" ? link(plan, e, one, true) : link(plan, one, e)));
    return [one];
  }
  const PUT = {
    stop: (plan, s, col, row) => stand(plan, s.stop, col, row),
    pack(plan, s, col, row) {
      const { up } = reach(s), wide = (s.across - 1) * CLOSE;
      plan.packs.push({ col, row, wide, up });
      s.pack.forEach((stop, i) => plan.stops.push({ stop, col, row: row - up + Math.floor(i / s.across) * CLOSE, aside: (i % s.across) * CLOSE, packed: true }));
      return ports(plan, col, row, wide);
    },
    turn(plan, s, col, row) {
      const parts = [];
      let end = col;
      s.turn.forEach((part) => {
        const p = put(plan, part, end, row);
        if (parts.length) { join(plan, parts.at(-1).outs, p.ins, row); }
        parts.push(p);
        ({ end } = p);
      });
      return { ins: parts[0].ins, outs: parts.at(-1).outs, end };
    },
    side(plan, s, col, row) {
      const { at } = reach(s), parts = s.side.map((part, i) => put(plan, part, col, row + at[i]));
      const all = (name, joint) => parts.flatMap((p, i) => gather(plan, p[name], row + at[i], joint));
      return { ins: all("ins", "start"), outs: all("outs", "end"), end: most(parts.map((p) => p.end)) };
    },
    tangle(plan, s, col, row) {
      const { middle } = reach(s), y = (r) => row + r - middle, at = new Map(s.tangle.map((p) => [p, stand(plan, p.stop, col + p.col, y(p.row))]));
      s.lines.forEach((l) => {
        const [out] = at.get(l.from).outs, [into] = at.get(l.to).ins, run = l.row ?? l.to.row;
        plan.steps.push({ col: col + (l.late ? l.to.col : l.from.col + 1), rows: Math.abs(run - l.from.row) }, { col: col + l.to.col, rows: Math.abs(l.to.row - run) });
        if (l.row === undefined) { link(plan, out, into, l.late); return; }
        const turn = pointIn(plan, { row: y(l.row), joint: "start" });
        link(plan, out, turn);
        link(plan, turn, into, true);
      });
      const alone = (end, name) => s.tangle.filter((p) => !s.lines.some((l) => l[end] === p)).flatMap((p) => at.get(p)[name]);
      return { ins: alone("to", "ins"), outs: alone("from", "outs"), end: col + most(s.tangle.map((p) => p.col)) + 1 };
    },
  };
  function put(plan, s, col, row) { return PUT[Object.keys(PUT).find((k) => s[k])](plan, s, col, row); }
  function build(shape) {
    const plan = { points: [], links: [], stops: [], steps: [], packs: [] };
    plan.cols = put(plan, shape, 0, 0).end;
    return plan;
  }
  // At the start of the road no line leads to a joint, and at its end none leaves one, so both go, and what they joined starts or ends by itself.
  function trim(plan) {
    let gone = [];
    do {
      const { points, links } = plan;
      gone = points.filter((p) => p.joint && (!links.some((l) => l.to === p) || !links.some((l) => l.from === p)));
      plan.points = points.filter((p) => !gone.includes(p));
      plan.links = links.filter((l) => !gone.includes(l.from) && !gone.includes(l.to));
    } while (gone.length);
    const meets = (a, b) => a !== b && (a.from === b.from || a.to === b.to);
    plan.links.forEach((l) => { l.shared = plan.links.some((o) => meets(l, o)); });
    return plan;
  }

  // The open stops of a road in its order, and for a stop the open stops it waits for.
  function roadPlan(stops, waits) {
    const { order, loop } = orderOf(stops, waits), shape = shapeOf(stops, order), { up, down } = reach(shape);
    return Object.assign(trim(build(shape)), { up, down, loop });
  }

  PMO.roadPlan = roadPlan;
})();
