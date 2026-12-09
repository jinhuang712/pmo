package cli

import "github.com/jinhuang712/pmo/internal/engine"

func planRename(c *call) (*step, error) {
	var forget bool
	c.flags()
	c.fs.BoolVar(&forget, "forget", false, "keep no former ID")
	pos, err := c.parse()
	if err != nil {
		return nil, err
	}
	if err := c.need(pos, 2, 2, "<id> <new-id>"); err != nil {
		return nil, err
	}
	ch := engine.Rename{Ref: pos[0], To: pos[1], Forget: forget}
	return stepOf(ch, func(r engine.Renamed) (string, any) {
		return r.From + " -> " + r.To + "  " + r.Title + "\n", map[string]string{"from": r.From, "to": r.To, "title": r.Title}
	}), nil
}
