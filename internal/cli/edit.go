package cli

import (
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
)

func (c *call) addPlaceFlags(pf *engine.Place) {
	c.fs.StringVar(&pf.In, "in", "", "put it under this item")
	c.fs.StringVar(&pf.Before, "before", "", "put it before this sibling")
	c.fs.StringVar(&pf.After, "after", "", "put it after this sibling")
}

func (c *call) addMoveFlags(pf *engine.Place) {
	c.fs.BoolVar(&pf.First, "first", false, "put it first among its siblings")
	c.fs.BoolVar(&pf.Last, "last", false, "put it last among its siblings")
	c.fs.BoolVar(&pf.Root, "root", false, "give it no parent")
}

// checkPlace refuses flags that contradict each other.
func checkPlace(pf engine.Place, name string) error {
	n := 0
	for _, set := range []bool{pf.Before != "", pf.After != "", pf.First, pf.Last} {
		if set {
			n++
		}
	}
	if n > 1 {
		return usageErr("%s: give only one of --before, --after, --first and --last", name)
	}
	if pf.Root && pf.In != "" {
		return usageErr("%s: --root and --in contradict each other", name)
	}
	return nil
}

func planAdd(c *call) (*step, error) {
	var sp engine.Add
	var tags, scopes, on stringList
	var bodyFlag string
	c.flags()
	c.fs.StringVar(&sp.Status, "status", "", "status of the item")
	c.fs.StringVar(&sp.Priority, "priority", "", "priority of the item")
	c.fs.StringVar(&sp.Class, "class", "", "class of the item: what it is worth")
	c.fs.StringVar(&sp.Effort, "effort", "", "effort of the item: how large the work is")
	c.fs.StringVar(&sp.Proof, "proof", "", "what proved the item, or the run that gave an eval its value")
	c.fs.StringVar(&sp.Note, "note", "", "attention or handoff note attached to this item")
	c.fs.StringVar(&sp.Target, "target", "", "what an eval must come to")
	c.fs.StringVar(&sp.Value, "value", "", "what an eval came to when it was last run")
	c.fs.StringVar(&sp.Result, "result", "", "whether that passes: met or missed")
	c.fs.Var(&tags, "tag", "a tag of the item; the flag may repeat")
	c.fs.Var(&scopes, "scope", "path prefix the item applies to; the flag may repeat")
	c.fs.Var(&on, "on", "kind this taskset applies to by default; the flag may repeat")
	c.fs.StringVar(&sp.Summary, "summary", "", "summary of the item")
	c.fs.StringVar(&bodyFlag, "body", "", "body: - for stdin or @<file>")
	c.fs.StringVar(&sp.ID, "id", "", "the ID of the item; by default it is made from the title")
	c.fs.StringVar(&sp.Path, "path", "", "where a module or a doc is written, relative to the store")
	c.addPlaceFlags(&sp.Place)
	pos, err := c.parse()
	if err != nil {
		return nil, err
	}
	if len(pos) == 1 && pos[0] == c.engine().LeadKind() {
		pos = append(pos, engine.LeadTitle)
	}
	if err := c.need(pos, 2, -1, "<kind> <title>"); err != nil {
		return nil, err
	}
	if err := checkPlace(sp.Place, "add"); err != nil {
		return nil, err
	}
	sp.Kind, sp.Title, sp.Tags, sp.Scopes, sp.On = pos[0], strings.Join(pos[1:], " "), tags, scopes, on
	if bodyFlag != "" || c.inlineBody != nil {
		if sp.Body, err = c.readItemBody(bodyFlag); err != nil {
			return nil, err
		}
	}
	return stepOf(sp, itemLine), nil
}
