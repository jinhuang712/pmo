package cli

import (
	"strconv"
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
)

func (c *call) parseFind() (engine.FindRequest, error) {
	var q engine.FindRequest
	var kinds stringList
	var limit string
	c.flags()
	c.fs.Var(&kinds, "kind", "keep items of this kind")
	c.fs.StringVar(&q.In, "in", "", "keep the descendants of this item")
	c.fs.StringVar(&limit, "limit", "", "the most hits to print; 20 when it is not given")
	pos, err := c.parse()
	if err != nil {
		return q, err
	}
	if err := c.need(pos, 1, -1, "<text>"); err != nil {
		return q, err
	}
	q.Kinds = kinds
	if err := c.engine().CheckKinds(q.Kinds); err != nil {
		return q, err
	}
	q.Text = strings.Join(pos, " ")
	q.Limit, err = parseLimit(limit)
	return q, err
}

func (c *call) find() error {
	q, err := c.parseFind()
	if err != nil {
		return err
	}
	hits, err := c.engine().Find(q)
	if err != nil {
		return err
	}
	if c.json {
		return c.printJSON(hits)
	}
	for _, h := range hits {
		c.printf("%s  %s  %s\n  %s\n", h.ID, h.Kind, h.Title, h.Snippet)
	}
	return nil
}

func parseLimit(s string) (int, error) {
	if s == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 {
		return 0, usageErr("--limit takes a number of 1 or more, not %q", s)
	}
	return n, nil
}

func (c *call) board() error {
	var q engine.BoardRequest
	c.flags()
	c.fs.StringVar(&q.In, "in", "", "keep the descendants of this item")
	c.fs.StringVar(&q.By, "by", "", "split each block by "+strings.Join(engine.ByFields, ", "))
	c.fs.BoolVar(&q.All, "all", false, "also print the statuses that an item is done with")
	pos, err := c.parse()
	if err != nil {
		return err
	}
	q.Kinds = pos
	b, err := c.engine().Board(q)
	if err != nil {
		return err
	}
	if c.json {
		return c.printJSON(b)
	}
	c.printf("%s", b.Text())
	return nil
}

func (c *call) summary() error {
	var in string
	c.flags()
	c.fs.StringVar(&in, "in", "", "print this module only")
	pos, err := c.parse()
	if err != nil {
		return err
	}
	if err := c.need(pos, 0, 0, "no arguments"); err != nil {
		return err
	}
	s, err := c.engine().Summary(in)
	if err != nil {
		return err
	}
	if c.json {
		return c.printJSON(s)
	}
	c.printf("%s", s.Text(c.p))
	return nil
}

func (c *call) matrix() error {
	var in string
	c.flags()
	c.fs.StringVar(&in, "in", "", "keep the descendants of this item")
	pos, err := c.parse()
	if err != nil {
		return err
	}
	if err := c.need(pos, 0, 0, "no arguments"); err != nil {
		return err
	}
	m, err := c.engine().Matrix(in)
	if err != nil {
		return err
	}
	if c.json {
		return c.printJSON(m)
	}
	c.printf("%s", m.Text())
	return nil
}
