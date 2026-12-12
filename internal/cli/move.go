package cli

import (
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
)

func planMove(c *call) (*step, error) {
	var mv engine.Move
	c.flags()
	c.fs.StringVar(&mv.Kind, "kind", "", "make it an item of this kind on the way")
	c.addPlaceFlags(&mv.Place)
	c.addMoveFlags(&mv.Place)
	pos, err := c.parse()
	if err != nil {
		return nil, err
	}
	if err := c.need(pos, 1, 1, "<id>"); err != nil {
		return nil, err
	}
	if err := checkPlace(mv.Place, "move"); err != nil {
		return nil, err
	}
	if mv.Place == (engine.Place{}) {
		return nil, usageErr("move: say where to: --in, --root, --before, --after, --first or --last")
	}
	mv.Ref = pos[0]
	return stepOf(mv, showMoved), nil
}

// showMoved prints a moved item as move does: its ID, its number and its title.
func showMoved(r engine.Row) (string, any) {
	return r.ID + "  " + r.NumberOrMark() + "  " + r.Title + "\n", r
}

func planOrder(c *call) (*step, error) {
	c.flags()
	pos, err := c.parse()
	if err != nil {
		return nil, err
	}
	if err := c.need(pos, 2, -1, "<id> <id>..."); err != nil {
		return nil, err
	}
	return stepOf(engine.Order{Refs: pos}, func(o engine.Ordered) (string, any) {
		return strings.Join(o.IDs, " ") + "\n", map[string]any{"ordered": o.IDs}
	}), nil
}
