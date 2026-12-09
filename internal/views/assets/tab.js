// The icon of the tab: a milestone of the roadmap, light on a dark tile, so that it reads on a light and on a dark tab.
// It is drawn here, since the page may load no file, and the shape is the one in assets/favicon.svg of the repository.
(() => {
  const SIZE = 64, MARK = { w: 118, h: 100, part: 0.7 };
  const canvas = document.createElement("canvas"), g = canvas.getContext && canvas.getContext("2d");
  if (!g || !g.roundRect) { return; }
  canvas.width = canvas.height = SIZE;
  g.fillStyle = "#111113";
  g.beginPath(); g.roundRect(0, 0, SIZE, SIZE, SIZE * 0.22); g.fill();
  const k = SIZE * MARK.part / MARK.w;
  g.translate(SIZE / 2 - MARK.w / 2 * k, SIZE / 2 - MARK.h / 2 * k); g.scale(k, k);
  g.strokeStyle = g.fillStyle = "#EDEDEF"; g.lineWidth = 23; g.lineCap = g.lineJoin = "round";
  g.stroke(new Path2D("M35.5 11.5H11.5V88.5H35.5M82.5 11.5H106.5V88.5H82.5"));
  g.beginPath(); g.roundRect(39, 30, 40, 40, 10.8); g.fill();
  const link = document.createElement("link");
  link.setAttribute("rel", "icon"); link.setAttribute("href", canvas.toDataURL("image/png"));
  document.head.appendChild(link);
})();
