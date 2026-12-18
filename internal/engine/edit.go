package engine

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/render"
	"github.com/jinhuang712/pmo/internal/store"
)

// Edit replaces the one place in the body of an item where Old stands with New. Its result is an Edited.
type Edit struct {
	Ref, Old, New string
}

// Edited is the item whose body was edited.
type Edited struct{ ID, Title, Kind string }

func (ed Edit) guarded() bool { return true }

func (ed Edit) apply(s *session, m *store.Model, x *index.Index) (outcome, error) {
	id, err := x.Resolve(ed.Ref)
	if err != nil {
		return nil, fail("%w", err)
	}
	it := m.Items[id]
	title, kind := it.Title, it.Kind
	if err := s.replaceOnce(it, m, x, ed.Old, ed.New); err != nil {
		return nil, err
	}
	return func(*index.Index) (any, error) { return Edited{ID: id, Title: title, Kind: kind}, nil }, nil
}

// replaceOnce replaces the one place in the body of an item where old stands. The references in the new
// text are checked and written with the full ID, as set --body does. Old may be copied from a written doc, where a
// reference stands as a link or a title: when it is not in the body as it is, it is looked for in that form.
func (s *session) replaceOnce(it *store.Item, m *store.Model, x *index.Index, old, text string) error {
	titleOf := func(id string) (string, bool) {
		if o := m.Items[id]; o != nil {
			return o.Title, true
		}
		return "", false
	}
	var start, end int
	var refs map[string]string
	switch n := strings.Count(it.Body, old); {
	case n == 0:
		c, err := findCopied(it, m, old, titleOf)
		if err != nil {
			return err
		}
		start, end, refs = c.Start, c.End, c.Refs
	case n > 1:
		return fail("the old text is in the body of %s %d times; give more of it, so that it stands in one place", it.ID, n)
	default:
		start = strings.Index(it.Body, old)
		end = start + len(old)
	}
	text, err := s.refs(x, it.ID, render.Unwrite(text, old, refs, titleOf))
	if err != nil {
		return err
	}
	it.Body = store.NormalizeBody(it.Body[:start] + text + it.Body[end:])
	return nil
}

// findCopied finds the one place in the body that old stands for as a doc writes it, or says where old leaves the body.
func findCopied(it *store.Item, m *store.Model, old string, titleOf render.TitleOf) (render.Copied, error) {
	found, miss := render.FindCopied(it.Body, old, titleOf)
	switch {
	case len(found) > 1:
		return render.Copied{}, fail("the old text is in the body of %s %d times, as a doc writes it; give more of it, so that it stands in one place", it.ID, len(found))
	case len(found) == 1:
		return found[0], nil
	case utf8.RuneCountInString(old[:miss.Matched]) < 2:
		return render.Copied{}, missed(fail("the old text is not in the body of %s", it.ID), it, m, old, titleOf)
	}
	return render.Copied{}, missed(fail("the old text is not in the body of %s: it follows the body up to %q, and then the body has %q where the old text has %q",
		it.ID, tail(old[:miss.Matched]), head(it.Body[miss.At:]), head(old[miss.Matched:])), it, m, old, titleOf)
}

// missed says where an old text that the body does not hold does stand, in place of where it leaves the body: after a
// heading, which no body holds, or in the bodies of other items, as they stand or as a doc writes them.
func missed(err error, it *store.Item, m *store.Model, old string, titleOf render.TitleOf) error {
	var says []string
	text := old
	heading, rest, ok := cutHeading(old)
	if ok {
		says = append(says, fmt.Sprintf("it starts with the heading %q, which is the title of a section and no part of "+
			"its body: leave it out (set <id> title= changes a title)", heading))
		text = rest
	}
	if holders := holdersOf(m, text, titleOf); text != "" && len(holders) > 0 {
		where := "the body of " + strings.Join(holders, ", ") + " holds it"
		if ok {
			where = "without the heading, " + where
		}
		says = append(says, where)
	}
	if len(says) == 0 {
		return err
	}
	return fail("the old text is not in the body of %s: %s", it.ID, strings.Join(says, "; "))
}

// maxHolders is how many items that hold an old text a message names.
const maxHolders = 3

// anchorLine is a line that a doc writes before the heading of a section, as its anchor.
var anchorLine = regexp.MustCompile(`^<a id="[^"]*"></a>$`)

// headingLine is the heading of a section as a doc writes it.
var headingLine = regexp.MustCompile(`^#{1,6}[ \t]+\S`)

// cutHeading takes from the start of a text copied from a doc the heading of a section, and the anchor and blank lines
// before it. It gives the heading and the text after it.
func cutHeading(text string) (heading, rest string, ok bool) {
	rest = text
	for {
		line, after, _ := strings.Cut(rest, "\n")
		switch {
		case strings.TrimSpace(line) == "" && after != "", anchorLine.MatchString(strings.TrimSpace(line)):
			rest = after
		case headingLine.MatchString(line):
			return strings.TrimSpace(line), strings.TrimLeft(after, "\n"), true
		default:
			return "", text, false
		}
	}
}

// holdersOf names the items whose body holds a text once or more, as it stands or as a doc writes it, in ID order: the
// first few, and how many more.
func holdersOf(m *store.Model, text string, titleOf render.TitleOf) []string {
	if text == "" {
		return nil
	}
	var out []string
	for _, id := range m.IDs() {
		body := m.Items[id].Body
		if body == "" {
			continue
		}
		if strings.Contains(body, text) {
			out = append(out, id)
		} else if found, _ := render.FindCopied(body, text, titleOf); len(found) > 0 {
			out = append(out, id)
		}
	}
	if len(out) > maxHolders {
		out = append(out[:maxHolders], fmt.Sprintf("%d more", len(out)-maxHolders))
	}
	return out
}

// quoted is how many characters of a text a message quotes on each side of the place where old leaves the body.
const quoted = 40

// head and tail are a short piece of each end of a text, for a message.
func head(s string) string {
	if r := []rune(s); len(r) > quoted {
		return string(r[:quoted]) + "…"
	}
	return s
}

func tail(s string) string {
	if r := []rune(s); len(r) > quoted {
		return "…" + string(r[len(r)-quoted:])
	}
	return s
}
