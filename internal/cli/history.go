package cli

import (
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
)

func (c *call) history() error {
	var limit string
	c.flags()
	c.fs.StringVar(&limit, "limit", "", "print at most this many changes")
	pos, err := c.parse()
	if err != nil {
		return err
	}
	if err := c.need(pos, 1, 1, "<id>"); err != nil {
		return err
	}
	n, err := parseLimit(limit)
	if err != nil {
		return err
	}
	lines, err := c.engine().History(pos[0])
	if err != nil {
		return err
	}
	if n > 0 && len(lines) > n {
		c.noteCut(n, len(lines))
		lines = lines[:n]
	}
	if c.json {
		return c.printJSON(lines)
	}
	for _, l := range foldHistory(lines) {
		if namesItem(l.Field) {
			c.refs.Mark()
		}
		c.printf("%s  %s  %s\n", l.Date, orDash(l.Commit), l.Change)
	}
	return nil
}

// foldHistory says on one line the links, plans and tags that one commit put in, or took out, of the same kind, such
// as "link + relates a, b", so that an item added with many links stays short to read. The JSON keeps one change each.
func foldHistory(lines []engine.HistoryLine) []engine.HistoryLine {
	var out []engine.HistoryLine
	for _, l := range lines {
		if n := len(out); n > 0 && foldsInto(out[n-1], l) {
			out[n-1].Change += ", " + foldedValue(l)
			continue
		}
		out = append(out, l)
	}
	return out
}

// foldsInto reports whether l says the same kind of change as last, in the same commit, so that it can join it.
func foldsInto(last, l engine.HistoryLine) bool {
	if last.Date != l.Date || last.Commit != l.Commit || last.Field != l.Field || (last.To == "") != (l.To == "") {
		return false
	}
	switch l.Field {
	case engine.FieldLink:
		return linkType(last) == linkType(l)
	case engine.FieldPlan, engine.FieldTag, engine.FieldScope, engine.FieldOn:
		return true
	}
	return false
}

// linkType is the type of the link that a change of a link puts in or takes out.
func linkType(l engine.HistoryLine) string {
	t, _, _ := strings.Cut(l.To+l.From, " ")
	return t
}

// foldedValue is what a change adds to the line it is folded into: the other item, or the tag.
func foldedValue(l engine.HistoryLine) string {
	v := l.To + l.From
	if l.Field == engine.FieldLink {
		_, v, _ = strings.Cut(v, " ")
	}
	return v
}

func (c *call) diff() error {
	c.flags()
	pos, err := c.parse()
	if err != nil {
		return err
	}
	if err := c.need(pos, 0, 2, "[<from>] [<to>]"); err != nil {
		return err
	}
	var from *string
	var to string
	if len(pos) > 0 {
		from = &pos[0]
	}
	if len(pos) > 1 {
		to = pos[1]
	}
	lines, err := c.engine().Diff(from, to)
	if err != nil {
		return err
	}
	if c.json {
		return c.printJSON(lines)
	}
	for _, l := range lines {
		c.printDiffLine(l)
	}
	return nil
}

// printDiffLine prints an item added or removed with its kind and title, and any other change in words.
func (c *call) printDiffLine(l engine.DiffLine) {
	switch {
	case l.Field != engine.FieldItem:
		c.printf("~ %s  %s\n", c.ref(l.ID), l.Change)
	case l.To != "":
		c.printf("+ %s  %s  %s\n", c.ref(l.ID), l.Kind, l.Title)
	default:
		c.printf("- %s  %s  %s\n", c.ref(l.ID), l.Kind, l.Title)
	}
}

// namesItem reports whether a change of this field names another item by its ID: a new ID, a parent, a link or a plan.
func namesItem(field string) bool {
	switch field {
	case engine.FieldID, engine.FieldParent, engine.FieldLink, engine.FieldPlan, engine.FieldMerge, engine.FieldLinkResult:
		return true
	}
	return false
}
