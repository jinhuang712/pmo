// The right pane: one item in full, or a doc to read.
(function () {
  "use strict";
  const { h, byId, kids, hashFor, ticks, icon, inEdges, outEdges, statusIcon, t, tk } = PMO;
  const COPIED_MS = 1200,
    RING = 16,
    ZOOMS = [0.5, 0.67, 0.75, 1, 1.25, 1.5],
    FIT_ZOOM = 0.67;
  const backdrop = h("div", { class: "proto-backdrop", hidden: "" });
  let activeExpanded = null;
  function closeExpanded() {
    if (!activeExpanded) {
      return false;
    }
    activeExpanded();
    return true;
  }
  backdrop.addEventListener("click", closeExpanded);
  document.body.appendChild(backdrop);
  window.addEventListener("hashchange", closeExpanded);

  // The ID is what a person tells an agent, so one click copies it.
  function idButton(id) {
    const btn = h("button", { class: "d-id", type: "button", title: t("action.copy_id", "Copy the ID"), onclick: () => {
      if (!navigator.clipboard) { return; }
      navigator.clipboard.writeText(id).then(() => {
        btn.classList.add("is-copied");
        setTimeout(() => { btn.classList.remove("is-copied"); }, COPIED_MS);
      });
    } }, id, h("span", { class: "d-id-copy" }, icon("copy")), h("span", { class: "d-id-done" }, icon("check")));
    return btn;
  }
  function top(root, kind, id) {
    root.appendChild(h("a", { class: "d-back", href: hashFor({ id: "" }), "aria-label": t("aria.back_to_list", "Back to the list") }, icon("back")));
    root.appendChild(h("p", { class: "d-top" }, h("span", null, kind), id ? idButton(id) : null));
  }

  // A short fact has its name over it, side by side with the others. LINES is for one that may take lines, which has its name
  // beside it, and PAIR for one of a milestone or a release, whose names and counts need the room of two.
  const LINES = " in-lines", PAIR = " is-pair";
  function fact(dl, name, value, room) {
    if (value === "" || value === null || value === undefined) { return; }
    dl.appendChild(h("div", { class: "fact" + (room || "") }, h("dt", { class: "fact-name", text: name }), h("dd", { class: "fact-value" }, value)));
  }
  // The two states of an item that has no life of its own: a milestone and a release.
  const REACHED = { milestone: [t("gate.not_cleared", "not cleared yet"), t("gate.cleared", "cleared")], release: [t("release.not_out", "not out yet"), t("release.out", "out")] };
  function stateName(it) {
    if (PMO.isAway(it) || PMO.isHeld(it)) { return tk("status", it.status); }
    return (REACHED[it.kind] || [t("state.open", "open"), t("state.closed", "closed")])[Number(Boolean(it.done))];
  }
  // What an eval must come to, and what it last came to.
  function evalFacts(dl, it) {
    if (it.kind !== "eval") { return; }
    const st = PMO.evalState(it);
    fact(dl, t("fact.result", "Result"), [PMO.evalMark(it), tk("eval", st, st)]);
    fact(dl, t("fact.target", "Target"), it.target && ticks(it.target), LINES);
    fact(dl, t("fact.last_value", "Last value"), it.value && ticks(it.value), LINES);
  }
  // How far the item is, and what proved it. The map of its life says the status of an item, so only one without a map needs the word.
  // The map of a checkpoint says its phase, which is read from its work, so its status is a fact beside it.
  function progressFacts(dl, it) {
    const { fs: group, done } = PMO.progress(it), cp = it.kind === "checkpoint", room = PMO.isGate(it) ? PAIR : "";
    fact(dl, t("fact.status", "Status"), it.status && (cp || !PMO.hasLife(it)) ? [cp ? statusIcon(it.status) : PMO.markOf(it), cp ? tk("status", it.status, it.status.replace("-", " ")) : stateName(it)] : "", room);
    PMO.roadFacts(it, (name, value, long) => fact(dl, name, value, long ? LINES : room));
    fact(dl, t("fact.verified", "Verified"), group.length ? [PMO.ring(done, group.length, RING), t("road.fraction", "{done} of {total}", { done, total: group.length })] : "");
    fact(dl, t("fact.proof", "Proof"), it.proof && h("span", { class: "proof" }, ticks(it.proof)), LINES);
  }
  function scopeTags(scopes) { return scopes && scopes.length ? scopes.map((s) => h("code", { text: s })) : ""; }
  function sortFacts(dl, it) {
    const c = PMO.classOf(it);
    fact(dl, t("fact.priority", "Priority"), it.priority && [PMO.prioIcon(it), it.priority]);
    fact(dl, t("fact.type", "Type"), c && [it.kind === "eval" ? PMO.typeIcon(c) : PMO.typeMark(it), tk("type", c, c)]);
    fact(dl, t("fact.effort", "Effort"), it.effort);
    fact(dl, t("fact.tags", "Tags"), it.tags.join(t("list.sep", ", ")));
    fact(dl, t("fact.scope", "Scope"), scopeTags(it.scopes), LINES);
    fact(dl, t("fact.on", "Applies to"), it.on && it.on.length ? it.on.map((k) => h("code", { text: tk("kind", k, k) })) : "", LINES);
  }
  function originFacts(dl, it) {
    const { added, changed } = it.time || {}, first = PMO.cameIn(it);
    fact(dl, t("fact.added", "Added"), added && (first ? t("time.first_commit", "since the first commit, {day}", { day: PMO.day(added) }) : PMO.moment(added)));
    fact(dl, t("fact.changed", "Changed"), changed && !PMO.asFirstCommitted(it) ? PMO.moment(changed) : "");
    fact(dl, t("fact.file", "File"), it.path && h("code", { text: it.path }), LINES);
    fact(dl, t("fact.was", "Was"), it.was.join(t("list.sep", ", ")), LINES);
  }
  function facts(it) {
    const dl = h("dl", { class: "facts" + (PMO.isGate(it) || it.phase ? " road-facts" : "") });
    [evalFacts, progressFacts, sortFacts, originFacts].forEach((part) => part(dl, it));
    dl.append(...dl.querySelectorAll(".in-lines"));
    return dl.firstChild ? dl : null;
  }
  // A note is what an agent keeps for the next one, so it stands after the text.
  function noteFact(it) {
    if (!it.note) { return null; }
    const dl = h("dl", { class: "facts note-fact" });
    fact(dl, t("fact.note", "Note"), h("span", null, ticks(it.note)), LINES);
    return dl;
  }

  function fileLine(f, action) {
    return h("span", { class: "file" }, icon("docs", { cls: "is-quiet" }), h("code", { text: f.path }),
      h("span", { class: "file-size", text: f.size }), action);
  }
  function protoZoom(stage) {
    const zoomOut = h("button", {
      class: "b2-chip proto-zoom-out",
      type: "button",
      text: "\u2212",
      title: t("action.zoom_out", "Zoom out"),
      "aria-label": t("action.zoom_out", "Zoom out"),
    });
    const scale = h("button", { class: "b2-chip proto-scale", type: "button" });
    const zoomIn = h("button", {
      class: "b2-chip proto-zoom-in",
      type: "button",
      text: "+",
      title: t("action.zoom_in", "Zoom in"),
      "aria-label": t("action.zoom_in", "Zoom in"),
    });
    let zoom = FIT_ZOOM;
    function set(next) {
      zoom = next;
      stage.style.setProperty("--proto-zoom", String(zoom));
      stage.classList.toggle("is-scaled", zoom !== 1);
      const fit = zoom === FIT_ZOOM;
      scale.setAttribute("aria-pressed", String(fit));
      scale.textContent = fit ? t("action.fit_preview", "Fit") : Math.round(zoom * 100) + "%";
      zoomOut.disabled = zoom <= ZOOMS[0];
      zoomIn.disabled = zoom >= ZOOMS.at(-1);
    }
    function step(delta) {
      const i = ZOOMS.indexOf(zoom);
      if (i >= 0) {
        set(ZOOMS[Math.max(0, Math.min(ZOOMS.length - 1, i + delta))]);
      }
    }
    zoomOut.addEventListener("click", () => step(-1));
    scale.addEventListener("click", () => set(zoom === FIT_ZOOM ? 1 : FIT_ZOOM));
    zoomIn.addEventListener("click", () => step(1));
    set(FIT_ZOOM);
    return { buttons: [zoomOut, scale, zoomIn], get: () => zoom, set };
  }
  function protoExpand(frame, zoom) {
    const expand = h("button", {
      class: "b2-chip proto-expand",
      type: "button",
      "aria-expanded": "false",
      text: t("action.enlarge_preview", "Enlarge"),
    });
    let saved = FIT_ZOOM;
    function shrink() {
      frame.classList.remove("is-expanded");
      backdrop.hidden = true;
      expand.setAttribute("aria-expanded", "false");
      expand.textContent = t("action.enlarge_preview", "Enlarge");
      if (activeExpanded === shrink) {
        activeExpanded = null;
      }
      zoom.set(saved);
    }
    expand.addEventListener("click", () => {
      if (frame.classList.contains("is-expanded")) {
        shrink();
        return;
      }
      saved = zoom.get();
      closeExpanded();
      frame.classList.add("is-expanded");
      backdrop.hidden = false;
      expand.setAttribute("aria-expanded", "true");
      expand.textContent = t("action.shrink_preview", "Shrink");
      activeExpanded = shrink;
      if (saved < 1) {
        zoom.set(1);
      }
      expand.focus();
    });
    return expand;
  }
  function prototype(f) {
    const href = PMO.protoHref(f.path),
      frame = h("div", { class: "proto-frame" });
    const stage = h(
      "div",
      { class: "proto-stage" },
      h("iframe", {
        class: "proto-iframe",
        src: href,
        title: t("aria.prototype_preview", "Prototype preview: {name}", { name: f.name }),
        loading: "lazy",
      }),
    );
    const zoom = protoZoom(stage),
      expand = protoExpand(frame, zoom);
    const bar = h(
      "div",
      { class: "proto-bar" },
      h(
        "span",
        { class: "proto-path" },
        icon("docs", { cls: "is-quiet" }),
        h("code", { text: f.path }),
        h("span", { class: "file-size", text: f.size }),
      ),
      h(
        "span",
        { class: "proto-actions" },
        zoom.buttons,
        expand,
        h("a", {
          class: "b2-chip proto-open",
          href,
          target: "_blank",
          rel: "noopener",
          text: t("action.open", "Open"),
        }),
      ),
    );
    PMO.add(frame, [bar, stage]);
    return frame;
  }
  // A picture is small until it is pressed. Any other file is a line.
  function file(f) {
    if (f.html && f.size !== "missing") { return prototype(f); }
    if (!f.src) { return fileLine(f); }
    const shot = h("button", { class: "shot", type: "button", title: f.path, "aria-label": t("action.enlarge", "Enlarge {name}", { name: f.name }), onclick: () => shot.classList.toggle("is-large") }, h("img", { class: "shot-img", src: f.src, alt: f.name }));
    return shot;
  }
  const ROLES = [
    ["built", t("file_role.built", "Built")], ["prototype", t("file_role.prototype", "Prototype")], ["exploration", t("file_role.exploration", "Exploration")],
  ];
  function slots(list) {
    const groups = new Map(ROLES.map(([role, name]) => [role, { role, name, files: [] }]));
    const other = { role: "other", name: t("file_role.other", "Other"), files: [] };
    list.forEach((f) => (groups.get(f.role) || other).files.push(f));
    return h("div", { class: "role-slots" }, [...groups.values(), other].filter((slot) => slot.files.length).map((slot) =>
      h("section", { class: "role-slot", "data-role": slot.role }, h("h3", { class: "b2-label", text: slot.name }),
        h("div", { class: "files" }, slot.files.map(file)))));
  }
  function files(root, it) {
    if (!it.files.length) { return; }
    const screen = it.kind === "screen";
    PMO.add(root, [h("h2", { class: "d-head", text: t("section.files", "Files {n}", { n: it.files.length }) }),
      screen && it.files.some((f) => f.role) ? slots(it.files) : h("div", { class: "files" + (screen ? " is-wide" : "") }, it.files.map(file))]);
  }

  function relationLabel(relation, name) {
    return name === undefined ? tk("link", relation) : name;
  }
  function navLinks(edges, relation, name, gate) {
    const inOrder = gate ? edges.toSorted((a, b) => Number(!PMO.isOpen(a.item)) - Number(!PMO.isOpen(b.item)) || a.item.pos - b.item.pos) : edges;
    return inOrder.map((e) => {
      const label = gate ? placeName(e.item) : relationLabel(relation, name);
      const badges = (PMO.edgeBadges(e) || []).filter(Boolean);
      const meta = label || badges.length
        ? h("span", { class: "nav-meta" }, label ? h("span", { class: "nav-relation", text: label }) : null, badges)
        : null;
      return h("a", { class: "nav-link" + (gate && !PMO.isOpen(e.item) ? " is-done" : ""), href: hashFor({ id: e.item.id }), "data-peek": e.item.id, "data-relation": relation },
        gate ? PMO.pointMark(e.item) : statusIcon(e.item.status),
        h("span", { class: "nav-body" }, h("span", { class: "nav-name" }, gate ? null : PMO.moduleWord(e.item), ticks(e.item.title)), meta));
    });
  }
  function navColumn(name, links) {
    return links.length
      ? h("section", { class: "nav-column" }, h("h2", { class: "b2-label", text: name }), links)
      : null;
  }
  // Where the work is, which is worth a word only in a project with more than one place.
  function placeName(it) { return PMO.MODULES.length ? PMO.levelTitle(it.module) : ""; }
  function gateNavigation(it) {
    if (it.kind !== "checkpoint" && !PMO.isGate(it)) { return null; }
    const upstream = navLinks(outEdges(it, "waits-for"), "waits-for", "", true);
    const downstream = navLinks(inEdges(it, "waits-for"), "awaited-by", "", true);
    if (!upstream.length && !downstream.length) { return null; }
    return h("div", { class: "nav-strip gate-nav" },
      navColumn(t("nav.waits_for", "Waits for"), upstream),
      navColumn(t("nav.awaited_by", "Awaited by"), downstream));
  }
  function screenNavigation(it) {
    const parent = byId[it.parent], children = (kids[it.id] || []).filter((child) => child.kind === "screen");
    const upstream = navLinks(inEdges(it, "leads-to"), "reached-from", "");
    const context = [
      ...navLinks(parent && parent.kind === "screen" ? [{ item: parent }] : [], "parent", t("uiux.parent_screen", "Parent screen")),
      ...navLinks(children.map((child) => ({ item: child })), "child", t("uiux.child_screen", "Child screen")),
      ...navLinks(outEdges(it, "used-in"), "used-in"),
      ...navLinks(inEdges(it, "used-in"), "uses"),
    ];
    const downstream = navLinks(outEdges(it, "leads-to"), "leads-to", "");
    if (upstream.length + context.length + downstream.length === 0) { return null; }
    return h("div", { class: "nav-strip" },
      navColumn(t("uiux.upstream", "Upstream"), upstream),
      navColumn(t("uiux.context", "Context"), context),
      navColumn(t("uiux.downstream", "Downstream"), downstream));
  }
  function storyStrip(it) {
    const steps = PMO.storyScreens(it);
    return steps.length ? h("nav", { class: "story-strip", "aria-label": t("uiux.covered_screens", "Covered screens") },
      steps.map(({ item: screen, number }) => h("a", { class: "b2-chip", href: hashFor({ id: screen.id }), "data-peek": screen.id },
        PMO.stepPin(number), statusIcon(screen.status), PMO.moduleWord(screen), ticks(screen.title)))) : null;
  }

  function item(root, it) {
    top(root, PMO.trail(it), it.id);
    root.appendChild(h("h1", { class: "d-title" }, ticks(it.title)));
    if (it.summary) {
      root.appendChild(PMO.sentence("p", "d-lead", it.summary));
    }
    if (PMO.hasLife(it)) {
      root.appendChild(PMO.life(it));
    }
    if (it.kind === "screen") {
      PMO.add(root, screenNavigation(it));
      files(root, it);
    }
    if (it.kind === "story") {
      PMO.add(root, storyStrip(it));
    }
    const gates = gateNavigation(it);
    PMO.add(root, [facts(it), gates, PMO.waitGraph(it), PMO.remaining(it)]);
    if (it.body) {
      root.appendChild(h("div", { class: "prose" }, PMO.markdown(it)));
    }
    PMO.add(root, noteFact(it));
    if (it.kind !== "screen") {
      files(root, it);
    }
    PMO.refs(root, it, Boolean(gates));
  }

  // The place of a section in its own doc.
  function sectionNumber(it) { return it.number.split(".").slice(1).join("."); }
  // A doc is read whole: the picked section and everything under it, in the order of the file.
  function chapter(it, depth) {
    const parts = [h("h" + Math.min(6, depth + 1), { class: "ch ch-" + Math.min(2, depth) }, depth ? h("span", { class: "ch-num", text: sectionNumber(it) }) : null, ticks(it.title))];
    if (it.body) { parts.push(h("div", { class: "prose" }, PMO.markdown(it))); }
    return parts.concat((kids[it.id] || []).flatMap((k) => chapter(k, depth + 1)));
  }
  function doc(root, it) {
    const whole = PMO.docOf(it), title = whole.path || whole.title;
    top(root, whole === it ? title : t("doc.section_label", "{doc}, section {num}", { doc: title, num: sectionNumber(it) }), it.id);
    root.appendChild(h("article", { class: "paper" }, chapter(it, 0)));
  }

  function inspector(root, id) {
    closeExpanded();
    const it = byId[id];
    if (!it) { root.appendChild(PMO.empty(id ? t("empty.no_item", "No item has the ID {id}.", { id }) : t("empty.pick_item", "Pick an item to see it in full."))); return; }
    if (["doc", "page", "section", "lead"].indexOf(it.kind) >= 0) { doc(root, it); } else { item(root, it); }
  }

  Object.assign(PMO, { inspector, sectionNumber, closeExpanded });
})();
