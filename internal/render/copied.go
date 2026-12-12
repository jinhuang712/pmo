package render

import (
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jinhuang712/pmo/internal/store"
)

// An agent copies text out of a written doc, where a reference [[id]] stands as the title of the item, as a link, in
// italics or, from an older pmo, as plain words. The functions here find such text in the body it was written from,
// so that a change to the body can start from what the agent read.

// TitleOf gives the title of an item by its ID, and whether there is such an item.
type TitleOf func(id string) (string, bool)

// Copied is a place in a body that a text copied from a doc stands for.
type Copied struct {
	// Start and End are the bytes of the body that the text stands for. Neither cuts a reference.
	Start, End int
	// Refs maps each written form that the text holds to the reference it was written from, such as
	// "[Push back](FEATURES.md#a48w8)" to "[[a48w8]]".
	Refs map[string]string
}

// Miss says how far a text that stands nowhere in a body follows it: Matched bytes of the text agree with the body
// from somewhere, and the body goes on at byte At with what the text does not have.
type Miss struct{ Matched, At int }

// piece is a part of a body: text as it stands, or a reference with the forms a doc may write it in.
type piece struct {
	start, end int
	lit        string
	ref        string
	labels     []string
}

// form is one way a doc writes a reference: a link, when a target follows the label, or the label alone.
type form struct {
	open, label, close string
	link               bool
}

func pieces(body string, title TitleOf) []piece {
	var out []piece
	last := 0
	for _, r := range store.RefSpans(body) {
		if r.Start > last {
			out = append(out, piece{start: last, end: r.Start, lit: body[last:r.Start]})
		}
		p := piece{start: r.Start, end: r.End, ref: body[r.Start:r.End]}
		if t, ok := title(r.ID); ok {
			p.labels = labels(t)
		}
		out = append(out, p)
		last = r.End
	}
	if last < len(body) {
		out = append(out, piece{start: last, end: len(body), lit: body[last:]})
	}
	return out
}

// labels are the ways a doc writes a title: as typed, or with the backslashes that keep Markdown from acting on it.
func labels(title string) []string {
	out := []string{title}
	for _, l := range []string{asText(title), asLabel(title), escapeLabel(title)} {
		if !slices.Contains(out, l) {
			out = append(out, l)
		}
	}
	return out
}

// forms are the ways a doc writes the reference: as a link, in italics, with its ID as pmo 0.1.5 and before wrote a
// title with no link, and as plain words. Plain words come last, so that a longer form is tried first.
func (p piece) forms() []form {
	out := []form{{label: p.ref}}
	id := "`" + strings.TrimSuffix(strings.TrimPrefix(p.ref, "[["), "]]") + "`"
	for _, l := range p.labels {
		out = append(out, form{open: "[", label: l, close: "](", link: true}, form{open: "*", label: l, close: "*"},
			form{label: l, close: " (" + id + ")"}, form{label: l})
	}
	return out
}

// take is how many bytes at the start of s the form stands for, or -1.
func (f form) take(s string) int {
	head := f.open + f.label + f.close
	if !strings.HasPrefix(s, head) {
		return -1
	}
	if !f.link {
		return len(head)
	}
	end := strings.IndexAny(s[len(head):], ") \t\n")
	if end < 0 || s[len(head)+end] != ')' {
		return -1
	}
	return len(head) + end + 1
}

// FindCopied finds every place in body that old, copied from a written doc, stands for. A place starts and ends in
// the text of the body or on the edge of a reference, never inside one, so a change there touches only what old
// covers. When there is none, Miss says where old leaves the body.
func FindCopied(body, old string, title TitleOf) ([]Copied, Miss) {
	m := matcher{ps: pieces(body, title), old: old}
	var found []Copied
	for i, p := range m.ps {
		starts := len(p.lit)
		if p.ref != "" {
			starts = 1
		}
		for off := range starts {
			if w, ok := m.from(i, off, 0, nil); ok {
				w.Start = p.start + off
				found = append(found, w)
			}
		}
	}
	// a byte that agrees may be the first of two characters that differ
	for m.best > 0 && m.best < len(old) && !utf8.RuneStart(old[m.best]) {
		m.best, m.bestAt = m.best-1, m.bestAt-1
	}
	return found, Miss{Matched: m.best, At: m.bestAt}
}

type matcher struct {
	ps           []piece
	old          string
	best, bestAt int
}

func (m *matcher) reach(op, at int) {
	if op > m.best {
		m.best, m.bestAt = op, at
	}
}

// from matches old from byte op on, against the body from byte off of piece i on.
func (m *matcher) from(i, off, op int, refs map[string]string) (Copied, bool) {
	if i == len(m.ps) {
		m.reach(op, m.ps[i-1].end)
		return Copied{}, false
	}
	p := m.ps[i]
	if p.ref != "" {
		return m.fromRef(i, op, refs)
	}
	for ; off < len(p.lit) && op < len(m.old); off, op = off+1, op+1 {
		if p.lit[off] != m.old[op] {
			m.reach(op, p.start+off)
			return Copied{}, false
		}
	}
	if op == len(m.old) {
		return Copied{End: p.start + off, Refs: refs}, true
	}
	return m.from(i+1, 0, op, refs)
}

func (m *matcher) fromRef(i, op int, refs map[string]string) (Copied, bool) {
	p := m.ps[i]
	for _, f := range p.forms() {
		n := f.take(m.old[op:])
		if n < 0 {
			continue
		}
		next := withRef(refs, m.old[op:op+n], p.ref)
		if op+n == len(m.old) {
			return Copied{End: p.end, Refs: next}, true
		}
		if w, ok := m.from(i+1, 0, op+n, next); ok {
			return w, true
		}
	}
	m.reach(op, p.start)
	return Copied{}, false
}

func withRef(refs map[string]string, written, ref string) map[string]string {
	if written == ref {
		return refs
	}
	out := make(map[string]string, len(refs)+1)
	maps.Copy(out, refs)
	out[written] = ref
	return out
}

// docLink is a link that a doc writes to an item: its label and the ID that stands as the anchor of its target.
var docLink = regexp.MustCompile(`\[((?:[^\[\]\\]|\\.)+)\]\([^()\s]*#([\p{Ll}\p{Lo}0-9]+(?:-[\p{Ll}\p{Lo}0-9]+)*)\)`)

// Unwrite turns the written form of a reference in a text that goes into a body back into [[id]]: each link or
// italic form in refs, each title in plain words of refs that the text keeps as often as old held it, and every link
// whose anchor is the ID of an item and whose label is that item's title as a doc writes it. Any other text stays as
// it is: a title in plain words is a word like any other unless the text kept it where old had it.
func Unwrite(text, old string, refs map[string]string, title TitleOf) string {
	forms := make([]string, 0, len(refs))
	for w := range refs {
		forms = append(forms, w)
	}
	// the longest first, so that "[Push back](#a)" goes whole before the "Push back" inside it
	slices.SortFunc(forms, func(a, b string) int { return len(b) - len(a) })
	for _, w := range forms {
		marked := strings.HasPrefix(w, "[") || strings.HasPrefix(w, "*")
		if marked || strings.Count(text, w) == strings.Count(old, w) {
			text = strings.ReplaceAll(text, w, refs[w])
		}
	}
	return docLink.ReplaceAllStringFunc(text, func(link string) string {
		sub := docLink.FindStringSubmatch(link)
		if t, ok := title(sub[2]); ok && slices.Contains(labels(t), sub[1]) {
			return "[[" + sub[2] + "]]"
		}
		return link
	})
}
