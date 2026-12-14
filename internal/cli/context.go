package cli

import (
	"fmt"
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
)

// readContexts reads the context of each item for show --context, every part whole when whole is set.
func (c *call) readContexts(items []*engine.Item, o cutOptions) error {
	for _, it := range items {
		ctx, err := c.engine().Context(engine.ContextRequest{Ref: it.ID, Whole: o.whole})
		if err != nil {
			return err
		}
		it.Context = &ctx
	}
	return nil
}

// printContext prints the context of an item: each part under its heading, "none" for a part with nothing, and what
// the parts left out with the command that prints them whole.
func (c *call) printContext(id string, x *engine.ItemContext) {
	c.printf("context:\n")
	c.part("work", len(x.Work), func() { c.work(x.Work) }, map[bool]string{true: "no checkpoint delivers it or an item above it"}[x.Unplanned])
	c.part("decisions", len(x.Decisions), func() { c.guides(x.Decisions, "shapes ") }, "")
	c.part("rules", len(x.Rules)+x.RulesForAll+x.ScopedUnread, func() { c.rules(x) }, "")
	c.part("waits on", len(x.Waits), func() { c.chains(x.Waits, "←") }, "")
	c.part("holds back", len(x.Holds), func() { c.chains(x.Holds, "→") }, "")
	c.part("checks", len(x.Checks), func() { c.checks(x.Checks) }, "")
	c.part("named in its text", len(x.Mentions), func() {
		for _, m := range x.Mentions {
			c.printf("    %s\n", c.ctxItem(m))
		}
	}, "")
	if len(x.Omitted) > 0 {
		left := make([]string, 0, len(x.Omitted))
		for _, o := range x.Omitted {
			left = append(left, fmt.Sprintf("%d %s", o.Count, o.Part))
		}
		c.printf("  left out: %s; pmo show %s --context --whole prints every part\n", strings.Join(left, ", "), c.named(id))
	}
}

// work prints each checkpoint that owns the item, with its phase and the item above that it delivers.
func (c *call) work(ws []engine.ContextWork) {
	for _, w := range ws {
		line := engine.Cols(c.ctxItem(w.Checkpoint), "phase "+w.Phase)
		if w.Via != "" {
			line = engine.Cols(line, "through "+c.named(w.Via))
		}
		c.printf("    %s\n", line)
	}
}

// rules prints the rules that bind the item, then how many are for all work and how many it could not match.
func (c *call) rules(x *engine.ItemContext) {
	c.guides(x.Rules, "")
	if x.RulesForAll > 0 {
		read := ": pmo tree design --full"
		if len(x.Scopes) > 0 {
			read = "; every rule that binds it: pmo tree design --for " + x.Scopes[0] + " --full"
		}
		c.printf("    and %s for all work%s\n", plural(x.RulesForAll, "rule", "rules"), read)
	}
	if x.ScopedUnread > 0 {
		c.printf("    and %s with a scope, unmatched since neither it nor an item above it has a scope: pmo tree design --for <path>\n",
			plural(x.ScopedUnread, "rule", "rules"))
	}
}

// checks prints each check with its source and whether it passed.
func (c *call) checks(ks []engine.ContextCheck) {
	for _, k := range ks {
		c.printf("    %s\n", engine.Cols(c.ctxItem(k.ContextItem), c.checkSource(k.Source), checkState(k)))
	}
}

// part prints a heading and its rows, or the heading with "none" and why when the part is empty.
func (c *call) part(head string, n int, rows func(), why string) {
	if n == 0 {
		c.printf("  %s: %s\n", head, engine.Cols("none", why))
		return
	}
	c.printf("  %s:\n", head)
	rows()
}

// guides prints decisions or rules, each with how it binds the item.
func (c *call) guides(gs []engine.ContextGuide, verb string) {
	for _, g := range gs {
		c.printf("    %s\n", engine.Cols(c.ctxItem(g.ContextItem), verb+c.via(g.Via)))
	}
}

// via names what a guide binds the item through: an item by its ID, or a scope or a module as it is.
func (c *call) via(v string) string {
	if strings.HasPrefix(v, "scope ") || strings.HasPrefix(v, "module ") {
		return v
	}
	return c.named(v)
}

// chains prints each chain of blocks links on one line, the nearest item first, with arrows in its direction.
func (c *call) chains(chains []engine.ContextChain, arrow string) {
	for _, ch := range chains {
		parts := make([]string, 0, len(ch.Items))
		for _, it := range ch.Items {
			parts = append(parts, c.ctxItem(it))
		}
		line := strings.Join(parts, "  "+arrow+"  ")
		switch {
		case ch.Loop:
			line += "  (a loop)"
		case ch.Cut:
			line += "  " + arrow + " …"
		}
		c.printf("    %s\n", line)
	}
}

// ctxItem names an item of a context: its ID, its kind and class, its status, its title and what replaced it.
func (c *call) ctxItem(it engine.ContextItem) string {
	kind := it.Kind
	if it.Class != "" {
		kind += " " + it.Class
	}
	status := ""
	if it.Status != "" {
		status = c.p.Mark(it.Status) + " " + it.Status
	}
	return engine.Cols(c.ref(it.ID), kind, status, it.Title, c.replacedNote(it.Replaced))
}

// checkSource says why a check is in the context: the item's own link, a standing taskset, or a checkpoint that owns it.
func (c *call) checkSource(src string) string {
	switch src {
	case "must-pass", "standing", "checks it", "watched":
		return src
	}
	return "for " + c.named(src)
}

func checkState(k engine.ContextCheck) string {
	switch {
	case k.Passed:
		return "passed"
	case k.Result != "":
		return "not passed: " + k.Result
	}
	return "not passed"
}
