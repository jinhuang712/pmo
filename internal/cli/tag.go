package cli

import (
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
)

func planTag(c *call) (*step, error) {
	var rename bool
	var into string
	c.flags()
	c.fs.BoolVar(&rename, "rename", false, "rename a tag across every item: --rename <old> <new>")
	c.fs.StringVar(&into, "into", "", "merge one or more tags into this tag across every item")
	pos, err := c.parse()
	if err != nil {
		return nil, err
	}
	if rename && into != "" {
		return nil, usageErr("tag: --rename and --into contradict each other")
	}
	if into != "" {
		return tagMergeStep(c, into, pos)
	}
	if rename {
		return tagRenameStep(c, pos)
	}
	if err := c.need(pos, 2, -1, "<id> <tag>..."); err != nil {
		return nil, err
	}
	tags, err := splitCleanTags(pos[1:])
	if err != nil {
		return nil, err
	}
	return stepOf(engine.Tag{Ref: pos[0], Tags: tags}, showTags), nil
}

func tagRenameStep(c *call, pos []string) (*step, error) {
	if err := c.need(pos, 2, 2, "--rename <old> <new>"); err != nil {
		return nil, err
	}
	froms, err := engine.CleanTags([]string{pos[0]})
	if err != nil {
		return nil, err
	}
	tos, err := engine.CleanTags([]string{pos[1]})
	if err != nil {
		return nil, err
	}
	return stepOf(engine.RenameTag{From: froms, To: tos[0]}, showRenamedTags), nil
}

func tagMergeStep(c *call, into string, pos []string) (*step, error) {
	if err := c.need(pos, 1, -1, "--into <new> <old>..."); err != nil {
		return nil, err
	}
	tos, err := engine.CleanTags([]string{into})
	if err != nil {
		return nil, err
	}
	froms, err := splitCleanTags(pos)
	if err != nil {
		return nil, err
	}
	return stepOf(engine.RenameTag{From: froms, To: tos[0]}, showRenamedTags), nil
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
	return t.ID + "  " + list + "\n", taggedJSON{ID: t.ID, Tags: t.Tags}
}

func showDroppedTags(d engine.DroppedTags) (string, any) {
	items := nonNil(d.Items)
	return formatTaggedLines(items), droppedTagsJSON{Items: items}
}

func showRenamedTags(r engine.RenamedTags) (string, any) {
	items := nonNil(r.Items)
	jsonItems := make([]taggedJSON, len(items))
	for i, it := range items {
		jsonItems[i] = taggedJSON{ID: it.ID, Tags: nonNil(it.Tags)}
	}
	return formatTaggedLines(items), renamedTagsJSON{From: nonNil(r.From), Items: jsonItems, To: r.To}
}

func formatTaggedLines(items []engine.Tagged) string {
	var out strings.Builder
	for _, t := range items {
		line, _ := showTags(t)
		out.WriteString(line)
	}
	return out.String()
}
