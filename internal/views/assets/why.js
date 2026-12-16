// The three panels that keep what the work rests on. A decision says why, a design is a rule, and a screen is what a person sees.
(function () {
  "use strict";
  const { h, add, byId, kids, state, hashFor, ofKind, out, into, openFirst, isAway, isClosed, ticks, icon, statusIcon, block, awayBlocks, empty, place, P, t, tp, tk } = PMO;

  /* ---- Decisions and Designs: one column to read. Under each is one sentence, and what it affects as a tree. Nothing folds. ---- */
  // Keep one record per ID. A module also needs outside decisions that shape
  // its work and rules matched by that work, even after the work closes.
  const local = new Map();
  function include(module, it) {
    if (!local.has(module)) { local.set(module, new Set()); }
    local.get(module).add(it);
  }
  for (const it of PMO.DATA.items) {
    const module = it.kind === "module" ? it.id : it.module;
    if (!module) { continue; }
    if (it.kind === "decision" || it.kind === "design") { include(module, it); }
    into(it, "shapes").forEach((d) => include(module, d));
    for (const rule of it.rules || []) {
      include(module, byId[rule.id]);
      into(byId[rule.id], "shapes").forEach((d) => include(module, d));
    }
  }
  function knowledge(kind, module = state.module) {
    return PMO.DATA.items.filter((it) => it.kind === kind && (!module || local.get(module)?.has(it)));
  }
  PMO.knowledge = knowledge;
  const uniq = (items) => Array.from(new Set(items)), known = new Map();
  function isReplaced(it) { return Boolean(it.replaced); }
  function addedAt(it) { return it.time ? it.time.added || it.time.changed : 0; }
  function shaped(it, kind) { return out(it, "shapes").filter((dst) => dst.kind === kind); }
  // The issues and bugs that a link or a text ties to an item.
  function troubles(it) {
    const tied = P.linkTypes.flatMap((l) => out(it, l.name).concat(into(it, l.name)));
    return openFirst(uniq(tied.concat(PMO.mentions(it), PMO.mentionedBy(it)))).filter((dst) => (dst.kind === "issue" || dst.kind === "bug") && !isAway(dst));
  }
  // What an item affects, in four lists: features, rules or the decisions behind a rule, issues, and anything else. A rule reaches the features through its decisions.
  function look(it) {
    const why = into(it, "shapes"), rule = it.kind === "design";
    return [openFirst(uniq(rule ? why.flatMap((d) => shaped(d, "feature")) : shaped(it, "feature"))), rule ? why : shaped(it, "design"), troubles(it), out(it, "shapes").filter((dst) => ["feature", "design", "issue", "bug"].indexOf(dst.kind) < 0)];
  }
  function affects(it) { if (!known.has(it)) { known.set(it, look(it)); } return known.get(it); }

  // A feature group helps find the record. It does not set the scope of a rule.
  function topOf(f) { const up = byId[f.parent]; return up && up.kind === "feature" ? topOf(up) : f; }
  function groupOf(it) {
    const tops = affects(it)[0].map(topOf),
      count = (top) => tops.filter((x) => x === top).length;
    return uniq(tops).toSorted((a, b) => count(b) - count(a))[0];
  }

  function leaf(dst) { return h("li", { class: "why-leaf" }, h("a", { class: "why-tie", href: hashFor({ id: dst.id }), "data-peek": dst.id }, PMO.leadOf(dst), h("span", null, PMO.moduleWord(dst), PMO.kindWord(dst), ticks(dst.title)))); }
  function entry(it, premises) {
    const ties = uniq(affects(it).flat()), title = h("a", { class: "why-title", href: hashFor({ id: it.id }), "data-id": it.id }, PMO.moduleWord(it), ticks(it.title));
    if (!isReplaced(it)) { place(title, { name: ticks(it.title), sub: true }); }
    return h("div", { class: "why" + (isReplaced(it) ? " is-done" : "") }, title,
      it.scopes ? h("div", { class: "why-scope" }, t("fact.scope", "Scope"), it.scopes.map((s) => h("code", { text: s }))) : null,
      it.summary ? PMO.sentence("div", "why-brief", it.summary) : null, premises.get(it),
      ties.length ? h("ul", { class: "why-tree" }, ties.map(leaf)) : null);
  }
  function group(top, items, premises) {
    const kind = items[0].kind, label = items.length === 1 ? tk("kind", kind, kind) : tk("kind_many", kind, kind + "s");
    const fallback = items.some((it) => it.scopes || it.module) ? t("why.other", "Other") : t("why.whole_product", "The whole product");
    const name = () => top ? [PMO.moduleWord(top), ticks(top.title)] : fallback;
    const box = h("section", { class: "why-group" },
      h("h2", { class: "why-head" }, top ? PMO.kindWord(top) : null, name(), h("span", { class: "ties-count", text: items.length + " " + label })),
      items.map((it) => entry(it, premises)));
    return place(box, { name: name(), count: items.length });
  }
  function list(root, items, premises = new Map()) {
    const live = items.filter((it) => !isReplaced(it)), tops = uniq(live.map(groupOf)).toSorted((a, b) => (a ? a.pos : Infinity) - (b ? b.pos : Infinity));
    add(root, h("div", { class: "why-all" }, tops.map((dst) => group(dst, live.filter((it) => groupOf(it) === dst), premises)),
      block("replaced", null, items.filter(isReplaced).map((it) => entry(it, premises)), { one: t("block.replaced", "replaced") })));
  }
  function currentPremises(all) {
    const premises = new Map();
    for (const it of all) {
      if (isReplaced(it) || !it.body.includes("**Premise.**")) { continue; }
      const paragraphs = Array.from(PMO.markdown(it).querySelectorAll("p.premise"));
      if (paragraphs.length) { premises.set(it, paragraphs); }
    }
    return premises;
  }
  function decisions(root) {
    const all = knowledge("decision"), filtered = state.view === "premises";
    if (!all.length) { root.appendChild(empty(t("empty.decisions", "No decision is kept yet. A decision is a choice that shapes what the product does, with its reason."))); return; }
    const premises = currentPremises(all);
    if (premises.size || filtered) {
      const tab = (view, label, on) => h("a", { class: "tab-view", href: hashFor({ view, id: "" }), "aria-current": on ? "page" : null }, label);
      add(root, h("nav", { class: "tabs", "aria-label": t("aria.view", "View") },
        tab("", t("why.all", "All decisions"), !filtered),
        tab("premises", [t("why.with_premises", "With premises"), h("span", { class: "ties-count", text: premises.size })], filtered)));
    }
    if (filtered && !premises.size) { root.appendChild(empty(t("why.no_premises", "No current decisions have a labelled premise."))); return; }
    const items = filtered ? Array.from(premises.keys()) : all;
    list(root, items.toSorted((a, b) => addedAt(b) - addedAt(a) || b.pos - a.pos), premises);
  }
  function designs(root) {
    const all = knowledge("design");
    if (!all.length) { root.appendChild(empty(t("empty.designs", "No design is kept yet. A design is a rule that all later work must follow."))); return; }
    list(root, all);
  }

  /* ---- UI/UX: each screen as its picture ---- */
  // A picture much wider than the frame, such as one line of a page, is shown whole. Any other fills the frame from its top left.
  const STRIP = 2.5;
  function fit(e) { e.target.classList.toggle("is-strip", e.target.naturalWidth > STRIP * e.target.naturalHeight); }
  function pickVisual(items) {
    return (
      items.findLast((f) => f.role === "built") ||
      items.findLast((f) => f.role === "prototype") ||
      items.at(-1)
    );
  }
  function coverVisual(it) {
    const shot = pickVisual(it.files.filter((f) => f.src));
    if (shot) { return h("img", { class: "cover-img", src: shot.src, alt: "", onload: fit }); }
    const html = pickVisual(it.files.filter((f) => f.html && f.size !== "missing"));
    if (html) {
      return h("iframe", {
        class: "cover-frame",
        src: PMO.protoHref(html.path),
        title: it.title,
        loading: "lazy",
        tabindex: "-1",
        "aria-hidden": "true",
      });
    }
    return it.files.some((f) => f.html) ? h("span", { class: "b2-chip" }, icon("docs"), t("uiux.html_prototype", "HTML prototype")) : icon("uiux", { cls: "is-quiet" });
  }
  function cover(it) {
    return h("span", { class: "cover" }, coverVisual(it));
  }
  function card(it) {
    const box = h("a", { class: "screen" + (isClosed(it.status) ? " is-done" : ""), href: hashFor({ id: it.id }), "data-id": it.id },
      cover(it), h("span", { class: "screen-name" }, statusIcon(it.status), h("span", { class: "row-title" }, ticks(it.title)), it.files.length > 1 ? h("span", { class: "screen-count", text: it.files.length }) : null));
    return place(box, { name: ticks(it.title), sub: true });
  }

  /* ---- Layered screens and stories ---- */
  const LAYERS = ["screen", "part", "menu", "state"], base = PMO.DATA.designBase || [], expandedScreens = new Set();
  function layer(it) { return it.class || "screen"; }
  function layerName(kind) { return tk("type", kind, kind[0].toUpperCase() + kind.slice(1)); }
  function connects(it) { return out(it, "leads-to").length > 0; }
  function hasScreenParent(it) { return byId[it.parent] && byId[it.parent].kind === "screen"; }
  function richScreens(all, stories) {
    return stories.length > 0 || base.length > 0 || all.some((it) =>
      connects(it) || into(it, "leads-to").length || (!isAway(it) && (it.class || hasScreenParent(it))));
  }
  function screenGaps(all, live) {
    const orphans = all.some(connects) ? live.filter((it) =>
      layer(it) === "screen" && !hasScreenParent(it) && !isClosed(it.status) &&
      !it.tags.includes("entry") && !into(it, "leads-to").length) : [];
    const noFiles = live.filter((it) => !it.files.length && !Object.keys(it.pictures || {}).length);
    return { orphans, noFiles };
  }
  function screenFilter(key, label, items, mark) { return { key, label, items, mark }; }
  function railFilters(live, stories, gaps) {
    const visible = new Set(live.map((it) => it.id));
    return {
      all: screenFilter("", t("uiux.all_screens", "All screens"), live, icon("uiux")),
      stories: openFirst(stories.filter((it) => !isAway(it) && (!PMO.openOnly() || !isClosed(it.status)))).map((it) => {
        const steps = PMO.storyScreens(it).filter((step) => visible.has(step.item.id));
        return { key: "story:" + it.id, label: ticks(it.title), items: steps.map((step) => step.item), mark: statusIcon(it.status), story: it, steps };
      }),
      layers: LAYERS.map((kind) => screenFilter("layer:" + kind, layerName(kind), live.filter((it) => layer(it) === kind))),
      gaps: [
        screenFilter("gap:orphan", t("uiux.orphans", "Orphan screens"), gaps.orphans),
        screenFilter("gap:no-files", t("uiux.no_files", "No files or visuals"), gaps.noFiles),
      ].filter((f) => f.items.length),
    };
  }
  function filterButton(f, active) {
    return h("button", { class: "b2-filter", type: "button", "data-filter": f.key, "aria-pressed": String(f === active),
      disabled: f.key && !f.items.length && !f.story ? "" : null,
      onclick: () => PMO.go({ screenFilter: f === active ? "" : f.key }) },
      f.mark, h("span", { class: "b2-filter-name" }, f.label), h("span", { class: "b2-count", text: f.items.length }));
  }
  function railSection(name, rows) {
    return rows.length ? h("section", { class: "b2-rail-section" }, h("h2", { class: "b2-label", text: name }), rows) : null;
  }
  function screenRail(filters, active) {
    const buttons = (entries) => entries.map((f) => filterButton(f, active));
    return h("nav", { class: "b2-rail", "aria-label": t("uiux.screen_filters", "Screen filters") }, filterButton(filters.all, active),
      railSection(t("view.stories", "Stories"), buttons(filters.stories)),
      railSection(t("uiux.layers", "Layers"), buttons(filters.layers)),
      railSection(t("uiux.gaps", "Gaps"), buttons(filters.gaps)),
      railSection(t("uiux.design_base", "Design base"), base.map((file) =>
        h("div", { class: "b2-base" }, icon("docs"), h("code", { text: file })))));
  }
  function richCover(it, number) {
    return h("span", { class: "cover" }, coverVisual(it), number ? PMO.stepPin(number) : null);
  }
  function screenCues(it, gaps, layerGroup) {
    return [
      layer(it) !== layerGroup ? layerName(layer(it)) : "",
      it.tags.includes("entry") ? t("uiux.entry", "Entry") : "",
      gaps.orphans.includes(it) ? t("uiux.orphan", "Orphan") : "",
      gaps.noFiles.includes(it) ? t("uiux.no_files", "No files or visuals") : "",
    ].filter(Boolean).map((label) => h("span", { class: "b2-chip", text: label }));
  }
  function screenLink(it, number) {
    return h(
      "a",
      {
        class: "screen" + (isClosed(it.status) ? " is-done" : ""),
        href: hashFor({ id: it.id }),
        "data-id": it.id,
      },
      richCover(it, number),
      h(
        "span",
        { class: "screen-name" },
        statusIcon(it.status),
        h("span", { class: "row-title" }, ticks(it.title)),
      ),
    );
  }
  function childScreens(it, children, gaps) {
    if (!children.length) { return null; }
    const name = tp("uiux.child_screens", children.length, "{n} child screen", "{n} child screens");
    const content = h("div", { class: "b2-children", id: "screen-children-" + it.id });
    const toggle = h("button", { class: "b2-chip b2-child-toggle", type: "button", "aria-label": name, "aria-controls": content.id,
      onclick: () => {
        if (expandedScreens.has(it.id)) { expandedScreens.delete(it.id); } else { expandedScreens.add(it.id); }
        draw();
        PMO.legend(document.getElementById("app"));
      } }, "+" + children.length);
    function draw() {
      const expanded = expandedScreens.has(it.id);
      toggle.setAttribute("aria-expanded", String(expanded));
      content.hidden = !expanded;
      PMO.clear(content);
      if (expanded) {
        add(
          content,
          children.map((child) => screenCard(child, gaps)),
        );
      }
      const selected = Array.from(content.querySelectorAll("[data-id]")).find(
        (el) => el.dataset.id === state.id,
      );
      if (selected) {
        selected.setAttribute("aria-current", "true");
      }
    }
    if (children.some((child) => child.id === state.id)) { expandedScreens.add(it.id); }
    draw();
    return { toggle, content };
  }
  function screenCard(it, gaps, opts) {
    const { layerGroup, number, children } = opts || {};
    const cues = screenCues(it, gaps, layerGroup),
      sub = childScreens(it, children || [], gaps);
    const meta =
      cues.length || sub ? h("div", { class: "b2-meta" }, cues, sub ? sub.toggle : null) : null;
    return h("div", { class: "b2-card" }, screenLink(it, number), meta, sub ? sub.content : null);
  }
  function screenGroups(items, gaps) {
    const visible = new Set(items.map((it) => it.id)), tops = openFirst(items.filter((it) => !visible.has(it.parent)));
    return LAYERS.map((kind) => {
      const cards = tops
        .filter((it) => layer(it) === kind)
        .map((it) => {
          const children = openFirst((kids[it.id] || []).filter((child) => visible.has(child.id)));
          return screenCard(it, gaps, { layerGroup: kind, children });
        });
      return cards.length
        ? h(
            "section",
            { class: "b2-group" },
            h("h2", { class: "b2-label", text: layerName(kind) }),
            h("div", { class: "b2-grid" }, cards),
          )
        : null;
    });
  }
  function storyGallery(f, gaps) {
    const { story, steps } = f;
    return [
      h(
        "h2",
        { class: "b2-story" },
        statusIcon(story.status),
        h("a", { href: hashFor({ id: story.id }), "data-id": story.id }, ticks(story.title)),
      ),
      steps.length
        ? h(
            "div",
            { class: "b2-grid" },
            steps.map(({ item, number }) => screenCard(item, gaps, { layerGroup: "", number })),
          )
        : null,
    ];
  }
  function layeredScreens(root, all, live, stories) {
    const gaps = screenGaps(all, live), filters = railFilters(live, stories, gaps);
    const active = [...filters.stories, ...filters.layers, ...filters.gaps].find((f) => f.key === state.screenFilter) || filters.all;
    const main = h("div", { class: "b2-main" }, active.story ? storyGallery(active, gaps) : screenGroups(active.items, gaps),
      active.items.length ? null : empty(t("uiux.no_matching_screens", "No screens match.")),
      PMO.openOnly() ? null : awayBlocks("uiux", all, (it) => PMO.row(it, { note: it.summary }), { cls: "b2-away" }));
    root.appendChild(h("div", { class: "b2-shell" }, screenRail(filters, active), main));
  }
  function uiux(root) {
    const all = ofKind("screen"), stories = ofKind("story"), live = all.filter((it) => !isAway(it) && !(PMO.openOnly() && isClosed(it.status)));
    if (richScreens(all, stories)) { layeredScreens(root, all, live, stories); return; }
    if (!all.length) { root.appendChild(empty(t("empty.uiux", "No screen is kept yet. A screen is what a person sees in one place, with its pictures and the options that were tried."))); return; }
    root.appendChild(h("div", { class: "screens" }, openFirst(live).map(card)));
    if (!PMO.openOnly()) { add(root, awayBlocks("uiux", all, (it) => PMO.row(it, { note: it.summary }))); }
  }

  Object.assign(PMO.panels, {
    decisions: { render: decisions, contents: () => t("field.feature_groups", "Feature groups") },
    designs: { render: designs, contents: () => t("field.feature_groups", "Feature groups") },
    uiux: { render: uiux, contents: () => t("contents.screens", "Screens") },
  });
})();
