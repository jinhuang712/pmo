// The date and status of publication belong to the record. These rows
// describe the work and the checks on the current copy of the project.
(function () {
  "use strict";
  const { t, tk, byId, portion } = PMO;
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

  // What is worth a word on a stop that is waited for: what keeps it from a start, or that it is free and nobody has begun.
  // Work under way shows in its phase, and a stop that waits for another stands after it.
  function startWord(it) {
    const restriction = restrictionOf(it);
    if (restriction) { return restriction.label; }
    return it.phase !== "planning" || it.waits || PMO.isActiveCP(it) ? "" : startState(it);
  }

  function ratio(fact, name, done, total) {
    if (total) { fact(name, [portion(done, total, SIZE), t("road.fraction", "{done} of {total}", { done, total })]); }
  }
  function count(fact, name, items) {
    ratio(fact, name, items.filter((x) => x.done).length, items.length);
  }

  // What the mark of a row cannot say of it: evidence to look at again, and what the history cannot settle.
  const WORDS = {
    review: () => t("delivery.review", "Review evidence"),
    unknown: () => t("delivery.unknown", "Cannot verify"),
  };
  // A finished item is where nobody looks for more, so there every reason has its word.
  const FINISHED = Object.assign({}, WORDS, {
    failed: () => t("delivery.failed", "Failed"),
    proof: () => t("delivery.proof", "Missing proof"),
    open: () => t("delivery.open", "Unfinished"),
    pending: () => t("delivery.open", "Unfinished"),
    blocked: () => t("road.blocked_now", "Blocked"),
  });
  // A check that came after the work was accepted asks nothing of it, so the page leaves it to the agent.
  function gapsOf(it) { return ((it.delivery && it.delivery.gaps) || []).filter((g) => g.reason !== "later"); }
  // What a release itself still has against one of its requirements.
  function gapOn(it, x) { return gapsOf(it).find((g) => g.on === it.id && g.id === x.id); }
  function gapWord(it, x) {
    const gap = gapOn(it, x);
    return gap && gap.reason in WORDS ? WORDS[gap.reason]() : "";
  }
  // What is finished and still has something against it, each item once with its words. What an open item lacks stands in
  // that item, which has a row of its own.
  function recheck(it) {
    const found = new Map();
    gapsOf(it).forEach((g) => {
      const item = byId[g.on === it.id ? g.id : g.on];
      if (!byId[g.on] || PMO.isOpen(byId[g.on]) || !item) { return; }
      found.set(item, (found.get(item) || new Set()).add(FINISHED[g.reason]()));
    });
    return Array.from(found, ([item, words]) => ({ item, word: Array.from(words).join(", ") }));
  }
  // Every requirement has a row below, so the facts say only what has none: that all is clear, or what the release itself lacks.
  function assessment(it) {
    if (it.delivery.ready) { return t("delivery.clear", "No outstanding conditions"); }
    return gapsOf(it).filter((g) => g.on === it.id && !byId[g.id]).map((g) => FINISHED[g.reason]()).join(", ");
  }
  function releaseFacts(it, waits, fact) {
    const { contents, checks } = it.delivery;
    const ships = new Set(PMO.out(it, "ships"));
    ratio(fact, t("fact.contents", "Contents verified"), contents.done, contents.of);
    count(fact, t("fact.other_waits", "Other prerequisites"), waits.filter((x) => !ships.has(x)));
    ratio(fact, t("fact.checks", "Checks passed"), checks.done, checks.of);
    const said = assessment(it);
    if (said) { fact(t("fact.assessment", "Current assessment"), said); }
  }
  function roadFacts(it, fact) {
    const { all, done } = PMO.awaited(it);
    if (it.delivery) { releaseFacts(it, all, fact); }
    // The strip of a checkpoint lists them, each with its state.
    else if (it.kind !== "checkpoint") { ratio(fact, t("fact.direct_waits", "Direct prerequisites"), done, all.length); }
    if (!PMO.isProjectGate(it)) { return; }
    const wave = PMO.expandGateCps(it), phase = PMO.wavePhase(it);
    if (wave.length !== all.length || wave.some((x) => !all.includes(x))) {
      count(fact, t("fact.wave", "Wave checkpoints"), wave);
    }
    if (phase && (!it.delivery || phase !== "delivery")) {
      fact(t("fact.wave_phase", "Wave phase"), [PMO.phasePips(phase), tk("phase", phase, phase)]);
    }
  }
  // The milestone's count reports prerequisites. Failed checks have their own mark.
  function missedMark(it) {
    const missed = it.kind === "milestone" && PMO.isOpen(it) && PMO.outEdges(it, "must-pass")
      .some((ed) => (ed.result || ed.item.result) === "missed");
    return missed ? PMO.tasksetGateMark("missed", t("gate.failed_check", "Failed required check")) : null;
  }
  Object.assign(PMO, { roadFacts, restrictionOf, startState, startWord, gapOn, gapWord, recheck, missedMark });
})();
