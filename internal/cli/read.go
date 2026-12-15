package cli

import (
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
)

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

type granularity int

const (
	granDefault granularity = iota
	granCount
	granTitles
	granSummary
	granFull
)

func pickGranularity(cmd string, opts []struct {
	on   bool
	flag string
	mode granularity
},
) (granularity, error) {
	var picked []string
	out := granDefault
	for _, o := range opts {
		if o.on {
			picked = append(picked, o.flag)
			out = o.mode
		}
	}
	if len(picked) > 1 {
		return 0, usageErr("%s: give only one of %s", cmd, strings.Join(picked, ", "))
	}
	return out, nil
}

func (c *call) list() error {
	var q engine.ListRequest
	var kinds, statuses, priorities, classes, efforts, tags, ins, missing, sorts, by stringList
	var limit string
	c.flags()
	c.fs.Var(&ins, "module", "the same as --in")
	c.fs.StringVar(&limit, "limit", "", "print at most this many items; --count ignores it")
	queries := c.queryFlags("keep the items that the relations lead to from --from, in the order a walk reaches them, nearest first")
	fields := c.fieldFlags()
	c.fs.Var(&kinds, "kind", "keep items of this kind")
	c.fs.Var(&statuses, "status", "keep items with this status")
	c.fs.Var(&priorities, "priority", "keep items with this priority")
	c.fs.Var(&classes, "class", "keep items with this class")
	c.fs.Var(&efforts, "effort", "keep items with this effort")
	c.fs.Var(&tags, "tag", "keep items with this tag, :none for no tag or :any for any")
	c.fs.StringVar(&q.For, "for", "", "keep items matching this path prefix (plus global items)")
	c.fs.Var(&ins, "in", "keep the descendants of this item; a comma separates several")
	c.fs.StringVar(&q.Checkpoint, "checkpoint", "", "keep what this checkpoint delivers, in the order of its work")
	c.fs.BoolVar(&q.Subwork, "subwork", false, "with --checkpoint, add the subwork it covers through what it delivers, each after the item it comes through")
	c.fs.BoolVar(&q.Unplanned, "unplanned", false, "keep work items that no checkpoint delivers")
	c.fs.BoolVar(&q.Uncovered, "uncovered", false, "keep must-have features that carry no evidence")
	c.fs.BoolVar(&q.Open, "open", false, "keep the items that are not done and not put away")
	c.fs.Var(&missing, "missing", "keep items that lack this field: priority, class, effort, tags or proof")
	c.fs.Var(&sorts, "sort", sortUsage)
	c.fs.Var(&by, "by", byUsage)
	pickMode := c.listModeFlags(&q.Full)
	pos, err := c.parse()
	if err != nil {
		return err
	}
	mode, err := pickMode()
	if err != nil {
		return err
	}
	qs, err := queries()
	if err != nil {
		return err
	}
	q.Classes, q.Efforts, q.Missing, q.Sort, q.By = classes, efforts, missingFields(missing), sorts, by
	q.Derive, q.Walk = qs.derive, qs.walk
	q.Tags, q.Facts = c.keyFilters(tags, qs.facts, fields())
	q.Full = q.Full || c.selectsBody()
	if err := c.readListWords(&q, pos, kinds, statuses, priorities); err != nil {
		return err
	}
	return c.runList(q, ins, mode, limit)
}

// listsNotes says whether a list keeps items by their note, which is where an agent reads the notes.
func listsNotes(filters []engine.KeyFilter) bool {
	return slices.ContainsFunc(filters, func(f engine.KeyFilter) bool {
		return f.Name == "note" && !slices.Equal(f.Want, []string{engine.FactNone})
	})
}

