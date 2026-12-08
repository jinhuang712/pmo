// Sample items for what pmo does not hold yet: milestones, tasks, releases, and the states beside the main line of an item.
// They join the items of the store before the page reads them, and each carries the tag "sample".
window.PMO_PLAN = { note: "Sample data: the milestones, the tasks, the release, the types and efforts of features, the files, and every item with the tag sample. The times are real, from git." };
(function () {
  "use strict";
  const data = window.PMO_DATA, P = data.preset;
  const BLANK = { summary: "", status: "", priority: "", class: "", effort: "", tags: ["sample"], parent: "", module: "", number: "", path: "", body: "", links: [], was: [] };
  function item(kind, id, title, more) { return Object.assign({}, BLANK, { links: [] }, { kind, id, title }, more); }
  function find(id) { return data.items.find((it) => it.id === id); }

  // On hold and halted are open, since the item still counts as owed. Archived is closed.
  const closedAt = P.statuses.findIndex((s) => s.closed);
  P.statuses.splice(closedAt, 0, { name: "on-hold", closed: false, side: true }, { name: "halted", closed: false, side: true });
  P.statuses.push({ name: "archived", closed: true, side: true });
  P.kinds.push({ name: "milestone" }, { name: "release" });
  P.linkTypes.push({ name: "ships", inverse: "shipped-by" });

  // The types of a feature. One with no type is normal.
  P.classes = ["magical", "must-have", "good-to-have", "normal"];
  const TYPES = {
    magical: { "merge-by-item": "L", "docs-never-conflict": "M", designs: "L", "clear-references": "M", "rename-everywhere": "S" },
    "must-have": { "html-page": "XL", modules: "L", milestones: "M", releases: "M", "delivery-tasks": "S", "item-life": "M", "feature-types": "S", "item-times": "M", "pmo-plugin": "S", "one-text-file": "L", "add-item": "S", "change-item": "S", "show-item": "S" },
    "good-to-have": { "saved-queries": "M", "custom-preset": "XL", "checkpoint-phases": "S", "item-files": "M", "edit-body": "S", tags: "S" },
  };
  Object.keys(TYPES).forEach((type) => Object.keys(TYPES[type]).forEach((id) => { if (find(id)) { Object.assign(find(id), { class: type, effort: TYPES[type][id] }); } }));
  find("html-page").files = [
    { name: "road-a.jpg", src: "files/road-a.jpg" }, { name: "road-b.jpg", src: "files/road-b.jpg" }, { name: "road-c.jpg", src: "files/road-c.jpg" },
    { name: "BRIEF.md", size: "3 KB" }];
  // Times for the sample items, so that they read like the real ones.
  const DAY = 86400, START = 1796665900;
  function times(...moves) { return { added: START, changed: START + DAY / 2, moves: moves.map((m, i) => [m, START + i * DAY / 4]) }; }

  // A milestone stands on the road right after a checkpoint.
  function gate(after, milestone) { data.items.splice(data.items.indexOf(find(after)) + 1, 0, milestone); }
  gate("manages-itself", item("milestone", "poc", "POC", { status: "verified", summary: "one real project runs on it for a day" }));
  gate("views", item("milestone", "mvp", "MVP", { status: "agreed", summary: "the owner plans a project without opening a Markdown file" }));
  gate("others-can-use", item("milestone", "v1", "1.0", { status: "idea", summary: "someone else uses it without help" }));

  // from: the stage that an item beside the main line has left.
  function deliver(checkpoint, it) { data.items.push(it); find(checkpoint).links.push({ type: "delivers", target: it.id }); }
  deliver("docs-in-store", item("task", "e2e-real-project", "End-to-end run on a real project with modules", { status: "building", priority: "P1" }));
  deliver("docs-in-store", item("task", "eval-agent-cost", "Eval: what an agent spends to answer ten questions", { status: "agreed", priority: "P2" }));
  deliver("docs-in-store", item("task", "ci-stale-docs", "CI fails on a doc out of date", { status: "verified" }));
  deliver("views", item("task", "e2e-page-browsers", "End-to-end run of the page in Safari and Firefox", { status: "agreed", priority: "P2" }));
  deliver("others-can-use", item("task", "ci-linux", "CI on Linux and macOS", { status: "agreed", priority: "P1" }));
  deliver("others-can-use", item("feature", "homebrew-formula", "A Homebrew formula", { time: times("agreed", "on-hold"), status: "on-hold", from: "agreed", parent: "method", summary: "waits until the name is final" }));
  deliver("others-can-use", item("feature", "windows-build", "A Windows build", { time: times("agreed", "specced", "halted"), status: "halted", from: "specced", parent: "method", summary: "no machine to test it on" }));
  deliver("others-can-use", item("feature", "hosted-server", "A hosted server", { status: "not-planned", from: "idea", parent: "method", summary: "the store stays a file in the repository" }));
  deliver("store-works", item("feature", "first-id-scheme", "Random IDs", { status: "archived", from: "verified", parent: "method", summary: "replaced by IDs that people can read" }));
  data.items.push(item("release", "release-0-1-0", "v0.1.0", { links: [{ type: "ships", target: "store-works" }, { type: "ships", target: "manages-itself" }] }));
})();
