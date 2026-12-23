package cli

import (
	"reflect"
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
	var kinds, tags, ins, sorts, by stringList
	var limit string
	var o cutOptions
	c.flags()
	c.cutFlags(&o)
	c.fs.Var(&ins, "module", "the same as --in")
	c.fs.StringVar(&limit, "limit", "", "print at most this many items; --count ignores it")
	queries := c.queryFlags("keep the items that the relations lead to from --from, in the order a walk reaches them, nearest first")
	fields := c.fieldFilterFlags()
	c.fs.Var(&kinds, "kind", "keep items of this kind")
	c.fs.Var(&tags, "tag", "keep items with this tag, :none for no tag or :any for any")
	c.fs.StringVar(&q.For, "for", "", "keep items matching this path prefix (plus global items)")
	c.fs.Var(&ins, "in", "keep the descendants of this item; a comma separates several")
	c.fs.BoolVar(&q.Open, "open", false, "keep the items that are not done and not put away")
	c.fs.Var(&sorts, "sort", sortUsage)
	c.fs.Var(&by, "by", byUsage)
	pickMode := c.listModeFlags(&q.Full)
	pos, err := c.parse()
	if err != nil {
		return err
	}
	if err := c.validateCut(o); err != nil {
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
	q.By, q.Derive, q.Walk = by, qs.derive, qs.walk
	if q.Sort, c.groupOrder, err = groupSort(sorts, by); err != nil {
		return err
	}
	if err := c.readListWords(&q, pos, kinds); err != nil {
		return err
	}
	kept, err := fields(&q.FieldFilter)
	if err != nil {
		return err
	}
	q.Tags, q.Facts = c.keyFilters(tags, qs.facts, kept)
	q.Full = q.Full || c.selectsBody()
	return c.runList(q, ins, mode, limit, o)
}

// groupSort takes the word count out of the words of --sort, which orders the groups of --by, and refuses it with no
// --by, where there are no groups to order.
func groupSort(sorts, by []string) ([]string, string, error) {
	if len(by) == 0 {
		return sorts, "", nil
	}
	rest, order, err := engine.SplitCountSort(sorts)
	if err != nil {
		return nil, "", usageErr("list: %v", err)
	}
	return rest, order, nil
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

type listOutput struct {
	mode granularity
	num  func(engine.Row) string
	cut  cutOptions
}

// runList reads the rows that q keeps, cuts them to the limit that the flag gave, and prints them.
func (c *call) runList(q engine.ListRequest, ins []string, mode granularity, limit string, o cutOptions) error {
	n, err := parseLimit(limit)
	if err != nil {
		return err
	}
	rows, err := c.listIn(q, ins)
	if err != nil {
		return err
	}
	if err := c.noteLeftOut(q, rows); err != nil {
		return err
	}
	if listsNotes(q.Facts) {
		c.emitNoteHint(rows)
	}
	if mode != granCount {
		rows = c.cut(rows, n)
	}
	num, err := c.numberColumn(numberAnchor(q.Walk))
	if err != nil {
		return err
	}
	out := listOutput{mode: mode, num: num, cut: o}
	if len(q.By) > 0 {
		return c.writeGrouped(rows, q.By, q.Sort, out)
	}
	return c.writeList(rows, out)
}

// noteLeftOut says on stderr why a walk from one start kept nothing.
func (c *call) noteLeftOut(q engine.ListRequest, rows []engine.Row) error {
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

func (c *call) writeList(rows []engine.Row, out listOutput) error {
	if c.json {
		if out.mode == granCount {
			return c.printJSON(countJSON{Count: len(rows)})
		}
		return c.printRowsJSON(rows, jsonKeys(reflect.TypeOf(rows)), "")
	}
	if out.mode == granCount {
		return c.printCut(out.cut, func(*cut) {
			c.printf("%d\n", len(rows))
		})
	}
	return c.printCut(out.cut, func(k *cut) {
		name := c.listNames(rows, out.mode)
		for i, r := range rows {
			k.mark(r.ID, r.Title, c.refs)
			c.writeListRow(r, name(i), out.mode, out.num, "")
		}
	})
}

// writeListRow prints the line of a row, after indent, and under it its summary and body when the mode asks for them.
func (c *call) writeListRow(r engine.Row, name string, mode granularity, num func(engine.Row) string, indent string) {
	if mode == granTitles {
		c.printf("%s%s\n", indent, engine.Cols(c.ref(r.ID), name, c.replacedNote(r.Replaced), c.keyCols(r)))
		return
	}
	c.printf("%s%s\n", indent, engine.Cols(c.ref(r.ID), num(r), orDash(r.Status), orDash(r.Priority), r.Kind, name, c.replacedNote(r.Replaced), c.keyCols(r)))
	if (mode == granSummary || mode == granFull) && r.Summary != "" {
		c.printf("%s  %s\n", indent, r.Summary)
	}
	if mode == granFull && r.Body != "" {
		c.printf("\n%s\n\n", c.body(r.Body))
	}
}
