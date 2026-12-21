package cli

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
)

func (c *call) parseFind() (engine.FindRequest, error) {
	var q engine.FindRequest
	var kinds stringList
	var limit textFlag
	c.flags()
	c.fs.Var(&kinds, "kind", "keep items of this kind")
	c.fs.StringVar(&q.In, "in", "", "keep the descendants of this item")
	c.fs.Var(&limit, "limit", "the most hits to print; 20 when it is not given")
	c.fs.BoolVar(&q.Whole, "whole", false, "print all matching hits instead of the default 20")
	pos, err := c.parse()
	if err != nil {
		return q, err
	}
	if q.Whole && limit.set {
		return q, usageErr("find: give only one of --limit and --whole")
	}
	if err := c.need(pos, 1, -1, "<text>"); err != nil {
		return q, err
	}
	q.Kinds = kinds
	q.Refs = c.refs
	if err := c.engine().CheckKinds(q.Kinds); err != nil {
		return q, err
	}
	q.Text = strings.Join(pos, " ")
	if limit.set {
		if q.Limit, err = parseRequiredLimit(limit.val); err != nil {
			return q, err
		}
	}
	return q, nil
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
	if len(hits) < total && !q.Whole && q.Limit == 0 {
		_, _ = fmt.Fprintf(c.env.Stderr, "pmo: showing %d of %d (--whole prints all)\n", len(hits), total)
	} else {
		c.noteCut(len(hits), total)
	}
	if c.json {
		return c.printJSON(hits)
	}
	for _, h := range hits {
		c.printf("%s\n  %s\n", engine.Cols(c.ref(h.ID), h.Kind, c.body(h.Title), c.replacedNote(h.Replaced)), h.Snippet)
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
	return parseRequiredLimit(s)
}

func parseRequiredLimit(s string) (int, error) {
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 {
		return 0, usageErr("--limit takes a number of 1 or more, not %q", s)
	}
	return n, nil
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
	if err := c.validateCut(o); err != nil {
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
	if err := c.printFew(o, summaryFew, func(f *engine.Few) string { return s.TextFew(c.p, c.refs, f) }); err != nil {
		return err
	}
	c.emitSummaryHint(s)
	return nil
}

func (c *call) emitSummaryHint(s *engine.Summary) {
	// The first line counts the whole project, or the one module that --in names.
	if len(s.Scopes) > 0 && s.Scopes[0].Unplanned > 0 {
		sc := s.Scopes[0]
		c.emitHint(fmt.Sprintf("%d unplanned open — run %s", sc.Unplanned, sc.UnplannedCommand(c.refs)))
		return
	}
	c.emitHint(`spotted a gap? log it with pmo add bug|issue|feature "<title>"; pmo help terms tells them apart`)
}
