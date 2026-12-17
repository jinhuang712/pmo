// What stands under a checkpoint on the road, each sort in a box with an edge: what blocks it, its checks, what stands still, and the work it delivers.
(function () {
  "use strict";
  const { out, isOpen, isAway, t } = PMO;
  const { row, block, awayBlocks, icon, statusIcon, kindName, kindMany } = PMO;
  // The kinds of work in the order of their boxes. A kind that is not named here follows them, such as a decision.
  const WORK = ["feature", "story", "issue", "task"], STILL = new Set(["halted", "on-hold"]);

  function look(one, many, stops) { return { cls: "head-block" + (stops ? " st-halted" : ""), box: "block", one, many }; }
  function named(it) { return row(it, { kind: true }); }
  // A bug stands with the issues, as it does in their panel.
  function boxOf(it) { return it.kind === "bug" ? "issue" : it.kind; }
  // What is open comes first, the highest priority on top, and of what is done the latest.
  function inOrder(items) {
    const done = items.filter((it) => !isOpen(it));
    return PMO.ordered(items.filter(isOpen), ["priority"]).concat(PMO.ordered(done, ["changed"]));
  }
  // Every item that the checkpoint delivers is shown, as delivers one step names it, a decision among them, though only what progress counts is its work.
  function workBoxes(cp, items) {
    const kinds = Array.from(new Set(WORK.concat(items.map(boxOf))));
    return kinds.map((kind) => {
      const rows = inOrder(items.filter((it) => boxOf(it) === kind)).map((it) => row(it));
      return block(cp.id + ":" + kind, PMO.kindIcon({ kind }), rows, { cls: "head-block", box: "block is-work", one: kindName({ kind }), many: kindMany(kind) });
    });
  }
  function roadBoxes(cp) {
    const all = out(cp, "delivers"), here = all.filter((it) => !isAway(it)), still = (status) => here.filter((it) => it.status === status).map(named);
    return [
      block(cp.id + ":blockers", icon("issues"), PMO.blockers(cp).map(named), look(t("block.blocker", "blocker"), t("block.blockers", "blockers"), true)),
      PMO.goalBlocks(cp),
      block(cp.id + ":halted", statusIcon("halted"), still("halted"), look(t("block.halted", "halted"), "", true)),
      block(cp.id + ":on-hold", statusIcon("on-hold"), still("on-hold"), look(t("block.on_hold", "on hold"))),
      workBoxes(cp, here.filter((it) => !STILL.has(it.status))),
      awayBlocks(cp.id, all.filter(isAway), named, { cls: "head-block", box: "block" }),
    ];
  }

  Object.assign(PMO, { roadBoxes });
})();