// listModeFlags adds the flags that say how much of each item a list prints, and gives the granularity they pick
// once they are parsed. full is set by --full, which also asks the engine for the bodies.
func (c *call) listModeFlags(full *bool) func() (granularity, error) {
	var countOnly, titlesOnly, showSummary bool
	c.fs.BoolVar(&countOnly, "count", false, "print only the count of matched items")
	c.fs.BoolVar(&titlesOnly, "titles", false, "print only item IDs and titles")
	c.fs.BoolVar(&showSummary, "summary", false, "print the summary under each item")
	c.fs.BoolVar(full, "full", false, "print summary and body under each item")
	return func() (granularity, error) {
		return pickGranularity("list", []struct {
			on   bool
			flag string
			mode granularity
		}{
			{countOnly, "--count", granCount},
			{titlesOnly, "--titles", granTitles},
			{showSummary, "--summary", granSummary},
			{*full, "--full", granFull},
		})
	}
}

// runList reads the rows that q keeps, cuts them to the limit that the flag gave, and prints them.
func (c *call) runList(q engine.ListRequest, ins []string, mode granularity, limit string) error {
	n, err := parseLimit(limit)
	if err != nil {
		return err
	}
	rows, err := c.listIn(q, ins)
	if err != nil {
		return err
	}
	if err := c.noteLeftOut(q, ins, rows); err != nil {
		return err
	}
	if listsNotes(q.Facts) {
		c.emitNoteHint()
	}
	if mode != granCount {
		rows = c.cut(rows, n)
	}
	num, err := c.numberColumn(numberAnchor(q.Checkpoint, q.Walk))
	if err != nil {
		return err
	}
	if len(q.By) > 0 {
		return c.writeGrouped(rows, q.By, mode, num)
	}
	return c.writeList(rows, mode, num)
}

// noteLeftOut says on stderr what a list leaves out and why: why the work of a checkpoint or a walk from one start
// kept nothing, and what a list of road work leaves out as no work of its own.
func (c *call) noteLeftOut(q engine.ListRequest, ins []string, rows []engine.Row) error {
	if len(rows) == 0 && q.Checkpoint != "" {
		if err := c.noteEmptyWork(q); err != nil {
			return err
		}
	}
	if err := c.noteNoWork(q, ins); err != nil {
		return err
	}
	if len(rows) == 0 {
		return c.noteEmptyWalk(q.Walk)
	}
	return nil
}

// cut keeps the first n rows, where n is 0 for no limit, and says on stderr that it cut some.
func (c *call) cut(rows []engine.Row, n int) []engine.Row {
	if n <= 0 || len(rows) <= n {
		return rows
	}
	c.noteCut(n, len(rows))
	return rows[:n]
}

func (c *call) writeList(rows []engine.Row, mode granularity, num func(engine.Row) string) error {
	if c.json {
		if mode == granCount {
			if err := c.printJSON(countJSON{Count: len(rows)}); err != nil {
				return err
			}
			return nil
		}
		if err := c.printJSON(rows); err != nil {
			return err
		}
		return nil
	}
	if mode == granCount {
		c.printf("%d\n", len(rows))
		return nil
	}
	titles := map[string]string{}
	for _, r := range rows {
		c.writeListRow(r, mode, num, c.subworkColumn(titles, r), "")
	}
	return nil
}

// writeListRow prints the line of a row, after indent, and under it its summary and body when the mode asks for them.
func (c *call) writeListRow(r engine.Row, mode granularity, num func(engine.Row) string, subwork, indent string) {
	if mode == granTitles {
		c.printf("%s%s\n", indent, engine.Cols(c.ref(r.ID), r.Title, subwork, c.replacedNote(r.Replaced), c.keyCols(r)))
		return
	}
	c.printf("%s%s\n", indent, engine.Cols(c.ref(r.ID), num(r), orDash(r.Status), orDash(r.Priority), r.Kind, r.Title, subwork, c.replacedNote(r.Replaced), c.keyCols(r)))
	if (mode == granSummary || mode == granFull) && r.Summary != "" {
		c.printf("%s  %s\n", indent, r.Summary)
	}
	if mode == granFull && r.Body != "" {
		c.printf("\n%s\n\n", c.body(r.Body))
	}
}
