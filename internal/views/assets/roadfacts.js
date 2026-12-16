// The date and status of publication belong to the record. These rows
// describe the work and the checks on the current copy of the project.
(function () {
  "use strict";
  const { h, t, tp, tk, byId, ticks, hashFor, ring } = PMO;
  const SIZE = 16;

  // Planned steps reflect module order too. The graph and the sequence
  // rows share the restrictions that actually prevent a start.
  function restrictionOf(it) {
    if (PMO.isHeld(it)) { return { status: it.status, label: tk("status", it.status) }; }
    return PMO.blockers(it).length ? { label: t("road.blocked_now", "Blocked") } : null;
  }
  function startState(cp) {
    const restriction = restrictionOf(cp);
    if (restriction) { return [restriction.status ? PMO.statusIcon(restriction.status) : null, restriction.label]; }
    if (cp.waits) { return t("road.waiting", "Waiting"); }
    if (PMO.isActiveCP(cp)) { return cp.status === "claimed" ? tk("status", "claimed") : t("road.in_progress", "In progress"); }
    if (cp.status === "idea") { return t("road.needs_agreement", "Needs agreement"); }
    return t("road.can_start", "Can start");
  }

  function ratio(fact, name, done, total) {
    if (total) { fact(name, [ring(done, total, SIZE), t("road.fraction", "{done} of {total}", { done, total })]); }
  }
  function count(fact, name, items) {
    ratio(fact, name, items.filter((x) => x.done).length, items.length);
  }

  // Report failures and blockers first. Ordinary open work precedes
  // pending checks, then evidence and historical requirements.
  const reasons = {
    failed: t("delivery.failed", "Failed"),
    blocked: t("delivery.blocked", "Blocked by"),
    open: t("delivery.open", "Unfinished"),
    pending: t("delivery.pending", "Pending"),
    proof: t("delivery.proof", "Missing proof"),
    review: t("delivery.review", "Review evidence"),
    unknown: t("delivery.unknown", "Cannot verify"),
    later: t("delivery.later", "Added after acceptance"),
  };
  function gapMark(item, reason) {
    if (item.kind === "checkpoint") { return PMO.cpSquare(item); }
    if (reason === "failed") { return PMO.tasksetGateMark("missed"); }
    if (reason === "pending") { return PMO.tasksetGateMark(""); }
    return PMO.leadOf(item);
  }
  function gapLink(item, reason) {
    if (!item) { return t("delivery.missing", "Missing item"); }
    return h("a", { class: "delivery-link", href: hashFor({ id: item.id }), "data-peek": item.id },
      gapMark(item, reason),
      h("span", null, PMO.moduleWord(item), reason || PMO.hasRoadMark(item) ? null : PMO.kindWord(item), ticks(item.title)));
  }
  function gapHeading(reason, items) {
    const kind = items[0]?.kind;
    if (!kind) { return reasons[reason]; }
    const noun = groupNoun(kind, items.length);
    const words = { reason: reasons[reason], kind: noun };
    if (["proof", "later", "review"].includes(reason)) {
      return t("delivery.subject", "{reason} · {kind}", words);
    }
    return t("delivery.heading", "{reason} {kind}", words);
  }
  function groupNoun(kind, n) {
    if (kind === "eval") { return tp("delivery.evaluation", n, "evaluation", "evaluations"); }
    if (kind === "taskset") { return tp("delivery.checklist", n, "checklist", "checklists"); }
    return n === 1 ? tk("kind", kind) : tk("kind_many", kind, kind + "s");
  }
  function groupsOf(items, key) {
    const groups = new Map();
    for (const item of items) {
      const value = key(item);
      if (!groups.has(value)) { groups.set(value, []); }
      groups.get(value).push(item);
    }
    return groups;
  }
  // Keep a heading with the rows it describes. A long title gets the
  // whole line, and the order within a kind follows the project's tree.
  function gapGroups(gaps, heading) {
    const grouped = groupsOf(gaps, (g) => g.reason);
    return Object.keys(reasons).filter((key) => grouped.has(key)).flatMap((reason) => {
      const subjects = grouped.get(reason).map((g) => byId[g.id || g.on]);
      const groups = groupsOf(subjects, (item) => item?.kind);
      return Array.from(groups.values(), (items) => {
        const rows = items.toSorted((a, b) => a.pos - b.pos);
        const marked = reason === "open" && rows[0] && PMO.hasRoadMark(rows[0]);
        return h("div", { class: "delivery-group" },
          h(heading, { class: marked ? "visually-hidden" : null, text: gapHeading(reason, rows) }),
          h("ul", null, rows.map((item) => h("li", null, gapLink(item, reason)))));
      });
    });
  }
  // Deeper conditions belong to the affected item. Give its name once,
  // even when several requirements below it are still open.
  const expanded = new Set();
  function related(it, gaps) {
    if (!gaps.length) { return null; }
    const label = tp("delivery.further", gaps.length, "{n} gap in related work", "{n} gaps in related work");
    const owners = groupsOf(gaps, (g) => g.on);
    const details = h("details", { class: "delivery-more", open: expanded.has(it.id) ? "" : null },
      h("summary", null, PMO.icon("chevron"), label),
      Array.from(owners, ([id, group]) => h("div", { class: "delivery-source" },
        h("h3", null, gapLink(byId[id])),
        group.filter((g) => !g.id).map((g) => h("p", { text: reasons[g.reason] })),
        gapGroups(group.filter((g) => g.id), "h4"))));
    details.addEventListener("toggle", () => {
      if (!details.isConnected) { return; }
      if (details.open) { expanded.add(it.id); } else { expanded.delete(it.id); }
      PMO.legend(document.getElementById("app"));
    });
    return details;
  }
  // The fraction beside a milestone counts prerequisites only. Keep a
  // recorded failure visible even when that fraction is full.
  function missedChecks(it) {
    if (it.kind !== "milestone" || !PMO.isOpen(it)) { return []; }
    return PMO.outEdges(it, "must-pass").filter((ed) => (ed.result || ed.item.result) === "missed");
  }
  function missedMark(it) {
    return missedChecks(it).length ? PMO.tasksetGateMark("missed", t("gate.failed_check", "Failed required check")) : null;
  }
  function assessment(it) {
    const gaps = it.delivery ? it.delivery.gaps || [] :
      missedChecks(it).map(({ item }) => ({ on: it.id, id: item.id, reason: "failed" }));
    if (!gaps.length) { return null; }
    const direct = gaps.filter((g) => g.on === it.id), further = gaps.filter((g) => g.on !== it.id);
    return h("section", { class: "delivery-assessment", "aria-label": t("fact.assessment", "Current assessment") },
      gapGroups(direct, "h2"), related(it, further));
  }
  function releaseFacts(it, waits, fact) {
    const { contents, checks, ready } = it.delivery;
    const ships = new Set(PMO.out(it, "ships"));
    ratio(fact, t("fact.contents", "Contents verified"), contents.done, contents.of);
    count(fact, t("fact.other_waits", "Other prerequisites"), waits.filter((x) => !ships.has(x)));
    ratio(fact, t("fact.checks", "Checks passed"), checks.done, checks.of);
    if (ready) { fact(t("fact.assessment", "Current assessment"), t("delivery.clear", "No outstanding conditions")); }
  }
  function roadFacts(it, fact) {
    const { all, done } = PMO.awaited(it);
    if (it.delivery) { releaseFacts(it, all, fact); return; }
    ratio(fact, t("fact.direct_waits", "Direct prerequisites"), done, all.length);
    waveFacts(it, fact, all);
  }
  function waveFacts(it, fact, all = PMO.awaited(it).all) {
    if (!PMO.isProjectGate(it)) { return; }
    const wave = PMO.expandGateCps(it), phase = PMO.wavePhase(it);
    if (wave.length !== all.length || wave.some((x) => !all.includes(x))) {
      count(fact, t("fact.wave", "Wave checkpoints"), wave);
    }
    if (phase && (!it.delivery || phase !== "delivery")) {
      fact(t("fact.wave_phase", "Wave phase"), [PMO.phasePips(phase), tk("phase", phase, phase)]);
    }
  }
  Object.assign(PMO, { roadFacts, waveFacts, assessment, missedMark, restrictionOf, startState });
})();
