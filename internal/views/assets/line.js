// The line that opens the roadmap. A checkpoint is a solid square with its number, and a milestone is a small square held by brackets.
// Green is reached, ink is the checkpoint the project is at and the milestone it works towards, and pale is ahead.
(function () {
  "use strict";
  const { h, hashFor, isClosed } = PMO;
  // The checkpoint the project is at gets more of the line, since its progress and its name are read most.
  const NOW_ROOM = 1.45;

  function look(it, at) {
    if (isClosed(it.status)) { return " is-past"; }
    return it === at.here || it === at.next ? " is-aim" : "";
  }
  function node(cp, at) {
    const { fs, done } = PMO.progress(cp);
    return h("a", { class: "node" + look(cp, at), href: hashFor({ id: cp.id }), "data-peek": cp.id, "aria-label": cp.title + ", " + done + " of " + fs.length + " verified", text: cp.number });
  }
  function held(m, at) { return h("a", { class: "held" + look(m, at), href: hashFor({ id: m.id }), "data-peek": m.id, "aria-label": m.title + (isClosed(m.status) ? ", cleared" : ", not cleared yet") }, h("span", { class: "held-in" })); }
  // The line that leaves a checkpoint fills as its work is verified. The line that leaves a milestone is full once it is cleared,
  // and one that names what it waits for fills as those are reached.
  function way(it) {
    const waits = PMO.awaited(it), cleared = waits.all.length && !isClosed(it.status) ? waits.done / waits.all.length : Number(isClosed(it.status));
    const share = it.kind === "checkpoint" ? PMO.share(it) : cleared;
    return h("span", { class: "way-on" }, h("span", { class: "way-done", style: "width:" + share * 100 + "%" }));
  }
  function leg(it, at) {
    const gate = it.kind === "milestone", now = it === at.here, end = gate && it === at.last;
    return h("div", { class: "leg" + look(it, at) + (gate ? " is-gate" : "") + (end ? " is-end" : ""), style: now ? "flex-grow:" + NOW_ROOM : null },
      h("div", { class: "run" }, gate ? held(it, at) : node(it, at), end ? null : way(it)),
      h("a", { class: "leg-name", href: hashFor({ id: it.id }), "data-peek": it.id, tabindex: "-1" }, PMO.ticks(it.title)));
  }
  // road: the checkpoints and milestones in order. here: the checkpoint the project is at.
  function line(root, said, { road, here }) {
    const at = { here, next: road.find((it) => it.kind === "milestone" && !isClosed(it.status)), last: road[road.length - 1] };
    const el = root.appendChild(h("div", { class: "line", role: "group", "aria-label": said }, road.map((it) => leg(it, at)))), now = el.children[road.indexOf(at.here)];
    // A road too long for the screen scrolls, and starts at the place where the project is.
    if (now) { el.scrollLeft = now.offsetLeft - el.offsetWidth / 2; }
  }

  PMO.line = line;
})();
