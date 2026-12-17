// The contents on the left of a panel: its groups, and the parts of the group that is being read. They follow the reader, and a press goes there.
(function () {
  "use strict";
  const { h, t } = PMO;
  // HEAD is how far under the top of the list a place still counts as reached. After a press the line that was pressed stays marked for QUIET_MS, also where the list ends before its place can reach the top.
  const mid = document.getElementById("mid"), HEAD = 50, QUIET_MS = 250, said = new WeakMap();
  // shown: the group whose parts are in sight, or the list itself where a panel has no contents.
  let side = null, lines = [], quiet = 0, waits = false, shown = null;

  // A panel names its places as it draws them. say: name, mark, count, done for one that is quiet, and sub for a part of the group before it.
  // A row of one line is no place of its own, since the contents would only repeat the list beside them.
  function place(e, say) { e.classList.add("place"); said.set(e, say); return e; }

  function reveal(box, button) {
    const at = button.getBoundingClientRect(), room = box.getBoundingClientRect();
    if (at.bottom > room.bottom) { box.scrollTop += at.bottom - room.bottom + HEAD; }
    if (at.top < room.top) { box.scrollTop += at.top - room.top - HEAD; }
  }
  // A name of the contents is written whole, over as many lines as it needs. Elsewhere only a text that is too long for its line fades out at its end.
  function fit() {
    const names = Array.from(mid.querySelectorAll(".fades")), long = names.map((n) => n.scrollWidth > n.clientWidth);
    names.forEach((n, i) => n.classList.toggle("is-long", long[i]));
  }
  // Marks one line and shows the parts of its group only. They scroll in their own room, so that every group stays in sight.
  function mark(line) {
    lines.forEach((l) => { l.button.removeAttribute("aria-current"); l.group.part.hidden = !!l.group.top && l.group !== line.group; });
    line.button.setAttribute("aria-current", "location");
    if (shown !== line.group) { shown = line.group; fit(); }
    if (line.sub) { reveal(line.group.part, line.button); } else { line.group.part.scrollTop = 0; }
    reveal(side, line.button);
  }
  // The draw calls it too, so that the page never shows without its mark. The line being read is the last one whose place has reached the top, and of places side by side the first.
  function follow() {
    waits = false;
    if (!side && shown !== mid) { shown = mid; fit(); }
    if (!side || !side.offsetParent || performance.now() < quiet) { return; }
    const tops = lines.map((l) => l.place.getBoundingClientRect().top), edge = mid.getBoundingClientRect().top + HEAD;
    mark(lines[tops.indexOf(tops.findLast((y) => y <= edge))] || lines[0]);
  }
  function soon() { if (!waits) { waits = true; requestAnimationFrame(follow); } }
  // A place that the end of the list keeps from the top lights up for a moment, so that the eye finds it.
  function goTo(line) {
    const { key, unfold } = said.get(line.place);
    if (unfold) {
      unfold.click();
      line = lines.find((next) => said.get(next.place).key === key);
      if (!line) { return; }
      line.button.focus({ preventScroll: true });
    }
    quiet = performance.now() + QUIET_MS;
    line.place.scrollIntoView({ block: "start" });
    mark(line);
    line.place.classList.remove("is-found");
    if (line.place.getBoundingClientRect().top > mid.getBoundingClientRect().top + HEAD) { requestAnimationFrame(() => line.place.classList.add("is-found")); }
  }
  function addLine(group, e) {
    const say = said.get(e), name = h("span", { class: "toc-name" }, say.name), line = { group, place: e, sub: say.sub };
    line.button = h("button", { class: "toc " + (say.sub ? "toc-item" : "toc-top") + (say.done ? " is-quiet" : ""), type: "button", title: name.textContent, onclick: () => goTo(line) },
      say.mark, name, say.count ? h("span", { class: "ties-count", text: say.count }) : null);
    lines.push(line);
    return line.button;
  }
  // A list that is scrolled fades at its top as it does at its end.
  function cutTop(e) { e.currentTarget.classList.toggle("is-cut", e.currentTarget.scrollTop > 0); }
  // Parts with no group before them are always shown.
  function groupsOf(places) {
    const groups = [];
    places.forEach((e) => {
      const { sub } = said.get(e);
      if (!sub || !groups.length) { groups.push({ top: null, part: h("div", { class: "contents-part", onscroll: cutTop }) }); }
      const group = groups[groups.length - 1], button = addLine(group, e);
      if (sub) { group.part.appendChild(button); } else { group.top = button; }
    });
    return groups;
  }
  // A panel that named no place, such as a board, keeps the whole width.
  function withContents(label, body) {
    const places = Array.from(body.querySelectorAll(".place"));
    side = shown = null;
    lines = [];
    quiet = 0;
    if (!places.length) { return body; }
    side = h("nav", { class: "contents", "aria-label": t("aria.contents", "Contents") }, h("p", { class: "contents-label", text: label }), groupsOf(places).map((g) => [g.top, g.part.firstChild ? g.part : null]));
    return h("div", { class: "with-contents" }, side, body);
  }

  mid.addEventListener("scroll", soon, { passive: true });
  window.addEventListener("resize", () => { shown = null; soon(); });
  Object.assign(PMO, { place, withContents, follow });
})();
