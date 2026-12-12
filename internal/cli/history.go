package cli

import "github.com/jinhuang712/pmo/internal/engine"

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
	for _, l := range lines {
		if namesItem(l.Field) {
			c.refs.Mark()
		}
		c.printf("%s  %s  %s\n", l.Date, orDash(l.Commit), l.Change)
	}
	return nil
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
	from, to := "HEAD", ""
	if len(pos) > 0 {
		from = pos[0]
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
	case engine.FieldID, engine.FieldParent, engine.FieldLink, engine.FieldPlan:
		return true
	}
	return false
}
