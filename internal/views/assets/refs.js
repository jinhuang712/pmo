// What an item is tied to: one block that names each relation and lists its items, and a card that shows an item before it is opened.
(function () {
  "use strict";
  const { h, add, byId, kids, hashFor, out, into, outEdges, inEdges, openFirst, ticks, icon, isOpen, isClosed, isAway, P, t, tk } = PMO;
  const KIND_ICONS = { feature: "features", story: "story", task: "tasks", issue: "issues", bug: "bug", checkpoint: "roadmap", milestone: "gate", release: "tag", decision: "decisions", design: "designs", screen: "uiux", objective: "goals", eval: "eval", taskset: "taskset" };
  const REF = /\[\[([\p{Ll}\p{Lo}0-9]+(?:-[\p{Ll}\p{Lo}0-9]+)*)\]\]/gu, AROUND = 70;

  function kindIcon(it) { return icon(KIND_ICONS[it.kind] || "docs", { title: tk("kind", it.kind, it.kind), cls: "is-quiet" }); }

  function inPlan(it) { return it.kind in KIND_ICONS; }

  /* ---- mentions: an item named in the text of another ---- */
  function mentions(it) { return Array.from(it.body.matchAll(REF), (m) => byId[m[1]]).filter((x, i, all) => x && all.indexOf(x) === i); }
  function mentionedBy(it) { return PMO.DATA.items.filter((o) => o !== it && o.body.indexOf("[[" + it.id + "]]") >= 0); }
  // A piece of a body as plain words: an ID becomes the name it stands for, and the marks of Markdown go.
  function plain(cut) {
    return cut.replace(REF, (_, id) => (byId[id] ? byId[id].title : id)).replace(/\[\[[^\]]*$|^[^[]*\]\]/, "").replace(/!?\[([^\]]*)\]\([^)]*\)?/g, "$1").replace(/[`*|#>]|-{3,}|^\s*- | - (?=[A-Z])/g, " ").replace(/\s+/g, " ").trim();
  }
  // The words around the mention.
  function said(from, it) {
    const at = from.body.indexOf("[[" + it.id + "]]"), start = from.body.lastIndexOf(" ", Math.max(0, at - AROUND)) + 1;
    const cut = from.body.slice(start, from.body.lastIndexOf(" ", at + AROUND));
    return (start ? "…" : "") + plain(cut) + "…";
  }

  /* ---- the block ---- */
  function tieLead(it, edgeResult, linkName, hideLiveEval) {
    if (
      (linkName === "must-pass" || linkName === "must-pass-for") &&
      (it.kind === "taskset" || (it.kind === "eval" && (edgeResult || hideLiveEval))) &&
      PMO.tasksetGateMark
    ) {
      return PMO.tasksetGateMark(edgeResult);
    }
    return PMO.leadOf(it);
  }
  function edgeMap(edges) {
    return new Map(edges.map((e) => [e.item.id, e]));
  }
  // A trigger is a word a person chose, so it is shown. A step is a sort key: the order of the list already says it.
  function edgeBadges(e) {
    return e && e.trigger ? [h("span", { class: "edge-trigger", text: e.trigger, title: t("edge.trigger", "Trigger: {value}", { value: e.trigger }) })] : [];
  }
  // What replaced an item and the guidance current now, in the words of the CLI.
  function replacedTitle(rp) {
    const names = (ids) => ids.map((id) => (byId[id] ? byId[id].title : id)).join(" and "),
      by = names(rp.by), now = names(rp.current);
    if (!rp.current.length) { return t("tie.replaced_loop", "replaced by {items}, in a loop that leaves no current guidance", { items: by }); }
    const base = now === by ? t("tie.replaced", "replaced by {items}", { items: by }) : t("tie.replaced_now", "replaced by {items}, now {current}", { items: by, current: now });
    const fork = rp.current.length > 1 ? t("tie.replaced_fork", ", which all stand until one replaces the others") : "";
    return base + fork + (rp.loop ? t("tie.replaced_loops", ", and a chain of it loops") : "");
  }
  function refEvidence(it, r, e) {
    if (!PMO.showEvidence || !PMO.showEvidence(e)) {
      return null;
    }
    // A checkpoint and its release were often accepted on one run, and its words are long, so the second says only that.
    const told = r.told || (r.told = new Set()), words = PMO.acceptedText(e.accepted), again = e.accepted.available && told.has(words);
    told.add(words);
    // The facts of an opened eval say what it comes to now, once for every checkpoint.
    return h(
      "span",
      { class: "tie-evidence" },
      h("span", { class: "tie-accepted", text: again ? t("goal.accepted_again", "accepted on the result above") : words }),
      r.name === "must-pass" ? PMO.nowBadge(it, e.accepted) : null,
    );
  }
  function refRowAttrs(it, r, owner) {
    const rp = it.replaced, done = (!isOpen(it) && it.status) || Boolean(rp);
    const gateLink = r.name === "must-pass" || r.name === "must-pass-for";
    return {
      class: "tie" + (done ? " is-done" : ""),
      href: hashFor({ id: it.id }),
      "data-peek": it.id,
      "data-peek-from": gateLink ? owner.id : null,
      "data-peek-rel": gateLink ? r.name : null,
      title: rp ? replacedTitle(rp) : null,
    };
  }
  // The square with the number says checkpoint and the brackets say milestone, so a list of nothing else leaves the word out, and so does one that is named for its kind.
  const POINTS = new Set(["checkpoint", "milestone"]), WORK = new Set(["delivers", "ships"]);
  // A group whose rows are all of one kind is named for it beside its count, so that the word stands once and not on every row.
  function sharedKind(r) {
    const { kind } = r.items[0], name = tk("kind", kind, kind);
    return !r.named && r.items.length > 1 && !POINTS.has(kind) && r.items.every((x) => PMO.kindName(x) === name) ? kind : "";
  }
  function refWord(it, r) { return r.named || sharedKind(r) || r.items.every((x) => POINTS.has(x.kind)) ? null : PMO.kindWord(it); }
  function refRow(it, r, owner) {
    const e = r.edges && r.edges.get(it.id),
      quote = r.quote && r.quote(it);
    const hideLive = Boolean(PMO.showEvidence && PMO.showEvidence(e));
    const leadRes = PMO.savedResult ? PMO.savedResult(e) : e && e.result;
    return h(
      "a",
      refRowAttrs(it, r, owner),
      tieLead(it, leadRes, r.name, hideLive),
      r.soonest ? h("span", { class: "slot" }, WORK.has(r.name) ? PMO.prioIcon(it) : null) : null,
      h(
        "span",
        { class: "tie-title" },
        PMO.moduleWord(it, PMO.homeOf(owner)),
        refWord(it, r),
        ticks(it.title),
        edgeBadges(e),
      ),
      r.road ? roadEnd(it) : rowWord(it, r, owner),
      refEvidence(it, r, e),
      quote ? h("span", { class: "tie-quote", text: quote }) : null);
  }
  // A stop that is waited for ends as its row on the road does, with its phase, and before it what is worth a word on its start.
  function roadEnd(it) {
    const word = PMO.startWord(it);
    return h("span", { class: "tie-end" }, word ? h("span", { text: word }) : null, it.phase ? PMO.phasePips(it.phase) : null);
  }
  function rowWord(it, r, owner) {
    const word = r.words ? r.words.get(it) : owner.delivery && PMO.gapWord(owner, it);
    return word ? h("span", { class: "tie-end", text: word }) : null;
  }
  function withStandingMustPass(it, items) {
    if (!isOpen(it) || !PMO.standingTasksets) { return items; }
    const seen = new Set(items.map((x) => x.id));
    return items.concat(PMO.standingTasksets(it).filter((ts) => !seen.has(ts.id)));
  }
  // What a relation holds and no link records: a taskset that stands for its kind, and the checkpoints before a milestone on its road.
  function withUnsaid(it, name, items) {
    if (name === "must-pass") { return withStandingMustPass(it, items); }
    return name === "waits-for" && it.kind === "milestone" ? [...new Set(PMO.before(it).concat(items))].toSorted((a, b) => a.pos - b.pos) : items;
  }
  // The open stops on the way to a stop, through every wait, in the order of the road. In a loop there is no order, so they come as a walk back meets them.
  function openWaits(it) { return ((it.waits && it.waits.order) || []).map((id) => byId[id]).filter(Boolean); }
  function guidance(name, entries) {
    const via = new Map(entries.map((e) => [byId[e.id], e.via]));
    function quote(item) {
      const source = via.get(item);
      let reason = source;
      if (name === "inherited") { reason = byId[source].title; }
      else if (!item.scopes) { reason = PMO.levelTitle(source); }
      return item.replaced ? reason + " · " + replacedTitle(item.replaced) : reason;
    }
    return { name, items: Array.from(via.keys()), quote };
  }
  function relations(it) {
    const list = [], first = (r) => Number(r.name !== "blocked-by");
    P.linkTypes.forEach((l) => {
      if (l.inverse !== l.name) {
        list.push({ name: l.inverse, items: into(it, l.name), edges: edgeMap(inEdges(it, l.name)) });
      }
      const items = l.inverse === l.name ? out(it, l.name).concat(into(it, l.name)) : out(it, l.name);
      list.push({ name: l.name, items: withUnsaid(it, l.name, items), edges: edgeMap(outEdges(it, l.name)) });
    });
    if (it.inherited) { list.push(guidance("inherited", it.inherited)); }
    if (it.rules) { list.push(guidance("rules", it.rules)); }
    return list.concat([
      { name: "holds", items: (kids[it.id] || []).filter((k) => k.kind === it.kind || k.kind === "eval") },
      { name: "mentions", items: mentions(it) },
      { name: "mentioned-in", items: mentionedBy(it), quote: (o) => said(o, it) }]).toSorted((a, b) => first(a) - first(b));
  }
  // A blocker that holds the item back is the one relation that stops work, so its name wears the colour of a halt. pmo says
  // which hold, as the CLI reads them: an eval whose result does not pass does, and a decision or a design rule never does.
  // An eval has no stage, so its result says whether it is open.
  function isFinished(it) { return isClosed(it.status) || Boolean(it.done || it.replaced); }
  function group(r, owner) {
    const stops = r.name === "blocked-by" && r.items.some((x) => x.holds), shared = sharedKind(r);
    return [
      h(
        "dt",
        { class: "ties-name" + (stops ? " st-halted" : "") },
        r.said || tk("link", r.name, r.name.replaceAll("-", " ")),
        r.items.length > 1 ? h("span", { class: "ties-count", text: r.items.length + (shared ? " " + PMO.kindMany(shared) : "") }) : null,
        r.why ? h("span", { class: "ties-why", text: r.why }) : null,
      ),
      h(
        "dd",
        { class: "ties-items" },
        r.loop ? h("p", { class: "tie-say", text: t("waits.loop", "Some of these wait for each other in a loop, so they stand in no order.") }) : null,
        (r.said ? r.items : openFirst(r.items).toSorted((a, b) => isFinished(a) - isFinished(b))).map((x) => refRow(x, r, owner)),
      ),
    ];
  }
  function present(r) { return Object.assign(r, { items: r.items.filter((x) => !isAway(x)) }); }
  // What the top of the pane has drawn already: the screens round a screen, and the steps of a story.
  const ROUND = new Set(P.linkTypes.flatMap((l) => (l.name === "leads-to" || l.name === "used-in" ? [l.name, l.inverse] : [])));
  function unseen(it, r) {
    if (it.kind === "screen") { return ROUND.has(r.name) ? [] : r.items.filter((x) => r.name !== "holds" || x.kind !== "screen"); }
    const steps = it.kind === "story" && r.name === "covers" ? PMO.storyScreens(it).map((s) => s.item) : [];
    return r.items.filter((x) => !steps.includes(x));
  }
  function related(it) { return relations(it).map(present).map((r) => Object.assign(r, { items: unseen(it, r) })).filter((r) => r.items.length); }
  // What an open item still owes is what stops it, its open work and the checks that have not passed. The rest of each relation is behind it.
  function passed(r, x) {
    const e = r.edges.get(x.id), res = PMO.savedResult(e);
    return res ? res === "met" : x.kind === "eval" && !PMO.showEvidence(e) && x.done;
  }
  const OWED = {
    "blocked-by": (r) => (r.items.some((x) => x.holds) ? r.items : []),
    delivers: (r) => r.items.filter((x) => !x.done && !x.never),
    ships: (r, it) => { const road = openWaits(it); return r.items.filter((x) => !x.done && !x.never && !road.includes(x)); },
    "waits-for": (_r, it) => openWaits(it),
    "must-pass": (r, it) => r.items.filter((x) => !passed(r, x) || PMO.gapOn(it, x)),
  };
  function owed(it, r) { return isOpen(it) && r.name in OWED ? OWED[r.name](r, it) : []; }
  // A part of a relation, under a name of its own.
  function part(r, name, items, more) { return items.length ? [Object.assign({}, r, { said: name, items }, more)] : []; }
  function bySoonest(items) { return items.toSorted((a, b) => (a.priority || "P9").localeCompare(b.priority || "P9") || a.pos - b.pos); }
  function owedParts(it, r) {
    const items = owed(it, r);
    if (WORK.has(r.name)) { return part(r, t("pane.left_to_do", "left to do"), bySoonest(items)); }
    if (r.name === "waits-for") { return part(r, tk("link", r.name), items, { road: true, loop: it.waits && it.waits.loop }); }
    if (r.name !== "must-pass") { return items.length ? [r] : []; }
    return part(r, t("pane.evals_to_pass", "evals to pass"), items.filter((x) => x.kind === "eval"), { named: true })
      .concat(part(r, t("pane.tasksets_to_pass", "tasksets to pass"), items.filter((x) => x.kind === "taskset"), { named: true }));
  }
  // What is finished and has something against it needs an eye again, and nothing in the rows of open work says so.
  // A reason that they all share stands once, under the name of the group.
  function recheckPart(it) {
    const found = PMO.recheck(it), words = new Map(found.map((f) => [f.item, f.word])), shared = found.length > 1 && new Set(words.values()).size === 1;
    return part({ name: "recheck" }, t("pane.look_again", "to look at again"), found.map((f) => f.item), shared ? { why: found[0].word, words: new Map() } : { words });
  }
  // It comes before the text of the item, since it is what a reader opens the item for.
  function remaining(it) {
    const all = relations(it), list = Object.keys(OWED).flatMap((name) => all.filter((r) => r.name === name)).map(present).flatMap((r) => owedParts(it, r)).concat(recheckPart(it));
    // One block has one set of places, so a priority on one row leaves its room on every other.
    const soonest = list.some((r) => WORK.has(r.name) && r.items.some((x) => x.priority));
    return list.length ? h("dl", { class: "ties ties-owed" + (soonest ? " has-prio" : "") }, list.map((r) => group(Object.assign(r, { soonest }), it))) : null;
  }
  const BEHIND = { delivers: () => t("pane.done", "done"), "must-pass": () => t("pane.passed", "passed"), "waits-for": () => t("pane.reached", "reached") };
  function behind(it, r) {
    // What a release ships is its definition, so that list stays whole.
    if (r.name === "ships" || !(r.name in OWED)) { return [r]; }
    const again = new Set(PMO.recheck(it).map((f) => f.item)), left = owed(it, r).concat(r.items.filter((x) => again.has(x)));
    if (!left.length) { return [r]; }
    return part(r, r.name in BEHIND ? BEHIND[r.name]() : "", openFirst(r.items.filter((x) => !left.includes(x))));
  }
  function refs(root, it) {
    const list = related(it).flatMap((r) => behind(it, r));
    if (list.length) {
      add(root, [
        h("h2", { class: "d-head", text: t("section.references", "References") }),
        h(
          "dl",
          { class: "ties" },
          list.map((r) => group(r, it)),
        ),
      ]);
    }
  }

  // A checkpoint is known by its number, and any other item by the symbol of its kind.
  function leadIcon(it) { return it.kind === "checkpoint" ? PMO.cpSquare(it) : kindIcon(it); }
  // Where an item sits, from the top down, each step a link.
  function trail(it) {
    const steps = [];
    for (let up = byId[it.parent]; up; up = byId[up.parent]) { steps.unshift(up); }
    return h("span", { class: "trail" }, leadIcon(it), PMO.kindName(it), steps.map((s) => [
      h("span", { class: "trail-in", text: t("trail.in", "in") }),
      h("a", { class: "trail-up", href: s.kind === "module" ? PMO.moduleHref(s.id) : hashFor({ id: s.id }), "data-peek": s.id }, ticks(s.title))]));
  }

  /* ---- the card: what a reference leads to, shown while the pointer rests on it ---- */
  const card = h("div", { class: "peek", role: "tooltip", hidden: "" }), GAP = 8, EDGE = 12;
  function peekState(it) {
    if (it.kind === "eval") { const st = PMO.evalState(it); return [PMO.markOf(it), tk("eval", st, st)]; }
    // A milestone and a release say what the pane says of them, and a checkpoint shows its status, since its ring says how far its work is.
    if (PMO.isGate(it)) { return [PMO.markOf(it), PMO.stateName(it)]; }
    return it.status ? [PMO.statusIcon(it.status), tk("status", it.status, it.status.replace("-", " "))] : null;
  }
  function peekEvidenceCtx(it, a) {
    const from = a && a.dataset.peekFrom,
      rel = a && a.dataset.peekRel;
    if (!from || !byId[from]) {
      return null;
    }
    if (rel === "must-pass-for") {
      const ed = outEdges(it, "must-pass").find((x) => x.item.id === from);
      return ed ? { ed, evalItem: byId[from] } : null;
    }
    const ed = outEdges(byId[from], "must-pass").find((x) => x.item.id === it.id);
    return ed ? { ed, evalItem: it } : null;
  }
  function peekEvidence(ctx) {
    const ed = ctx && ctx.ed;
    if (!PMO.showEvidence || !PMO.showEvidence(ed)) {
      return null;
    }
    return h(
      "div",
      { class: "peek-evidence" },
      h(
        "span",
        { class: "peek-ev-row" },
        PMO.tasksetGateMark(PMO.savedResult(ed)),
        h("span", { text: PMO.acceptedText(ed.accepted) }),
      ),
      h(
        "span",
        { class: "peek-ev-row" },
        PMO.evalMark(ctx.evalItem),
        h("span", {
          text: t("goal.now_obs", "now: {obs}", {
            obs: PMO.formatObs(ed.accepted.now, ed.accepted.accepted),
          }),
        }),
      ),
    );
  }
  function fill(it, ctx) {
    PMO.clear(card);
    add(card, [
      h(
        "p",
        { class: "peek-kind" },
        leadIcon(it),
        PMO.kindName(it),
        h("span", { class: "peek-state" }, peekState(it)),
      ),
      h("p", { class: "peek-title" }, ticks(it.title)),
      it.summary ? PMO.sentence("p", "peek-say", it.summary) : null,
      peekEvidence(ctx),
    ]);
  }
  function fillList(ids) {
    PMO.clear(card);
    const rows = ids.split(",").map((id) => byId[id]).filter(Boolean).map((it) =>
      h("div", { class: "peek-list-item" }, PMO.markOf(it), h("span", { class: "peek-list-title" },
        h("span", { class: "is-quiet", text: PMO.levelTitle(it.module) + " · " }), ticks(it.title))));
    add(card, [h("p", { class: "peek-title", text: t("peek.upstream_waits", "Open upstream waits") }),
      h("div", { class: "peek-list" }, rows)]);
  }
  const PEEK_TRIGGER = "[data-peek], [data-peek-list]";
  function show(e) {
    const a = e.target.closest(PEEK_TRIGGER);
    if (!a || a.contains(e.relatedTarget)) {
      return;
    }
    const { peek, peekList } = a.dataset,
      it = byId[peek];
    if (peekList) {
      fillList(peekList);
    } else if (it) {
      fill(it, peekEvidenceCtx(it, a));
    } else {
      return;
    }
    card.hidden = false;
    const at = a.getBoundingClientRect(), below = at.bottom + GAP + card.offsetHeight < innerHeight;
    card.style.left = Math.max(EDGE, Math.min(at.left, innerWidth - card.offsetWidth - EDGE)) + "px";
    card.style.top = (below ? at.bottom + GAP : at.top - GAP - card.offsetHeight) + "px";
  }
  function hide(e) {
    const a = e.target.closest(PEEK_TRIGGER);
    if (a && !a.contains(e.relatedTarget)) { card.hidden = true; }
  }
  document.body.appendChild(card);
  if (window.matchMedia("(hover: hover), (pointer: none)").matches) {
    document.addEventListener("mouseover", show);
    document.addEventListener("mouseout", hide);
  }
  window.addEventListener("hashchange", () => { card.hidden = true; });

  Object.assign(PMO, { refs, remaining, trail, kindIcon, plain, inPlan, mentions, mentionedBy, edgeBadges });
})();
