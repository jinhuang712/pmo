// pmo writes this file again whenever the project changes. A page that is open on this machine notices it and loads itself again, where the reader was.
// It looks when the reader comes back to it, and now and then while the reader works in another window beside it.
(function () {
  "use strict";
  const { h, folded } = PMO;
  const mid = document.getElementById("mid"), side = document.getElementById("side");
  const written = document.querySelector("meta[name=pmo-page]").content, file = location.href.split(/[?#]/)[0];
  const EVERY_MS = 5000, WAIT_MS = 3000;
  let frame = null;

  function look() {
    if (frame || document.hidden) { return; }
    frame = document.body.appendChild(h("iframe", { hidden: "", src: file + "?look#stamp" }));
    setTimeout(() => { frame.remove(); frame = null; }, WAIT_MS);
  }
  function hear(e) {
    if (!frame || e.source !== frame.contentWindow || typeof e.data !== "string" || e.data === written) { return; }
    history.replaceState({ folded: folded, mid: mid.scrollTop, side: side.scrollTop }, "");
    location.reload();
  }
  function comeBack(was) {
    if (!was || !was.folded) { return; }
    history.replaceState(null, "");
    Object.assign(folded, was.folded);
    PMO.redraw();
    mid.scrollTop = was.mid;
    side.scrollTop = was.side;
  }

  comeBack(history.state);
  if (location.protocol === "file:" && window.parent === window) {
    window.addEventListener("message", hear);
    window.addEventListener("focus", look);
    document.addEventListener("visibilitychange", look);
    setInterval(() => { if (!document.hasFocus()) { look(); } }, EVERY_MS);
  }
})();
