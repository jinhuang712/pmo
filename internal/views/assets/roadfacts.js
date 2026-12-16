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

  function link(id) {
    const it = byId[id];
    if (!it) { return t("delivery.missing", "Missing item"); }
    return h("a", { class: "ref", href: hashFor({ id }), "data-peek": id }, PMO.moduleWord(it), PMO.kindWord(it), ticks(it.title));
  }
  const reasons = {
    failed: t("delivery.failed", "Failed"),
    pending: t("delivery.pending", "Pending"),
    later: t("delivery.later", "Added after acceptance"),
    blocked: t("delivery.blocked", "Blocked by"),
    open: t("delivery.open", "Unfinished"),
    proof: t("delivery.proof", "Missing proof"),
    review: t("delivery.review", "Review evidence"),
    unknown: t("delivery.unknown", "Cannot verify"),
  };
  const expanded = new Map();
  function disclosure(it, group, summary, lines) {
    const key = it.id + "/" + group;
    const open = expanded.get(key) ?? !["open", "pending", "related"].includes(group);
    const details = h("details", { class: "delivery-more", open: open ? "" : null }, summary, lines);
    details.addEventListener("toggle", () => expanded.set(key, details.open));
    return details;
  }
  function gapLine(gap, release, grouped) {
    const showOwner = gap.on !== release.id && gap.id;
    return h("div", { class: "delivery-gap" },
      showOwner ? [link(gap.on), " · "] : null,
      grouped ? null : [h("span", { class: "gap-reason", text: reasons[gap.reason] }), " "], link(gap.id || gap.on));
  }
  function directGaps(it, gaps) {
    const groups = new Map();
    gaps.forEach((g) => {
      if (!groups.has(g.reason)) { groups.set(g.reason, []); }
      groups.get(g.reason).push(g);
    });
    return Array.from(groups, ([reason, group]) => {
      if (group.length === 1) { return gapLine(group[0], it); }
      const label = reason === "pending" ? t("delivery.pending_checks", "Pending checks") : reasons[reason];
      const summary = h("summary", null, label, " ", h("span", { class: "ties-count", text: group.length }));
      return disclosure(it, reason, summary, group.map((g) => gapLine(g, it, true)));
    });
  }
  function releaseFacts(it, waits, fact) {
    const { contents, checks, gaps = [], ready } = it.delivery;
    const ships = new Set(PMO.out(it, "ships"));
    ratio(fact, t("fact.contents", "Contents verified"), contents.done, contents.of);
    count(fact, t("fact.other_waits", "Other prerequisites"), waits.filter((x) => !ships.has(x)));
    ratio(fact, t("fact.checks", "Checks passed"), checks.done, checks.of);
    const direct = gaps.filter((g) => g.on === it.id), further = gaps.filter((g) => g.on !== it.id);
    const lines = directGaps(it, direct);
    if (further.length) {
      const label = tp("delivery.further", further.length, "{n} gap in related work", "{n} gaps in related work");
      lines.push(disclosure(it, "related", h("summary", { text: label }), further.map((g) => gapLine(g, it))));
    }
    fact(t("fact.assessment", "Current assessment"), ready ? t("delivery.clear", "No outstanding conditions") : h("div", { class: "delivery-gaps" }, lines));
  }
  function roadFacts(it, fact) {
    const { all, done } = PMO.awaited(it);
    if (it.delivery) { releaseFacts(it, all, fact); }
    else { ratio(fact, t("fact.direct_waits", "Direct prerequisites"), done, all.length); }
    if (!PMO.isProjectGate(it)) { return; }
    const wave = PMO.expandGateCps(it), phase = PMO.wavePhase(it);
    if (wave.length !== all.length || wave.some((x) => !all.includes(x))) {
      count(fact, t("fact.wave", "Wave checkpoints"), wave);
    }
    if (phase && (!it.delivery || phase !== "delivery")) {
      fact(t("fact.wave_phase", "Wave phase"), [PMO.phasePips(phase), tk("phase", phase, phase)]);
    }
  }
  Object.assign(PMO, { roadFacts, restrictionOf, startState });
})();
