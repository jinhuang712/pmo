// A small Markdown renderer that builds nodes and never markup.
(function () {
  "use strict";
  const { h, byId, hashFor, dated } = PMO;
  // The pictures that the text being drawn may show, by the address it gives them. SHORT is the longest code that is kept on one line.
  let pictures = {};
  const SHORT = 30, IMAGE = /^\[?!\[([^\]]*)\]\(([^)\s]+)\)(?:\]\(([^)\s]+)\))?$/;
  const INLINE = /(`+[^`]+`+|\[!\[[^\]\n]*\]\([^)\s]+\)\]\([^)\s]+\)|!\[[^\]\n]*\]\([^)\s]+\)|\[\[[0-9a-z]+(?:-[0-9a-z]+)*\]\]|\[[^\]\n]+\]\([^)\s]+\)|\*\*[^*\n]+\*\*|(?<![A-Za-z0-9])__[^_\n]+__(?![A-Za-z0-9])|\*[^*\n]+\*|(?<![A-Za-z0-9])_[^_\n]+_(?![A-Za-z0-9]))/;
  const FENCE = /^ {0,3}(`{3,}|~{3,})(.*)$/, HEADING = /^(#{1,6})\s+(.*?)\s*#*\s*$/, RULE = /^ {0,3}([-*_])( ?\1){2,}\s*$/;
  const QUOTE = /^\s*>/, ITEM = /^\s*([-*+]|\d+[.)])\s+/, TABLE_RULE = /^\s*\|?\s*:?-+:?\s*(\|\s*:?-+:?\s*)*\|?\s*$/;

  // said: the text before the reference. A sentence often names the kind itself, as "decision [[one-level]]" does.
  function kindBefore(it, said) {
    const name = PMO.kindName(it);
    return PMO.inPlan(it) && !new RegExp("\\b(" + name.replace(" ", "|") + ")s?\\b[^a-z0-9]*$", "i").test(said) ? h("span", { class: "kind", text: name + " " }) : null;
  }
  function ref(id, said) {
    const it = byId[id];
    return it ? h("span", null, kindBefore(it, said), h("a", { class: "ref", href: hashFor({ id: it.id }), "data-peek": it.id }, it.status ? PMO.markOf(it) : null, PMO.ticks(it.title))) : h("code", { text: id + " (missing)" });
  }
  // A picture that the page holds is drawn. Any other is named, since the page loads nothing.
  function image([, alt, src, href]) {
    if (pictures[src]) { return h("img", { class: "figure", src: PMO.DATA.pictures[pictures[src]], alt: alt }); }
    return href ? h("a", { class: "ref", href: href, text: alt, rel: "noopener" }) : h("em", { text: alt });
  }
  function code(text) { return h("code", { class: text.length > SHORT ? null : "is-short", text: text }); }
  function piece(src, said) {
    const pic = IMAGE.exec(src);
    if (pic) { return image(pic); }
    return words(src, said);
  }
  function words(src, said) {
    const m = /^\[([^\]]+)\]\(([^)\s]+)\)$/.exec(src);
    if (src[0] === "`") { return code(src.replace(/^`+|`+$/g, "")); }
    if (src.slice(0, 2) === "[[") { return ref(src.slice(2, -2), said); }
    if (m) { return h("a", { class: "ref", href: m[2], text: m[1], rel: "noopener" }); }
    if (src.slice(0, 2) === "**" || src.slice(0, 2) === "__") { return h("strong", null, inline(src.slice(2, -2))); }
    return h("em", null, inline(src.slice(1, -1)));
  }
  // split puts plain text at the even places and a marked piece at the odd ones.
  function part(s, i, all) {
    if (!s) { return null; }
    return i % 2 === 0 ? dated(s) : piece(s, all.slice(0, i).join(""));
  }
  function inline(src) { return src.split(INLINE).map(part).filter(Boolean); }
  function cells(line) { return line.trim().replace(/^\|/, "").replace(/\|$/, "").split("|").map((c) => c.trim()); }
  function indentOf(line) { return /^\s*/.exec(line)[0].length; }

  // Each block reader takes the lines and where it starts, adds its node to frag, and returns where it stopped.
  function fence(lines, i, frag) {
    const mark = FENCE.exec(lines[i])[1], body = [];
    const ends = (l) => l.trim().indexOf(mark) === 0 && l.trim().replace(new RegExp("^" + mark[0] + "+"), "") === "";
    for (i++; i < lines.length && !ends(lines[i]); i++) { body.push(lines[i]); }
    frag.appendChild(h("pre", null, h("code", { text: body.join("\n") })));
    return i + 1;
  }
  function quote(lines, i, frag) {
    const q = [];
    for (; i < lines.length && QUOTE.test(lines[i]); i++) { q.push(lines[i].replace(/^\s*> ?/, "")); }
    frag.appendChild(h("blockquote", null, markdown(q.join("\n"))));
    return i;
  }
  function table(lines, i, frag) {
    const top = cells(lines[i]), rows = [];
    for (i += 2; i < lines.length && lines[i].indexOf("|") >= 0 && lines[i].trim(); i++) { rows.push(cells(lines[i])); }
    frag.appendChild(h("table", null, h("thead", null, h("tr", null, top.map((c) => h("th", null, inline(c))))),
      h("tbody", null, rows.map((r) => h("tr", null, r.map((c) => h("td", null, inline(c))))))));
    return i;
  }
  // The lines under a list item that sit deeper than it are its own blocks.
  function nested(lines, i, indent, li) {
    const sub = [];
    for (; i < lines.length && lines[i].trim() && indentOf(lines[i]) > indent + 1; i++) { sub.push(lines[i].slice(indent + 2)); }
    li.appendChild(markdown(sub.join("\n")));
    return i;
  }
  function list(lines, i, frag) {
    const ul = h(/^\s*\d/.test(lines[i]) ? "ol" : "ul"), indent = indentOf(lines[i]);
    let li = null;
    while (i < lines.length) {
      const m = /^\s*(?:[-*+]|\d+[.)])\s+(.*)$/.exec(lines[i]), deeper = indentOf(lines[i]) > indent + 1;
      if (m && !deeper) { li = h("li", null, inline(m[1])); ul.appendChild(li); i++; }
      else if (lines[i].trim() && deeper && li) { i = nested(lines, i, indent, li); }
      else { break; }
    }
    frag.appendChild(ul);
    return i;
  }
  function para(lines, i, frag) {
    const text = [];
    const stops = (l) => !l.trim() || /^ {0,3}(`{3,}|~{3,}|#{1,6}\s|>)/.test(l) || ITEM.test(l);
    for (; i < lines.length && !stops(lines[i]); i++) { text.push(lines[i]); }
    frag.appendChild(h("p", null, inline(text.join(" "))));
    return i;
  }
  function reader(lines, i) {
    const line = lines[i];
    if (FENCE.test(line)) { return fence; }
    if (QUOTE.test(line)) { return quote; }
    if (ITEM.test(line)) { return list; }
    if (line.indexOf("|") >= 0 && i + 1 < lines.length && TABLE_RULE.test(lines[i + 1])) { return table; }
    return para;
  }
  function markdown(src) {
    const lines = src.replace(/\r\n/g, "\n").split("\n"), frag = document.createDocumentFragment();
    let i = 0;
    while (i < lines.length) {
      const m = HEADING.exec(lines[i]);
      if (m) { frag.appendChild(h("h" + Math.min(6, m[1].length + 2), null, inline(m[2]))); i++; }
      else if (RULE.test(lines[i])) { frag.appendChild(h("hr")); i++; }
      else if (!lines[i].trim()) { i++; }
      else { i = reader(lines, i)(lines, i, frag); }
    }
    return frag;
  }

  // The body of an item.
  PMO.markdown = (it) => { pictures = it.pictures || {}; return markdown(it.body); };
})();
