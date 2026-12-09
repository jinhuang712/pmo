package cli

import (
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
)

func planTag(c *call) (*step, error) {
	return c.planTags(func(ref string, tags []string) engine.Change { return engine.Tag{Ref: ref, Tags: tags} })
}

func planUntag(c *call) (*step, error) {
	return c.planTags(func(ref string, tags []string) engine.Change { return engine.Untag{Ref: ref, Tags: tags} })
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
	var words []string
	for _, w := range pos[1:] {
		words = append(words, strings.Split(w, ",")...)
	}
	tags, err := engine.CleanTags(words)
	if err != nil {
		return nil, err
	}
	return stepOf(build(pos[0], tags), showTags), nil
}

// showTags prints the tags of an item in order: <id>  <tags>, or a dash when it has none.
func showTags(t engine.Tagged) (string, any) {
	list := "-"
	if len(t.Tags) > 0 {
		list = strings.Join(t.Tags, " ")
	}
	return t.ID + "  " + list + "\n", map[string]any{"id": t.ID, "tags": t.Tags}
}
