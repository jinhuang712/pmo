// The roadmap: checkpoints and milestones on one road, the phase each checkpoint is in, and the work it holds.
// The road starts with what is open, and every open checkpoint shows its work on the trunk without a press. What is reached follows, quieter and folded.
(function () {
  "use strict";
  // Cross-module project scope adds project waves, dependency lanes/steps, and inline waits.
  const { DATA, h, add, state, hashFor, isClosed, isOpen, isAway, out, into, openFirst, P, MODULES, levelTitle, t, tp, tk, byId } = PMO;
  const { row, parent, block, awayBlocks, icon, statusIcon, ring, empty, place } = PMO;
  const SMALL = 16, MAX_WAIT_CHIPS = 2, LANE_RING = 15, FOLDED_RING = 14, SEQUENCE = "sequence";
  const ORDINALS = ["first", "second", "third", "fourth", "fifth", "sixth", "seventh", "eighth", "ninth", "tenth"];
  const currentByModule = new Map();
  let cachedGates;

  /* ---- shared predicates & counts ---- */
  function isCheckpoint(it) { return it.kind === "checkpoint"; }
  function isGate(it) { return it.kind === "milestone" || it.kind === "release"; }
  // The engine adds only road stops not already named by a wait link.
  function linked(it) { return out(it, "waits-for").concat((it.by_shipment || []).map((id) => byId[id]).filter(Boolean)); }
  function waits(it) { return linked(it).concat((it.by_place || []).map((id) => byId[id]).filter(Boolean)).filter((x) => !isAway(x)); }
  function moduleHref(module) { return hashFor({ panel: "", module, id: "", view: "" }); }
  // A row says a count as the line does, "3/8": the numbers need no words, and an item in full says them in words.
  function fraction(done, total) { return done + "/" + total; }

  // What was dropped or archived is not owed, so it does not count.
  // The work of a checkpoint and how much of it is done, as the CLI counts them: an item that is never done, such as a decision, is a reference and no work.
  function progress(cp) { const fs = out(cp, "delivers").filter((f) => !isAway(f) && !f.never); return { fs, done: fs.filter((f) => f.done).length }; }
  function blockers(it) { return into(it, "blocks").filter((b) => b.holds); }
  function share(cp) {
    const { fs, done } = progress(cp);
    if (isClosed(cp.status)) { return 1; }
    return fs.length ? done / fs.length : 0;
  }

  /* ---- the phase of a checkpoint, which pmo reads from its work ---- */
  function phasePips(now) {
    const at = P.phases.indexOf(now), label = tk("phase", now, now);
    return h("span", { class: "phase", role: "img", title: label, "aria-label": label, "data-sym": now, "data-word": label }, P.phases.slice(0, -1).map((_, i) => h("span", { class: "pip" + (i > at ? "" : " is-on") })));
  }
  function phaseMark(cp) {
    const tags = into(cp, "ships").filter((rel) => rel.done);
    if (tags.length) { return tags.map((rel) => h("a", { class: "tag", href: hashFor({ id: rel.id }) }, icon("tag"), rel.title)); }
    return phasePips(cp.phase);
  }

  /* ---- cross-module waits, waves & upstream chips ---- */
  // The stops reached from a stop along what next gives, through each stop reached, once for each start; what is away
  // is left out unless asked for.
  function closure(next) {
    const live = new Map(), all = new Map();
    return (start, includeAway) => {
      const cache = includeAway ? all : live;
      if (cache.has(start)) { return cache.get(start); }
      const found = new Set(), stack = next(start);
      while (stack.length) {
        const n = stack.pop();
        if (n === start || found.has(n) || (!includeAway && isAway(n))) { continue; }
        found.add(n);
        stack.push(...next(n));
      }
      cache.set(start, found);
      return found;
    };
  }
  // A wave holds every stop its gate waits for. Which gates make the waves of the project, though, is read from their
  // links alone: a milestone of a module waits by its place only within its module.
  const waitClosure = closure(waits), linkClosure = closure(linked);
  function isProjectGate(it) {
    return isGate(it) && !isAway(it) && (!it.module || [...linkClosure(it, true)].some((other) => other.module !== it.module));
  }
  function projectGates() {
    if (cachedGates) { return cachedGates; }
    const candidates = new Set(DATA.items.filter(isProjectGate));
    // An edge within a cycle does not establish which gate rolls up the other.
    cachedGates = openFirst([...candidates].filter((g) =>
      ![...candidates].some((up) => up !== g && linkClosure(up).has(g) && !linkClosure(g).has(up))));
    return cachedGates;
  }
  function expandGateCps(g) {
    return [...waitClosure(g)].filter(isCheckpoint).toSorted((a, b) => a.pos - b.pos);
  }
  function wavePhase(g) {
    const cps = expandGateCps(g);
    if (!cps.length) { return ""; }
    const open = cps.filter(isOpen);
    if (!open.length) { return "delivery"; }
    if (open.every((cp) => cp.phase === "planning")) { return "planning"; }
    if (open.every((cp) => cp.phase === "testing" || cp.phase === "delivery")) { return "testing"; }
    return "implementation";
  }
  // The page of a project with modules reads the checkpoints of all its levels as one road, the project's own among
  // them: a project whose checkpoints are all its own keeps the road of the root.
  function isProjectRoad() {
    const live = DATA.items.filter((it) => isCheckpoint(it) && !isAway(it));
    return MODULES.length > 0 && !state.module && (live.some((it) => it.module) || !live.length);
  }
  // The levels on the road: the project itself when it has checkpoints of its own, under its name, then its modules.
  function roadLevels(cps) {
    return (cps.some((cp) => !cp.module) ? [{ id: "", title: DATA.project }] : []).concat(MODULES);
  }
  function upstreamOpenCps(start) {
    const found = new Set(), seen = new Set(), queue = waits(start);
    for (let i = 0; i < queue.length; i += 1) {
      const next = queue[i];
      if (!isOpen(next)) { continue; }
      if (isCheckpoint(next)) {
        if (isOpen(next)) { found.add(next); }
        continue;
      }
      if (isGate(next) && !seen.has(next)) {
        seen.add(next);
        queue.push(...waits(next));
      }
    }
    return [...found];
  }
  function highlightWaits(targets, active) {
    document.getElementById("mid").querySelectorAll("[data-id]").forEach((el) => {
      if (targets.includes(el.dataset.id) && (!active || el.getClientRects().length)) {
        el.classList.toggle("is-target-hit", active);
      }
    });
  }
  function waitChip(id, list, said) {
    const targets = list.map((it) => it.id), ids = targets.join(","), compact = list.length > 1;
    return h("a", { class: "wait-chip", href: hashFor({ id }), "data-peek": compact ? null : ids,
      "data-peek-list": compact ? ids : null, "data-wait-targets": ids,
      onmouseenter: () => highlightWaits(targets, true), onmouseleave: () => highlightWaits(targets, false) }, said);
  }
  // A checkpoint that waits for another shows an arrow and the square of that checkpoint. The name of a module is said only when it is another one.
  function waitFor(cp, it) { return ["← ", it.module === cp.module ? null : levelTitle(it.module) + " ", cpSquare(it)]; }
  // On its own road a checkpoint stands under the milestones that hold it back, so what those wait for needs no mark: the marks say what else it waits for.
  function besideGates(cp) {
    const given = new Set((cp.by_place || []).flatMap((id) => Array.from(waitClosure(byId[id]))));
    return upstreamOpenCps(cp).filter((it) => !given.has(it));
  }
  function waitChips(cp, onRoad) {
    if (!isOpen(cp)) { return null; }
    const upstream = (onRoad ? besideGates(cp) : upstreamOpenCps(cp)).filter((it) => it !== cp);
    if (!upstream.length) { return null; }
    const chips = upstream.length > MAX_WAIT_CHIPS
      ? waitChip(cp.id, upstream, t("road.waits_many", "← {n} waits", { n: upstream.length }))
      : upstream.map((it) => waitChip(it.id, [it], waitFor(cp, it)));
    return h("span", { class: "wait-chips" }, chips);
  }

  /* ---- single-module & standalone road ---- */
  function roadOf(module) { return DATA.items.filter((it) => (isCheckpoint(it) || it.kind === "milestone") && it.module === module && !isAway(it)); }
  function gateMark(m, cls) {
    if (isAway(m)) { return statusIcon(m.status); }
    const done = isClosed(m.status);
    return icon("gate", { title: done ? t("gate.cleared", "cleared") : t("gate.not_cleared", "not cleared yet"), cls: (done ? "st-verified" : "is-quiet") + (cls || "") });
  }
  function roadmapSaid(road, cps, here) {
    const reached = cps.filter((c) => isClosed(c.status)).length, gates = road.filter((it) => it.kind === "milestone");
    if (!cps.length) { return tp("road.milestones_cleared", gates.length, "{done} of {n} milestone is cleared.", "{done} of {n} milestones are cleared.", { done: gates.filter((m) => isClosed(m.status)).length }); }
    if (reached === cps.length) { return t("road.all_reached", "Every checkpoint is reached."); }
    const { fs, done } = progress(here), bl = blockers(here).length, idx = cps.indexOf(here);
    const ordinal = idx >= 0 && idx < ORDINALS.length ? t("road.ordinal." + (idx + 1), ORDINALS[idx]) : t("road.ordinal.next", "next");
    const where = tp("road.where", fs.length, "The {ordinal} is in {phase}, with {done} of its {n} item verified", "The {ordinal} is in {phase}, with {done} of its {n} items verified", { ordinal, phase: tk("phase", here.phase, here.phase), done });
    const blocked = bl ? tp("road.blocked", bl, ", and {n} open item blocks it", ", and {n} open items block it") : "";
    return t("road.summary", "{reached} of {total} checkpoints are reached. {where}{blocked}.", { reached, total: cps.length, where, blocked });
  }
  function node(cp, here) {
    const look = [isClosed(cp.status) && " is-past", cp === here && " is-aim"].find(Boolean) || "";
    return h("span", { class: "stop-node" }, h("span", { class: "twig-node" + look, text: cp.number }));
  }
  function count(cp) {
    const { fs, done } = progress(cp);
    return fs.length ? h("span", { class: "gate-count", title: t("summary.of_verified", "{done} of {total} verified", { done, total: fs.length }), text: fraction(done, fs.length) }) : null;
  }
  function stopClass(cp, here) {
    if (cp === here) { return "stop is-here"; }
    return isClosed(cp.status) ? "stop is-reached" : "stop";
  }
  // Every item that the checkpoint delivers stands on its trunk, as delivers one step names it, a decision among them,
  // though only what progress counts is its work.
  function blocks(cp) {
    const fs = out(cp, "delivers").filter((f) => !isAway(f)), gone = out(cp, "delivers").filter(isAway);
    const rows = (items) => items.map((it) => row(it, { kind: true })), look = (one, many, stops) => ({ cls: "head-block" + (stops ? " st-halted" : ""), box: true, one, many });
    const still = (s) => fs.filter((f) => f.status === s), moving = fs.filter((f) => f.status !== "on-hold" && f.status !== "halted");
    const rank = (f) => ["feature", "issue", "bug", "task"].indexOf(f.kind), work = moving.toSorted((a, b) => rank(a) - rank(b)), onTrunk = (items) => items.map((it) => row(it, { kind: true, cls: "on-trunk" }));
    return [
      block(cp.id + ":blockers", icon("issues"), rows(blockers(cp)), look(t("block.blocker", "blocker"), t("block.blockers", "blockers"), true)),
      block(cp.id + ":halted", statusIcon("halted"), rows(still("halted")), look(t("block.halted", "halted"), "", true)),
      block(cp.id + ":on-hold", statusIcon("on-hold"), rows(still("on-hold")), look(t("block.on_hold", "on hold"))),
      onTrunk(work.filter((it) => !isClosed(it.status))), PMO.checkRows(cp), onTrunk(work.filter((it) => isClosed(it.status))),
      awayBlocks(cp.id, gone, (it) => row(it, { kind: true }), { cls: "head-block", box: true })];
  }
  function isShut(cp) { return isClosed(cp.status) && ![cp].concat(out(cp, "delivers"), out(cp, "must-pass"), out(cp, "watches"), blockers(cp)).some((it) => it.id === state.id); }
  function stop(cp, here) {
    const shut = isShut(cp);
    const box = h(
      "section",
      { class: stopClass(cp, here) },
      node(cp, here),
      parent(cp, {
        note: cp.summary,
        meta: [waitChips(cp, true), count(cp), phaseMark(cp)],
        shut,
      }),
    );
    if (!PMO.isFolded(cp.id, shut)) {
      add(box, blocks(cp));
    }
    return box;
  }
  // An earlier milestone on the same road adds nothing to what a milestone counts: the checkpoints before it are counted one by one.
  function awaited(m) {
    const earlier = (x) => x.kind === "milestone" && (m.by_place || []).includes(x.id), all = waits(m).filter((x) => !earlier(x)).toSorted((a, b) => a.pos - b.pos);
    return { all, done: all.filter((x) => x.done).length };
  }
  // This is the panel of the checkpoints, and the square with the number is theirs alone, so no row repeats the word.
  function twig(it) {
    const cp = isCheckpoint(it), past = isClosed(it.status), aim = cp && !past && PMO.current(roadOf(it.module)) === it;
    const look = [past && " is-past", aim && " is-aim"].find(Boolean) || "";
    return h("a", { class: "twig" + (past ? " is-done" : ""), href: hashFor({ id: it.id }), "data-id": it.id },
      cp ? h("span", { class: "twig-node" + look, text: it.number }) : markOf(it),
      h("span", { class: "row-title" }, PMO.ticks(it.title)),
    );
  }
  function branchName(module, items) {
    const done = items.filter((x) => isClosed(x.status)).length;
    return h("a", { class: "branch-name", href: moduleHref(module) }, ring(done, items.length, SMALL, t("road.of_reached", "{done} of {total} reached", { done, total: items.length })), levelTitle(module), h("span", { class: "ties-count", text: fraction(done, items.length) }));
  }
  function branches(all, shut) {
    const parts = Array.from(new Set(all.map((x) => x.module))).map((m) => ({ m, items: all.filter((x) => x.module === m) }));
    // A project with no modules has one branch, and its name and its count would say the milestone again.
    const named = (p) => (MODULES.length ? branchName(p.m, p.items) : null);
    if (shut) { return MODULES.length ? h("div", { class: "branch-row" }, parts.map(named)) : null; }
    return parts.map((p) => h("div", { class: "branch" }, named(p), h("div", { class: "twigs" }, openFirst(p.items).map(twig))));
  }
  function gate(m, next) {
    const { all, done } = awaited(m), mark = h("span", { class: "stop-node" }, gateMark(m, " gate-mark"));
    // A checkpoint of this road has a row of its own, so opening it unfolds no milestone.
    const shut = m !== next && m.id !== state.id && !all.some((it) => it.id === state.id && it.module !== m.module);
    // The count stands under those of the checkpoints, so the place of their phase stays empty.
    const meta = all.length ? [h("span", { class: "gate-count", text: fraction(done, all.length) }), h("span", { class: "phase" })] : null;
    return h("section", { class: "stop" + (isClosed(m.status) ? " is-reached" : "") }, mark,
      parent(m, { note: m.summary, cls: "is-gate-row", meta, flat: !all.length, shut }),
      all.length ? branches(all, PMO.isFolded(m.id, shut)) : null);
  }
  function drawRoad(root, road, between) {
    const cps = road.filter(isCheckpoint), here = PMO.current(road), next = road.find((it) => it.kind === "milestone" && isOpen(it));
    const draw = (it) => place(it.kind === "milestone" ? gate(it, next) : stop(it, here), { mark: pointMark(it), name: PMO.ticks(it.title), done: !isOpen(it) });
    PMO.roadGraph(root, roadmapSaid(road, cps, here), road);
    root.appendChild(h("div", { class: "road" }, road.filter(isOpen).map(draw)));
    add(root, between);
    root.appendChild(h("div", { class: "road road-behind" }, road.filter((it) => !isOpen(it)).map(draw)));
  }

  /* ---- B+ cross-module project view ---- */
  function cpSquare(cp) {
    if (!currentByModule.has(cp.module)) { currentByModule.set(cp.module, PMO.current(roadOf(cp.module))); }
    const aim = isOpen(cp) && currentByModule.get(cp.module) === cp;
    const look = (isClosed(cp.status) && " is-past") || (aim && " is-aim") || "";
    return h("span", { class: "twig-node" + look, text: cp.number });
  }
  function cpRight(cp) {
    const { fs, done } = progress(cp);
    return h("span", { class: "cp-right" }, fs.length ? h("span", { class: "ratio-num", text: done + "/" + fs.length }) : null, phasePips(cp.phase));
  }
  function cpRow(cp, withModule) {
    return h(
      "div",
      { class: "cp-row" + (isClosed(cp.status) ? " is-done" : "") },
      h(
        "div",
        { class: "cp-main" },
        withModule
          ? h("a", {
              class: "cp-mod-lead",
              href: moduleHref(cp.module),
              text: levelTitle(cp.module),
            })
          : null,
        h(
          "a",
          { class: "cp-line", href: hashFor({ id: cp.id }), "data-id": cp.id },
          cpSquare(cp),
          h("span", { class: "cp-title" }, PMO.ticks(cp.title)),
        ),
        withModule && isOpen(cp) ? h("span", { class: "cp-start" }, PMO.startState(cp)) : null,
        waitChips(cp),
      ),
      isOpen(cp) ? cpRight(cp) : null,
    );
  }
  function lane(lead, cps, withModule) {
    return h("div", { class: "lane" }, lead, h("div", { class: "lane-cps" },
      cps.length ? cps.map((cp) => cpRow(cp, withModule)) : empty(t("road.no_checkpoints", "No checkpoints yet"))));
  }
  function moduleLane(m, cps) {
    const done = cps.filter((c) => isClosed(c.status)).length;
    return lane(h("div", { class: "lane-mod" },
      h("a", { class: "mod-drill-btn", href: moduleHref(m.id) },
        ring(done, cps.length, LANE_RING), h("span", { class: "lane-mod-name" }, PMO.ticks(m.title)), icon("chevron", { cls: "mod-drill-arrow" })),
      h("span", { class: "lane-mod-sub", text: fraction(done, cps.length) })), openFirst(cps), false);
  }
  // The plan keeps module order. A conflict in that order need not be a cycle of actual waits.
  function sequence(cps) {
    const open = cps.filter(isOpen), steps = [...new Set(open.map((cp) => cp.seq).filter(Boolean))].toSorted((a, b) => a - b);
    return { steps: steps.map((n) => ({ n, cps: open.filter((cp) => cp.seq === n).toSorted((a, b) => a.pos - b.pos) })),
      unresolved: open.filter((cp) => !cp.seq) };
  }
  function stepLane(title, sub, cps) {
    return cps.length ? lane(h("div", { class: "lane-mod" }, h("span", { class: "step-label", text: title }), sub ? h("span", { class: "step-sub", text: sub }) : null), cps, true) : null;
  }
  function sequenceLanes(cps) {
    const { steps, unresolved } = sequence(cps), done = cps.filter((c) => isClosed(c.status));
    return steps.map(({ n, cps: batch }) => stepLane(t("road.planned_step", "Planned step {n}", { n }), "", batch))
      .concat(stepLane(t("road.unresolved_order", "Unresolved order"), "", unresolved),
        stepLane(t("fact.verified", "Verified"), t("road.verified", "{n} verified", { n: done.length }), done));
  }
  function projectTabs() {
    const views = [["", t("road.by_module", "By module")], [SEQUENCE, t("road.by_sequence", "By sequence")]];
    return h("nav", { class: "tabs", "aria-label": t("aria.view", "View") }, views.map(([view, label]) =>
      h("a", { class: "tab-view", href: hashFor({ view }), "aria-current": (state.view === SEQUENCE ? SEQUENCE : "") === view ? "page" : null }, PMO.steady(label))));
  }
  function waveLanes(cps, allModules) {
    const rows = state.view === SEQUENCE ? sequenceLanes(cps) : roadLevels(cps).map((m) => {
      const local = cps.filter((cp) => cp.module === m.id);
      return local.length || allModules ? moduleLane(m, local) : null;
    });
    return h("div", { class: "wave-lanes" }, rows);
  }
  function foldedWave(cps) {
    return h("div", { class: "wave-folded-row" }, roadLevels(cps).map((m) => {
      const local = cps.filter((cp) => cp.module === m.id), done = local.filter((c) => isClosed(c.status)).length;
      return local.length ? h("a", { class: "branch-summary", href: moduleHref(m.id) },
        ring(done, local.length, FOLDED_RING), PMO.ticks(m.title), h("span", { class: "ties-count", text: done + "/" + local.length })) : null;
    }));
  }
  function waveProgress(g, done, total, arrow) {
    const phase = wavePhase(g);
    const attention = g.delivery && !g.delivery.ready && (done === total || g.delivery.checks.done < g.delivery.checks.of);
    return h("span", { class: "wave-right" },
      attention ? h("span", { class: "wave-attention", text: t("road.needs_attention", "Needs attention") }) : null,
      phase ? phasePips(phase) : null,
      total ? h("span", { class: "gate-count", text: fraction(done, total) }) : null,
      total ? h("span", { class: "wave-unit", text: t("road.wave_unit", "checkpoints") }) : null, arrow);
  }
  function waveSection(g, cps, first) {
    const done = cps.filter((c) => c.done).length, shut = g !== first && g.id !== state.id && !cps.some((cp) => cp.id === state.id);
    const folded = PMO.isFolded(g.id, shut), arrow = PMO.arrow(g.id, shut);
    const head = h("header", { class: "wave-head" },
      h("a", { class: "wave-title-btn", href: hashFor({ id: g.id }), "data-id": g.id }, markOf(g), h("span", { class: "wave-title" }, PMO.ticks(g.title))),
      h("span", { class: "wave-summary" }, PMO.ticks(g.summary)),
      waveProgress(g, done, cps.length, arrow));
    const sec = h("section", { class: "wave-sec" }, head, folded ? foldedWave(cps) : waveLanes(cps, false));
    return place(sec, { key: g.id, unfold: folded ? arrow : null, mark: markOf(g), name: PMO.ticks(g.title), count: cps.length ? fraction(done, cps.length) : "", done: isClosed(g.status) });
  }
  function otherModules(waves) {
    const represented = new Set(waves.flatMap(({ cps }) => cps.map((cp) => cp.module)));
    const others = MODULES.filter((m) => !represented.has(m.id));
    return others.length ? [PMO.head(t("road.other_modules", "Other modules"), "head-modules"),
      others.map((m) => moduleRow(m, standing(m), moduleHref(m.id)))] : null;
  }
  function renderProjectRoad(root) {
    const project = root.appendChild(h("div", { class: "proj-road" })), road = projectGates(), gone = awayRoadOf("");
    const away = gone.length ? awayBlocks("road:root", gone, (it) => row(it, { kind: true }), { cls: "head-block" }) : null;
    if (!road.length) {
      const cps = DATA.items.filter((it) => isCheckpoint(it) && !isAway(it));
      add(project, [cps.length ? projectTabs() : null, waveLanes(cps, true), away]);
      return;
    }
    const waves = road.map((g) => ({ gate: g, cps: expandGateCps(g) })), first = road.find(isOpen) || road[0];
    const counts = new Map(waves.map(({ gate: g, cps }) => [g, cps.length ? fraction(cps.filter((c) => c.done).length, cps.length) : ""]));
    PMO.line(project, t("road.project_stages", "Project stages"), { stops: road, counts });
    add(project, [MODULES.length || waves.some(({ cps }) => cps.length) ? projectTabs() : null,
      waves.map(({ gate: g, cps }) => waveSection(g, cps, first)), ownOutsideWaves(waves), otherModules(waves), away]);
  }
  // The project's own checkpoints that no wave holds stand after the waves, under the name of the project, so that none
  // of them leaves the page.
  function ownOutsideWaves(waves) {
    const held = new Set(waves.flatMap(({ cps }) => cps));
    const own = DATA.items.filter((it) => isCheckpoint(it) && !it.module && !isAway(it) && !held.has(it));
    return own.length ? h("section", { class: "wave-sec" }, h("header", { class: "wave-head" },
      h("span", { class: "wave-title", text: DATA.project })), waveLanes(own, false)) : null;
  }

  /* ---- panel entry, modules list & item symbols ---- */
  function awayRoadOf(module) {
    return PMO.openOnly() ? [] : DATA.items.filter((it) => (isCheckpoint(it) || it.kind === "milestone") && it.module === module && isAway(it));
  }
  function emptyRoad(root) {
    if (!MODULES.length || state.module) {
      root.appendChild(empty(state.module ? t("empty.checkpoints_module", "This module has no checkpoint yet.") : t("empty.checkpoints_project", "This project has no checkpoint yet.")));
    }
  }
  // The work of a module that checkpoints of other modules deliver stands under its open road, before what is reached, each item with the module and
  // the square of the checkpoint that delivers it, so a reader of the module's road sees all that comes to it.
  function fromOthers(it, module) { return into(it, "delivers").filter((cp) => isCheckpoint(cp) && cp.module !== module); }
  function incomingBlock(module) {
    // as the summary counts it: an item that is never done is a reference and no work, and what is done, a met eval among it, comes last
    const finished = (it) => Number(isClosed(it.status) || !!it.done);
    const items = DATA.items.filter((it) => it.module === module && !isAway(it) && !it.never && fromOthers(it, module).length).toSorted((a, b) => finished(a) - finished(b) || a.pos - b.pos);
    const by = (it) => fromOthers(it, module).map((cp) => h("span", { class: "wait-chip", "data-peek": cp.id }, "← " + levelTitle(cp.module) + " ", cpSquare(cp)));
    return block("road:incoming:" + module, icon("roadmap"), items.map((it) => row(it, { kind: true, meta: by(it) })),
      { one: t("road.incoming_one", "item from another module's checkpoint"), many: t("road.incoming_many", "items from other modules' checkpoints"), cls: "head-block road-incoming" });
  }
  function roadmap(root) {
    if (isProjectRoad()) { renderProjectRoad(root); return; }
    const road = roadOf(state.module), gone = awayRoadOf(state.module);
    const incoming = state.module ? incomingBlock(state.module) : null;
    if (road.length) { drawRoad(root, road, incoming); } else { add(root, incoming); }
    if (gone.length) { add(root, awayBlocks("road:" + (state.module || "root"), gone, (it) => row(it, { kind: true }))); }
    if (!road.length && !gone.length) { emptyRoad(root); }
  }
  const HELD = { features: ["feature", "story"], tasks: ["task"], issues: ["issue", "bug"], decisions: ["decision"], designs: ["design"], uiux: ["screen"], goals: ["objective", "eval", "taskset"], docs: ["doc", "page"] };
  function standing(m) {
    const road = roadOf(m.id), cps = road.filter(isCheckpoint), here = PMO.current(road), done = cps.filter((c) => isClosed(c.status)).length;
    return { mark: ring(done, cps.length || 1, SMALL, t("road.checkpoints_reached", "{done} of {total} checkpoints reached", { done, total: cps.length })), count: cps.length ? fraction(done, cps.length) : "",
      note: here && isOpen(here) ? [h("span", { class: "twig-node is-aim", text: here.number }), PMO.ticks(here.title)] : null };
  }
  function holding(m, kinds) {
    const all = DATA.items.filter((it) => it.module === m.id && kinds.indexOf(it.kind) >= 0 && !isAway(it)), done = all.filter((it) => isClosed(it.status)).length;
    return { mark: all.some((it) => it.status) ? ring(done, all.length, SMALL, t("road.of_done", "{done} of {total} done", { done, total: all.length })) : h("span", { class: "icon" }), count: all.length || "" };
  }
  function moduleRow(m, s, href) {
    return h("a", { class: "row module-row", href }, s.mark, PMO.titled(h("span", { class: "row-title" }, PMO.ticks(m.title)),
      s.note ? h("span", { class: "row-note module-at" }, s.note) : null), h("span", { class: "row-meta" }, s.count));
  }
  function moduleRows(root, panel) {
    if (!MODULES.length || state.module || !(panel === "roadmap" || HELD[panel]) || (panel === "roadmap" && isProjectRoad())) { return; }
    if (root.children.length === 1 && root.firstChild.classList.contains("empty")) { root.firstChild.remove(); }
    add(root, [PMO.head([h("span", { text: tp("modules.count", MODULES.length, "{n} module", "{n} modules") })], "head-modules"),
      MODULES.map((m) => moduleRow(m, panel === "roadmap" ? standing(m) : holding(m, HELD[panel]), hashFor({ module: m.id, id: "", view: "" })))]);
  }
  const MARKS = { checkpoint: (it) => ring(share(it), 1, SMALL, tk("phase", it.phase, it.phase)), milestone: (it) => gateMark(it), release: () => icon("tag"), eval: (it) => PMO.evalMark(it), objective: () => PMO.objectiveMark(), taskset: () => PMO.taskSetMark() };
  function markOf(it) { return MARKS[it.kind] ? MARKS[it.kind](it) : statusIcon(it.status); }
  // Where a checkpoint is named in a list, its square carries its number, so that the list, the line and the tree name one point the same way.
  function pointMark(it) { return isCheckpoint(it) ? cpSquare(it) : markOf(it); }
  function leadOf(it) { return it.status || MARKS[it.kind] ? pointMark(it) : PMO.kindIcon(it); }
  function before(m) { const road = roadOf(m.module); return road.slice(0, road.indexOf(m)).filter(isCheckpoint); }
  function roadContents() {
    if (isProjectRoad() && projectGates().some((it) => it.kind === "release")) { return t("contents.releases", "Releases"); }
    return roadOf(state.module).some(isCheckpoint) ? t("contents.checkpoints", "Checkpoints") : t("contents.milestones", "Milestones");
  }

  Object.assign(PMO, { progress, share, waitsOf: waits, blockers, markOf, pointMark, leadOf, before, awaited, moduleRows, projectGates, expandGateCps, wavePhase, isProjectGate, isGate, isProjectRoad, phasePips, cpSquare, moduleHref });
  PMO.panels.roadmap = { render: roadmap, contents: roadContents };
})();
