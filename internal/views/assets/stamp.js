// An open page looks at its own file in a hidden frame, as fresh.js does. In that frame the page only says when it was written, and stops.
if (location.hash === "#stamp" && window.parent !== window) {
  window.parent.postMessage(document.querySelector("meta[name=pmo-page]").content, "*");
  window.stop();
}
