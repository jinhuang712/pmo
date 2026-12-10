package cli

import (
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
)

func planTag(c *call) (*step, error) {
	return c.planTags(func(ref string, tags []string) engine.Change { return engine.Tag{Ref: ref, Tags: tags} })
}

func planUntag(c *call) (*step, error) {
	var all, everywhere bool
	c.flags()
	c.fs.BoolVar(&all, "all", false, "remove every tag from the item")
	c.fs.BoolVar(&everywhere, "everywhere", false, "remove the named tags from every item")
	pos, err := c.parse()
	if err != nil {
		return nil, err
	}
	if all && everywhere {
		return nil, usageErr("untag: --all and --everywhere contradict each other")
	}
	if all {
		return untagAllStep(c, pos)
	}
	if everywhere {
		return untagEverywhereStep(c, pos)
	}
	return untagOneStep(c, pos)
}

func untagAllStep(c *call, pos []string) (*step, error) {
	if err := c.need(pos, 1, 1, "<id>"); err != nil {
		return nil, err
	}
	return stepOf(engine.Untag{Ref: pos[0], All: true}, showTags), nil
}

func untagEverywhereStep(c *call, pos []string) (*step, error) {
	if err := c.need(pos, 1, -1, "<tag>..."); err != nil {
		return nil, err
	}
	tags, err := splitCleanTags(pos)
	if err != nil {
		return nil, err
	}
	return stepOf(engine.DropTag{Tags: tags}, showDroppedTags), nil
}

func untagOneStep(c *call, pos []string) (*step, error) {
	if err := c.need(pos, 2, -1, "<id> <tag>..."); err != nil {
		return nil, err
	}
	tags, err := splitCleanTags(pos[1:])
	if err != nil {
		return nil, err
	}
	return stepOf(engine.Untag{Ref: pos[0], Tags: tags}, showTags), nil
}

func (c *call) planTags(build func(ref string, tags []string) engine.Change) (*step, error) {
	c.flags()
	pos, err := c.parse()
	if err != nil {
		return nil, err
	}
	if err := c.need(pos, 2, -1, "<id> <tag>..."); err != nil {
		return nil, err
	}
	tags, err := splitCleanTags(pos[1:])
	if err != nil {
		return nil, err
	}
	return stepOf(build(pos[0], tags), showTags), nil
}

func splitCleanTags(words []string) ([]string, error) {
	var out []string
	for _, w := range words {
		out = append(out, strings.Split(w, ",")...)
	}
	return engine.CleanTags(out)
}

// showTags prints the tags of an item in order: <id>  <tags>, or a dash when it has none.
func showTags(t engine.Tagged) (string, any) {
	list := "-"
	if len(t.Tags) > 0 {
		list = strings.Join(t.Tags, " ")
	}
	return t.ID + "  " + list + "\n", map[string]any{"id": t.ID, "tags": t.Tags}
}

func showDroppedTags(d engine.DroppedTags) (string, any) {
	var out strings.Builder
	items := nonNil(d.Items)
	for _, t := range items {
		line, _ := showTags(t)
		out.WriteString(line)
	}
	return out.String(), map[string]any{"items": items}
}
