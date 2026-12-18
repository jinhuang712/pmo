// The legend at the bottom of the page: every symbol that is on the page now, with what it means. It is read from the page, so it can neither miss a symbol nor name one that is not there.
(function () {
  "use strict";
  const { h, P, t, tk } = PMO;
  const bar = document.getElementById("legend");
  // What a symbol means where its own title names one item in place of the symbol.
  const WORDS = {
    ring: "part done", gate: "milestone", tag: "release", clip: "files", note: "note", discussion: "discussion", bug: "bug", todo: "todo", p9: "no priority", roadmap: "checkpoint", goals: "goal", eval: "eval", taskset: "taskset", features: "feature", story: "user story", tasks: "task",
    issues: "issue", decisions: "decision", designs: "design", uiux: "screen", docs: "doc", list: "list", board: "board", matrix: "matrix", "f-tree": "as a tree", "f-priority": "by priority", "f-objective": "by objective", "f-type": "by type", "f-status": "by status", "f-checkpoint": "by checkpoint", "f-effort": "by effort", "f-tag": "by tag", sort: "sort", clock: "by last change", letters: "by title", eye: "hide completed", "eye-off": "show completed", chevron: "fold", copy: "copy the ID",
  };
  // How far an item is, then how soon and what it is worth, then what it is, and last what a press does.
  const ORDER = P.statuses.map((s) => "s-" + s.name).concat(["recorded", "ring"], P.phases, P.priorities.map((p) => p.toLowerCase()), ["p9"], P.classes.concat(PMO.EVAL_TYPES).map((c) => "t-" + c), ["checkpoint"], Object.keys(WORDS));

  // A drawing inside another, such as the life of an item, has its names beside it, and so has one in a menu.
  // The arrow of a module shows only under the pointer, and it opens the module and folds nothing.
  function inSight(e) { return !e.closest("g, .menu, .mod-drill-arrow") && e.getClientRects().length > 0; }
  // The name of a stage comes before what the same drawing says of an eval.
  function isStage(sym, word) { return Number(sym.startsWith("s-") && word === tk("status", sym.slice(2), sym.slice(2).replace("-", " "))); }
  function entry([sym, { drawn, words }]) {
    const mark = sym === "checkpoint" ? h("span", { class: "twig-node", text: "#" }) : drawn.cloneNode(true);
    mark.removeAttribute("title");
    mark.removeAttribute("role");
    mark.setAttribute("aria-hidden", "true");
    return h("li", { class: "means", "data-means": sym }, mark, Array.from(words).toSorted((a, b) => isStage(sym, b) - isStage(sym, a)).join(t("list.sep", ", ")));
  }
  // One drawing may stand for two things: a full square is a feature that is verified and an eval that is met.
  function legend(root) {
    bar.setAttribute("aria-label", t("aria.legend", "What the symbols mean"));
    const found = new Map();
    root.querySelectorAll("[data-sym]").forEach((e) => {
      const sym = e.dataset.sym, word = WORDS[sym] ? t("legend." + sym, WORDS[sym]) : e.dataset.word;
      if (!word || (found.has(sym) && found.get(sym).words.has(word)) || !inSight(e)) { return; }
      if (!found.has(sym)) { found.set(sym, { drawn: e, words: new Set() }); }
      found.get(sym).words.add(word);
    });
    PMO.clear(bar);
    PMO.add(bar, Array.from(found).toSorted((a, b) => ORDER.indexOf(a[0]) - ORDER.indexOf(b[0])).map(entry));
    // A doc has one symbol, the one that copies its ID, and needs no legend.
    bar.hidden = found.size < 2;
    room();
  }
  // The list and the contents end where the legend starts.
  function room() { document.documentElement.style.setProperty("--legend", bar.offsetHeight + "px"); }

  window.addEventListener("resize", room);
  PMO.legend = legend;
})();
