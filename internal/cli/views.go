package cli

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jinhuang712/pmo/internal/engine"
	"github.com/jinhuang712/pmo/internal/views"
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
	hits, total, err := c.engine().FindTotal(q)
	if err != nil {
		return err
	}
	c.noteCut(len(hits), total)
	if c.json {
		if err := c.printJSON(hits); err != nil {
			return err
		}
		return nil
	}
	for _, h := range hits {
		c.printf("%s\n  %s\n", engine.Cols(c.ref(h.ID), h.Kind, h.Title), c.body(h.Snippet))
	}
	return nil
}

// noteCut tells on stderr that a limit cut the results.
func (c *call) noteCut(shown, total int) {
	if shown < total {
		_, _ = fmt.Fprintf(c.env.Stderr, "pmo: showing %d of %d\n", shown, total)
	}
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
		if err := c.printJSON(b); err != nil {
			return err
		}
		return nil
	}
	c.printf("%s", b.Text(c.refs))
	return nil
}

func boardCount(b *engine.Board) int {
	n := 0
	for _, blk := range b.Blocks {
		n += blk.Count
	}
	return n
}

func (c *call) summary() error {
	var in string
	var o cutOptions
	c.flags()
	c.fs.StringVar(&in, "in", "", "print this module only")
	c.fewFlags(&o)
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
		if err := c.printJSON(s); err != nil {
			return err
		}
		c.emitSummaryHint(s)
		return nil
	}
	err = c.printFew(o, summaryFew, func(f *views.Few) string { return s.TextFew(c.p, c.refs, f) })
	c.emitSummaryHint(s)
	return err
}

func (c *call) inbox() error {
	var in, sinceStr string
	var o cutOptions
	c.flags()
	c.fewFlags(&o)
	c.fs.StringVar(&in, "in", "", "keep items under this module only")
	c.fs.StringVar(&sinceStr, "since", "", "filter recent changes to a window, such as 7d or 48h")
	if err := c.parseNoArgs(); err != nil {
		return err
	}
	since, err := parseSince(sinceStr)
	if err != nil {
		return err
	}
	ib, err := c.engine().Inbox(engine.InboxRequest{In: in, Since: since, SinceLabel: sinceStr})
	if err != nil {
		return err
	}
	if c.json {
		if err := c.printJSON(ib); err != nil {
			return err
		}
		c.emitInboxHint()
		return nil
	}
	err = c.printFew(o, inboxFew, func(f *views.Few) string { return ib.TextFew(c.refs, f) })
	c.emitInboxHint()
	return err
}

func parseSince(raw string) (time.Duration, error) {
	if raw == "" {
		return 0, nil
	}
	if daysStr, ok := strings.CutSuffix(raw, "d"); ok {
		days, err := strconv.Atoi(daysStr)
		if err != nil || days < 1 {
			return 0, usageErr("--since takes a positive duration such as 7d or 48h, not %q", raw)
		}
		return time.Duration(days) * 24 * time.Hour, nil
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		return 0, usageErr("--since takes a positive duration such as 7d or 48h, not %q", raw)
	}
	return d, nil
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
	c.printf("%s", m.Text(c.refs))
	return nil
}
