package cli

import (
	"fmt"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
)

// The views of the checkpoints that tree --by gives: by module, as the outline is, or by sequence, in one order.
const (
	byModule   = "module"
	bySequence = "sequence"
)

// wantsSequence reads --by of a tree, and says whether it asks for every checkpoint in one order. That view lists
// the whole project, so it takes no flag that keeps a part of it but --open.
func (c *call) wantsSequence(by string, q engine.TreeRequest, tags []string, mode granularity) (bool, error) {
	switch {
	case by == "" || by == byModule:
		return false, nil
	case by != bySequence:
		return false, usageErr("tree: --by is %s or %s, not %q; pmo list --by groups by any key", byModule, bySequence, by)
	case !slices.Equal(q.Kinds, []string{c.p.CheckpointKind()}):
		return false, usageErr("tree: --by %s orders the %ss: give the kind %s alone", bySequence, c.p.CheckpointKind(), c.p.CheckpointKind())
	case q.In != "" || q.For != "" || len(tags) > 0 || mode == granFull:
		return false, usageErr("tree: --by %s lists every %s of the project, and takes none of --in, --for, --tag and --full", bySequence, c.p.CheckpointKind())
	}
	return true, nil
}

// writeSequence prints every checkpoint of the project in one order: a head for each step, then the checkpoints
// whose waits form a cycle, then those that are done. A line says first whether the checkpoint is now or next, and
// then its module before its number, since every module numbers its checkpoints from 1.
func (c *call) writeSequence(q engine.TreeRequest, mode granularity, o cutOptions) error {
	stops, err := c.engine().Sequence()
	if err != nil {
		return err
	}
	if q.Open {
		stops = slices.DeleteFunc(stops, func(s engine.Stop) bool { return s.Place == "done" })
	}
	switch {
	case mode == granCount:
		return c.writeCount(len(stops))
	case c.json:
		return c.printJSON(nonNil(stops))
	}
	return c.printCut(o, func(k *cut) {
		head := ""
		for _, s := range stops {
			if h := sequenceHead(s); h != head {
				head = h
				c.printf("%s\n", h)
			}
			k.mark(s.ID, s.Title, c.refs)
			c.printf("  %-4s  %s\n", sequencePlace(s.Place), c.stopLine(s, mode))
		}
	})
}

// sequenceHead names the group of a checkpoint on the road.
func sequenceHead(s engine.Stop) string {
	switch {
	case s.Place == "done":
		return "done"
	case s.Step == 0:
		return "waits in a cycle"
	}
	return fmt.Sprintf("step %d", s.Step)
}

// sequencePlace is the label of a checkpoint that is now or next, and nothing for any other.
func sequencePlace(place string) string {
	if place == "now" || place == "next" {
		return place
	}
	return ""
}

// stopLine is a line of a checkpoint as the tree prints it, with the module before the number.
func (c *call) stopLine(s engine.Stop, mode granularity) string {
	module := c.ref(s.Module)
	if module == "" {
		module = s.ModuleTitle
	}
	parts := []string{c.p.Mark(s.Status), module, c.num(s.Number), s.Title}
	line := strings.Join(slices.DeleteFunc(parts, func(p string) bool { return p == "" }), " ")
	if mode != granTitles && s.Summary != "" {
		line += " — " + s.Summary
	}
	if s.Work != nil {
		line += fmt.Sprintf("  %d of %d verified", s.Work.Done, s.Work.Of)
	}
	if id := c.ref(s.ID); id != "" {
		line += "  [" + id + "]"
	}
	return line
}
