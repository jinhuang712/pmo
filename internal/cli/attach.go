package cli

import (
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
)

func planAttach(c *call) (*step, error) {
	return c.planFiles(func(a engine.Attach) engine.Change { return a })
}

func planDetach(c *call) (*step, error) {
	return c.planFiles(func(a engine.Attach) engine.Change { return engine.Detach(a) })
}

// planFiles changes the files of one item. The files are taken from the store that the command was pointed at,
// which a line of a batch may name for itself.
func (c *call) planFiles(build func(engine.Attach) engine.Change) (*step, error) {
	c.flags()
	pos, err := c.parse()
	if err != nil {
		return nil, err
	}
	if err := c.need(pos, 2, -1, "<id> <file>..."); err != nil {
		return nil, err
	}
	return stepOf(build(engine.Attach{Ref: pos[0], Files: pos[1:], Dir: c.dir}), showFiles), nil
}

// showFiles prints the files of an item in order: <id>  <files>, or a dash when it has none.
func showFiles(a engine.Attached) (string, any) {
	list := "-"
	if len(a.Files) > 0 {
		list = strings.Join(a.Files, ", ")
	}
	return a.ID + "  " + list + "\n", map[string]any{"id": a.ID, "files": a.Files}
}
