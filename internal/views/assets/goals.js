// The goals: what the project wants, the evals that check it, and the tasksets that the evals run on.
// An eval and a taskset are definitions that many checkpoints share. So the panel says what each asks for, and the road says whether it passed, at the checkpoint that asked.
(function () {
  "use strict";
  const { h, add, byId, kids, hashFor, ofKind, out, outEdges, into, isClosed, isAway, ticks, icon, place, t, tk } = PMO;
  // What is known of an eval. Colour says a result here as it says a stage elsewhere: green is proven, and red is stopped.
  const STATES = {
    missed: { mark: "s-halted", cls: "st-halted" }, "not measured": { mark: "s-idea", cls: "st-idea" },
    recorded: { mark: "recorded", cls: "st-agreed" }, met: { mark: "s-verified", cls: "st-verified" },
  };
  const ORDER = Object.keys(STATES);
  // How an eval is judged: by a person, by a rule that always holds, and then by a number.
  const EVAL_TYPES = ["verdict", "constraint", "benchmark", "comparison", "threshold", "measure"];

  function stateOf(e) { return e.result || (e.value ? "recorded" : "not measured"); }
  function evalMark(e) { const st = stateOf(e), s = STATES[st]; return icon(s.mark, { title: tk("eval", st, st), cls: s.cls }); }
  function tasksetGateMark(res, title) {
    const st = res || "not measured", s = STATES[st] || STATES["not measured"];
    return icon(s.mark, { title: title || tk("eval", st, st), cls: s.cls });
  }
  // What needs a look comes first: the missed ones, and then those that nobody has measured.
  function worstEdgesFirst(edges) {
    const rank = (ed) => ORDER.indexOf(savedResult(ed) || (ed.item.kind === "taskset" || showEvidence(ed) ? "not measured" : stateOf(ed.item)));
    return edges.toSorted((a, b) => rank(a) - rank(b) || a.item.pos - b.item.pos);
  }
  function evalsOf(o) { return (kids[o.id] || []).filter((k) => k.kind === "eval"); }
  function taskSetMark() { return icon("taskset", { title: tk("kind", "taskset", "taskset"), cls: "is-quiet" }); }
  function objectiveMark() { return icon("goals", { title: tk("kind", "objective", "objective"), cls: "is-quiet" }); }

  /* ---- standing tasksets matching an item's kind, module, and scope prefixes ---- */
  function scopeMatch(a, b) { return a === b || b.startsWith(a + "/") || a.startsWith(b + "/"); }
  function scopesOverlap(a, b) { return (a || []).some((sa) => (b || []).some((sb) => scopeMatch(sa, sb))); }
  function checkpointWorkMatches(ts, target) {
    if (target.kind !== "checkpoint" || (target.scopes && target.scopes.length)) {
      return false;
    }
    return out(target, "delivers").some(
      (w) => !isAway(w) && !w.never && scopesOverlap(ts.scopes, w.scopes),
    );
  }
  function standingApplies(ts, target) {
    if (ts.kind !== "taskset" || !(ts.on || []).includes(target.kind)) { return false; }
    if (ts.module && target.module !== ts.module) { return false; }
    if (!ts.scopes || !ts.scopes.length) { return true; }
    return scopesOverlap(ts.scopes, target.scopes) || checkpointWorkMatches(ts, target);
  }
  function standingTasksets(it) { return PMO.DATA.items.filter((ts) => standingApplies(ts, it)); }

  /* ---- an eval in a row: what it asks for stands under its title ---- */
  // grouped: the field that the group of the row says already. Where that is the type, its symbol gives way to an empty place, so that the titles still stand under the name of the group.
  function evalRow(e, grouped) {
    return h("a", { class: "row", href: hashFor({ id: e.id }), "data-id": e.id }, (grouped !== "type" && PMO.typeIcon(e.class)) || PMO.statusIcon(""),
      PMO.titled(h("span", { class: "row-title" }, ticks(e.title)), e.target ? PMO.sentence("span", "row-note", e.target) : null));
  }
  function wants(e) { const up = byId[e.parent]; return up && up.kind === "objective" ? [up] : []; }
  function groupNote(it) {
    if (it.kind !== "taskset" || !it.on || !it.on.length) { return it.summary ? PMO.sentence("span", "row-note", it.summary) : null; }
    const onText = t("goal.standing_on", "on {kinds}", { kinds: it.on.map((k) => tk("kind", k, k)).join(t("list.sep", ", ")) });
    return h("span", { class: "row-note" }, onText, it.summary ? [" · ", ticks(it.summary)] : null);
  }
  // A section is an objective with its evals, or a taskset with the evals that run on it.
  function section(it, mark, evals) {
    return place(h("section", { class: "tree" },
      h("div", { class: "row is-parent" }, mark(), PMO.titled(h("a", { class: "row-title", href: hashFor({ id: it.id }), "data-id": it.id }, ticks(it.title)), groupNote(it))),
      evals.map((e) => evalRow(e))), { mark: mark(), name: ticks(it.title), count: evals.length });
  }
  function rest(name, evals) {
    return evals.length ? place(h("section", { class: "tree" }, h("div", { class: "row is-parent is-quiet" }, PMO.statusIcon(""), PMO.titled(h("span", { class: "row-title", text: name }))), evals.map((e) => evalRow(e))),
      { mark: PMO.statusIcon(""), name: name, count: evals.length, done: true }) : null;
  }
  function objectives(evals) { return [ofKind("objective").map((o) => section(o, objectiveMark, evalsOf(o))), rest(t("goal.no_objective", "No objective"), evals.filter((e) => !wants(e).length))]; }
  function taskSets(evals) {
    const sets = ofKind("taskset");
    return [sets.length ? sets.map((s) => section(s, taskSetMark, out(s, "serves"))) : PMO.empty(t("empty.tasksets", "No taskset is kept yet. A taskset is the work that an eval is run on.")),
      rest(t("goal.no_taskset", "No taskset"), evals.filter((e) => !into(e, "serves").length))];
  }

  /* ---- what the evals are grouped by: a word that would stand on every row is said once, over the rows that share it ---- */
  const capital = (s) => s[0].toUpperCase() + s.slice(1);
  // of: the group of an eval. values: the groups in order, and after them any type that the page does not know.
  const GROUPS = {
    type: { one: t("field.type", "type"), many: t("field.types", "Types"), sym: "f-type", of: (e) => e.class || "", values: (evals) => Array.from(new Set(EVAL_TYPES.concat(evals.map((e) => e.class || "").toSorted((a, b) => !a - !b)))),
      mark: (c) => PMO.typeIcon(c) || PMO.statusIcon(""), name: (c) => (c ? capital(tk("type", c, c)) : t("goal.no_type", "No type")) },
    objective: { one: t("field.objective", "objective"), many: t("goal.objectives", "Objectives"), sym: "f-objective", of: (e) => wants(e).map((o) => o.id).join(), draw: objectives },
    none: { draw: (evals) => evals.map((e) => evalRow(e)) },
  };
  // A field by which every eval is the same groups nothing, and then the objectives do.
  function grouping(evals) {
    const offered = Object.keys(GROUPS).filter((f) => f !== "none" && (f === "objective" || new Set(evals.map(GROUPS[f].of)).size > 1)), usual = offered[0];
    return { offered, usual, now: offered.concat("none").includes(PMO.state.group) ? PMO.state.group : usual };
  }
  // A button for each field, and one more press on the lit one takes the groups away, as in the panels of work.
  function groupButtons({ offered, usual, now }) {
    return h("nav", { class: "bar" }, h("div", { class: "tools", role: "group", "aria-label": t("aria.group", "Group") }, offered.map((f) => {
      if (f === now) { return PMO.choice(GROUPS[f].sym, t("action.no_groups", "No groups"), { group: "none" }, true); }
      return PMO.choice(GROUPS[f].sym, t("action.group_by", "Group by {field}", { field: GROUPS[f].one }), { group: f === usual ? "" : f }, false);
    })));
  }
  function inGroups(evals, by) {
    const g = GROUPS[by];
    if (g.draw) { return g.draw(evals); }
    return g.values(evals).map((key) => ({ key, rows: evals.filter((e) => g.of(e) === key) })).filter(({ rows }) => rows.length)
      .map(({ key, rows }) => [place(PMO.head([g.mark(key), h("span", null, g.name(key))]), { mark: g.mark(key), name: g.name(key), count: rows.length }), rows.map((e) => evalRow(e, by))]);
  }
  function list(evals) {
    const by = grouping(evals);
    return [evals.length ? groupButtons(by) : null, inGroups(evals, by.now)];
  }

  function view() { return PMO.state.view === "tasksets" ? "tasksets" : ""; }
  function tab(name, of) { return h("a", { class: "tab-view", href: hashFor({ view: of, id: "" }), "aria-current": view() === of ? "true" : null }, PMO.steady(name)); }
  function goals(root) {
    const evals = ofKind("eval");
    if (!evals.length && !ofKind("objective", "taskset").length) { root.appendChild(PMO.empty(t("empty.goals", "No goal is kept yet. A goal is an objective, with the evals that say whether it is reached."))); return; }
    add(root, h("nav", { class: "tabs", "aria-label": t("aria.view", "View") }, tab(t("panel.goals", "Goals"), ""), tab(t("goal.tasksets", "Tasksets"), "tasksets")));
    add(root, view() ? taskSets(evals) : list(evals));
  }

  function obsBase(obs) {
    if (!obs.value) {
      return obs.result || "";
    }
    return obs.result ? obs.value + " (" + obs.result + ")" : obs.value;
  }
  function obsProofPart(obs) {
    return obs.proof ? t("goal.proof_obs", "[proof {proof}]", { proof: obs.proof }) : "";
  }
  function formatObs(obs, other) {
    if (!obs) {
      return "-";
    }
    const ref = other || {},
      base = obsBase(obs),
      parts = base ? [base] : [];
    if (obs.target && obs.target !== ref.target) {
      parts.push(t("goal.target_obs", "[target {target}]", { target: obs.target }));
    }
    const proofPart = obsProofPart(obs);
    if (proofPart) {
      parts.push(proofPart);
    }
    return parts.length ? parts.join(" ") : "-";
  }
  function showEvidence(ed) {
    return Boolean(ed && ed.accepted && (ed.accepted.changed || !ed.accepted.available));
  }
  function savedResult(ed) {
    if (!ed) {
      return "";
    }
    return showEvidence(ed) ? ed.accepted.result || "" : ed.result || "";
  }
  function unavailableText(context, res) {
    if (context === "open" || context === "saved") {
      if (!res) {
        return t("goal.evidence_unavailable", "acceptance evidence unavailable");
      }
      return res === "missed"
        ? t("goal.saved_missed_unavailable", "saved as missed, original value unavailable")
        : t("goal.saved_passed_unavailable", "saved as passed, original value unavailable");
    }
    if (context === "late-link") {
      if (res === "missed") {
        return t("goal.late_missed", "saved as missed, not required at acceptance");
      }
      if (res) {
        return t("goal.late_passed", "saved as passed, not required at acceptance");
      }
      return t("goal.late_unlinked", "not required at acceptance");
    }
    if (res === "missed") {
      return t("goal.missed_unavailable", "missed at acceptance, original value unavailable");
    }
    if (res) {
      return t("goal.passed_unavailable", "passed at acceptance, original value unavailable");
    }
    return t("goal.evidence_unavailable", "acceptance evidence unavailable");
  }
  function acceptedText(acc) {
    if (acc.context === "unconfirmed") {
      return t("goal.unconfirmed", "not confirmed for this checkpoint");
    }
    if (acc.available && acc.accepted) {
      return t("goal.accepted_obs", "accepted: {obs}", { obs: formatObs(acc.accepted, acc.now) });
    }
    return unavailableText(acc.context, acc.result || "");
  }
  function nowBadge(evalItem, acc) {
    const text = t("goal.now_obs", "now: {obs}", { obs: formatObs(acc.now, acc.accepted) });
    return h(
      "span",
      { class: "gate-now", title: text },
      acc.context === "unconfirmed" ? null : evalMark(evalItem),
      h("span", { class: "gate-now-text", text }),
    );
  }

  // A passed requirement keeps its value in the detail. Changed evidence and watched values stay visible.
  function requiredEvalNote(ed) {
    if (showEvidence(ed)) {
      return acceptedText(ed.accepted);
    }
    return (savedResult(ed) || ed.item.result) === "met" ? "" : ed.item.value;
  }
  function gateCue(ed) {
    if (showEvidence(ed)) {
      return nowBadge(ed.item, ed.accepted);
    }
    return ed.item.kind === "taskset" && ed.standing && !ed.result
      ? h("span", { class: "gate-cue", text: t("goal.standing_cue", "standing") })
      : null;
  }
  function gateLead(ed) {
    const res = savedResult(ed);
    if (ed.item.kind === "taskset" || res || showEvidence(ed)) {
      return tasksetGateMark(res);
    }
    return evalMark(ed.item);
  }
  /* ---- what a checkpoint says of the goals and required tasksets ---- */
  function goalBlocks(cp) {
    const must = outEdges(cp, "must-pass"), watches = outEdges(cp, "watches");
    const evalEdges = worstEdgesFirst(must.filter((ed) => ed.item.kind !== "taskset"));
    const tsEdges = must.filter((ed) => ed.item.kind === "taskset");
    if (!isClosed(cp.status)) {
      standingTasksets(cp).forEach((ts) => { if (!tsEdges.some((ed) => ed.item.id === ts.id)) { tsEdges.push({ item: ts, result: "", standing: true }); } });
    }
    const edgeRow = (ed) =>
      PMO.row(ed.item, { lead: gateLead(ed), note: ed.item.kind === "taskset" ? "" : ed.item.value, meta: gateCue(ed) });
    const evalEdgeRow = (ed) =>
      PMO.row(ed.item, {
        lead: gateLead(ed),
        note: requiredEvalNote(ed),
        meta: gateCue(ed),
        peek: ed.item.id,
        peekFrom: cp.id,
        peekRel: "must-pass",
      });
    const look = (one, many) => ({ cls: "head-block", box: "block", one, many });
    return [
      PMO.block(
        cp.id + ":must-pass",
        icon("goals"),
        evalEdges.map(evalEdgeRow),
        look(
          t("block.eval_must_pass", "eval must pass"),
          t("block.evals_must_pass", "evals must pass"),
        ),
      ),
      PMO.block(
        cp.id + ":tasksets",
        icon("taskset"),
        worstEdgesFirst(tsEdges).map(edgeRow),
        look(
          t("block.taskset_must_pass", "taskset must pass"),
          t("block.tasksets_must_pass", "tasksets must pass"),
        ),
      ),
      PMO.block(
        cp.id + ":watches",
        icon("goals"),
        worstEdgesFirst(watches).map(edgeRow),
        look(t("block.eval_watched", "eval watched"), t("block.evals_watched", "evals watched")),
      ),
    ];
  }

  Object.assign(PMO, {
    EVAL_TYPES,
    evalMark,
    tasksetGateMark,
    standingTasksets,
    objectiveMark,
    goalBlocks,
    evalState: stateOf,
    taskSetMark,
    formatObs,
    acceptedText,
    nowBadge,
    showEvidence,
    savedResult,
  });
  PMO.panels.goals = {
    render: goals,
    get contents() {
      return view() ? t("goal.tasksets", "Tasksets") : GROUPS[grouping(ofKind("eval")).now].many;
    },
  };
})();
