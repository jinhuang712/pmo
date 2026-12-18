// A small Markdown renderer that builds nodes and never markup.
(function () {
  "use strict";
  const { h, byId, hashFor, dated, t } = PMO;
  // The pictures that the text being drawn may show, by the address it gives them. SHORT is the longest code that is kept on one line.
  let pictures = {};
  const SHORT = 30, IMAGE = /^\[?!\[([^\]]*)\]\(([^)\s]+)\)(?:\]\(([^)\s]+)\))?$/;
  const INLINE = /(`+[^`]+`+|\[!\[[^\]\n]*\]\([^)\s]+\)\]\([^)\s]+\)|!\[[^\]\n]*\]\([^)\s]+\)|\[\[[\p{Ll}\p{Lo}0-9]+(?:-[\p{Ll}\p{Lo}0-9]+)*\]\]|\[[^\]\n]+\]\([^)\s]+\)|\*\*[^*\n]+\*\*|(?<![A-Za-z0-9])__[^_\n]+__(?![A-Za-z0-9])|\*[^*\n]+\*|(?<![A-Za-z0-9])_[^_\n]+_(?![A-Za-z0-9])|\x3cimg\s[^>\n]*>|<br\s*\/?>|<a\s[^>\n]*>[^\n]*?<\/a>|<(?:sub|sup|kbd|b|i|strong|em|u|s|small|mark)>[^\n]*?<\/(?:sub|sup|kbd|b|i|strong|em|u|s|small|mark)>)/u;
  const FENCE = /^ {0,3}(`{3,}|~{3,})(.*)$/, HEADING = /^(#{1,6})\s+(.*?)\s*#*\s*$/, RULE = /^ {0,3}([-*_])( ?\1){2,}\s*$/;
  // A doc that is also read on a code host may carry HTML. A tag on these short lists is drawn, as a node like all else, with the attributes named here.
  // Any other tag stays text, and so does a listed tag with any other attribute, so that nothing in the store can become code.
  const WRAPS = ["sub", "sup", "kbd", "b", "i", "strong", "em", "u", "s", "small", "mark"], BOXES = ["div", "p", "center", "details", "summary"];
  const ATTRS = { div: ["align"], p: ["align"], details: ["open"], img: ["src", "alt", "width", "height", "align"], a: ["href"] };
  const BOX = new RegExp("^ {0,3}<(" + BOXES.join("|") + ")((?:\\s[^>]*)?)>"), ATTR = /\s+([a-zA-Z-]+)(?:\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+)))?/y, COMMENT = /^\s*<!--.*-->\s*$/;
  const QUOTE = /^\s*>/, ITEM = /^\s*([-*+]|\d+[.)])\s+/, TABLE_RULE = /^\s*\|?\s*:?-+:?\s*(\|\s*:?-+:?\s*)*\|?\s*$/;

  // said: the text before the reference. A sentence often names the kind itself, as "decision [[one-level]]" does.
  function rawKindName(it) {
    const top = it.kind === "feature" && !(byId[it.parent] && byId[it.parent].kind === "feature");
    if (top && (PMO.kids[it.id] || []).some((k) => k.kind === "feature")) { return "feature group"; }
    return it.kind;
  }
  function kindBefore(it, said) {
    const name = PMO.kindName(it), raw = rawKindName(it);
    const hasWord = (w) => new RegExp("(^|[^\\p{L}\\p{N}])(" + w.replace(/[.*+?^${}()|[\]\\]/g, "\\$&").replace(" ", "|") + ")s?[^\\p{L}\\p{N}]*$", "iu").test(said);
    return PMO.inPlan(it) && !hasWord(raw) && !hasWord(name) ? h("span", { class: "kind", text: name + " " }) : null;
  }
  function ref(id, said) {
    const it = byId[id];
    return it ? h("span", null, kindBefore(it, said), h("a", { class: "ref", href: hashFor({ id: it.id }), "data-peek": it.id }, it.status ? PMO.markOf(it) : null, PMO.ticks(it.title))) : h("code", { text: t("ref.missing", "{id} (missing)", { id }) });
  }
  // A picture that the page holds is drawn. Any other is named, since the page loads nothing.
  function image([, alt, src, href]) {
    if (pictures[src]) { return h("img", { class: "figure", src: PMO.DATA.pictures[pictures[src]], alt: alt }); }
    return href ? h("a", { class: "ref", href: href, text: alt, rel: "noopener" }) : h("em", { text: alt });
  }
  // The attributes of a tag by name, or null when one of them is not on the list of the tag.
  function attrs(tag, src) {
    const out = {}, allowed = ATTRS[tag] || [];
    let at = 0;
    for (ATTR.lastIndex = 0; at < src.length;) {
      const m = ATTR.exec(src);
      if (!m || allowed.indexOf(m[1].toLowerCase()) < 0) { return /^\s*\/?\s*$/.test(src.slice(at)) ? out : null; }
      out[m[1].toLowerCase()] = m[2] || m[3] || m[4] || "";
      at = ATTR.lastIndex;
    }
    return out;
  }
  // A picture in a tag is drawn like any other: one that the page holds is shown, and another is named by its words.
  function tagImage(a) {
    const width = /^\d+$/.test(a.width || "") ? a.width : null;
    if (pictures[a.src]) { return h("img", { class: "figure", src: PMO.DATA.pictures[pictures[a.src]], alt: a.alt || "", width }); }
    return a.alt ? h("em", { text: a.alt }) : null;
  }
  function tagPicture(src) {
    const m = /^\x3cimg(\s[^>]*)>$/.exec(src), a = m && attrs("img", m[1]);
    return a ? { node: tagImage(a) } : null;
  }
  function tagLink(src) {
    const m = /^<a(\s[^>]*)>(.*)<\/a>$/.exec(src), a = m && attrs("a", m[1]);
    return a && a.href ? { node: h("a", { class: "ref", href: a.href, rel: "noopener" }, inline(m[2])) } : null;
  }
  function tagWrap(src) {
    const m = /^<([a-z]+)>(.*)<\/\1>$/.exec(src);
    return m && WRAPS.indexOf(m[1]) >= 0 ? { node: h(m[1], null, inline(m[2])) } : null;
  }
  // A tag inside a line. What does not fit the lists comes back as the text it is.
  function tagged(src) {
    if (/^<br\s*\/?>$/.test(src)) { return h("br"); }
    const drawn = tagPicture(src) || tagLink(src) || tagWrap(src);
    return drawn ? drawn.node : src;
  }
  function code(text) { return h("code", { class: text.length > SHORT ? null : "is-short", text: text }); }
  function piece(src, said) {
    const pic = IMAGE.exec(src);
    if (pic) { return image(pic); }
    if (src[0] === "<") { return tagged(src); }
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
  // A bar with a backslash before it belongs to the text of its cell, also inside code.
  function cells(line) { return line.trim().replace(/^\|/, "").replace(/(?<!\\)\|$/, "").split(/(?<!\\)\|/).map((c) => c.trim().replaceAll("\\|", "|")); }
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
  function para(lines, i, frag, kind) {
    const text = [];
    const stops = (l) => !l.trim() || /^ {0,3}(`{3,}|~{3,}|#{1,6}\s|>)/.test(l) || ITEM.test(l);
    for (; i < lines.length && !stops(lines[i]); i++) { text.push(lines[i]); }
    const src = text.join(" "), premise = kind === "decision" && /^ {0,3}\*\*Premise\.\*\*\s+(\S.*)$/.exec(src);
    frag.appendChild(premise
      ? h("p", { class: "premise" }, h("strong", { text: t("why.premise", "Premise") }), " ", inline(premise[1]))
      : h("p", null, inline(src)));
    return i;
  }
  // The line on which a block in a tag ends: the one that closes the tag, with the same tag inside it counted. -1 when it is never closed.
  function boxEnd(lines, i, tag) {
    const open = new RegExp("<" + tag + "[\\s>]", "g"), close = new RegExp("</" + tag + ">", "g"), count = (l, re) => (l.match(re) || []).length;
    for (let end = i, depth = 0; end < lines.length; end++) {
      depth += count(lines[end], open) - count(lines[end], close);
      if (depth <= 0) { return end; }
    }
    return -1;
  }
  function boxNode(tag, a, inner) {
    const centred = tag === "center" || (a.align || "").toLowerCase() === "center";
    return h(tag === "center" ? "div" : tag, { class: centred ? "md-center" : null, open: "open" in a ? "" : null }, tag === "summary" ? inline(inner.trim()) : markdown(inner));
  }
  // A block in a tag, such as a div that centres what it holds: the lines up to the tag that closes it are drawn inside it.
  // One that is never closed, or that has text after its end, stays a paragraph of text.
  function box(lines, i, frag) {
    const m = BOX.exec(lines[i]), tag = m[1], a = attrs(tag, m[2]), end = boxEnd(lines, i, tag), close = "</" + tag + ">";
    const all = lines.slice(i, end + 1).join("\n").trim();
    if (!a || end < 0 || !all.endsWith(close)) { return para(lines, i, frag); }
    const inner = all.slice(m[0].trim().length, -close.length).split("\n").map((l) => l.trim()).join("\n");
    frag.appendChild(boxNode(tag, a, inner));
    return end + 1;
  }
  function reader(lines, i) {
    const line = lines[i];
    if (FENCE.test(line)) { return fence; }
    if (BOX.test(line)) { return box; }
    if (QUOTE.test(line)) { return quote; }
    if (ITEM.test(line)) { return list; }
    if (line.indexOf("|") >= 0 && i + 1 < lines.length && TABLE_RULE.test(lines[i + 1])) { return table; }
    return para;
  }
  // Nested blocks render without an item kind. Only a top-level paragraph
  // in a decision can label a premise.
  function markdown(src, kind) {
    const lines = src.replace(/\r\n/g, "\n").split("\n"), frag = document.createDocumentFragment();
    let i = 0;
    while (i < lines.length) {
      const m = HEADING.exec(lines[i]);
      if (m) { frag.appendChild(h("h" + Math.min(6, m[1].length + 2), null, inline(m[2]))); i++; }
      else if (RULE.test(lines[i])) { frag.appendChild(h("hr")); i++; }
      else if (!lines[i].trim() || COMMENT.test(lines[i])) { i++; }
      else { i = reader(lines, i)(lines, i, frag, kind); }
    }
    return frag;
  }

  // The body of an item.
  PMO.markdown = (it) => { pictures = it.pictures || {}; return markdown(it.body, it.kind); };
})();
