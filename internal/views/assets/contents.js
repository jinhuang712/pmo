// The contents on the left of a long panel: its groups, and the items of the group that is being read. It follows the reader, and a press goes there.
(function () {
  "use strict";
  const { h } = PMO;
  // HEAD is the height of a group's name, which lies over the top of the list. After a press the line that was pressed stays marked for QUIET_MS, also where the list ends before it can reach the top.
  const mid = document.getElementById("mid"), HEAD = 60, QUIET_MS = 250;
  let side = null, lines = [], quiet = 0, waits = false;

  function reveal(box, button) {
    const at = button.getBoundingClientRect(), room = box.getBoundingClientRect();
    if (at.bottom > room.bottom) { box.scrollTop += at.bottom - room.bottom + HEAD; }
    if (at.top < room.top) { box.scrollTop += at.top - room.top - HEAD; }
  }
  // Marks one line and shows the items of its group only. They scroll in their own room, so that every group stays in sight.
  function mark(line) {
    lines.forEach((l) => { l.button.removeAttribute("aria-current"); l.group.part.hidden = l.group !== line.group; });
    line.button.setAttribute("aria-current", "location");
    if (line.item) { reveal(line.group.part, line.button); } else { line.group.part.scrollTop = 0; }
    reveal(side, line.button);
  }
  function follow() {
    waits = false;
    if (!side || !side.offsetParent || performance.now() < quiet) { return; }
    const edge = mid.getBoundingClientRect().top + HEAD;
    mark(lines.findLast((l) => l.item && l.item.getBoundingClientRect().top <= edge) || lines[0]);
  }
  function soon() { if (!waits) { waits = true; requestAnimationFrame(follow); } }
  function addLine(group, name, target, item) {
    const l = { group, item, button: h("button", { class: "toc" + (item ? " toc-item" : " toc-top"), type: "button", onclick: () => { quiet = performance.now() + QUIET_MS; target.scrollIntoView({ block: "start" }); mark(l); } }, name) };
    // A name that is too long for its line fades out, so the whole name shows under the pointer.
    if (item) { l.button.title = l.button.textContent; }
    lines.push(l);
    return l.button;
  }
  // label: what the groups are. groups: name, count, section, and items, each with its name and its place in the panel. body: the panel itself.
  function contents(label, groups, body) {
    lines = [];
    side = h("nav", { class: "contents", "aria-label": "Contents" }, h("p", { class: "contents-label", text: label }), groups.map((g) => {
      const top = addLine(g, [h("span", null, g.name), h("span", { class: "ties-count", text: g.count })], g.section);
      g.part = h("div", { class: "contents-part", hidden: "" }, g.items.map((i) => addLine(g, h("span", { class: "toc-name" }, i.name), i.place, i.place)));
      return [top, g.part];
    }));
    soon();
    return h("div", { class: "with-contents" }, side, h("div", { class: "contents-body" }, body));
  }

  mid.addEventListener("scroll", soon, { passive: true });
  window.addEventListener("resize", soon);
  PMO.contents = contents;
})();
