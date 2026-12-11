package cli

import (
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
)

func planLink(c *call) (*step, error) {
	c.flags()
	pos, err := c.parse()
	if err != nil {
		return nil, err
	}
	if err := c.need(pos, 3, 4, "<id> <type> <id> [result=<met|missed|>]"); err != nil {
		return nil, err
	}
	ch := engine.Link{From: pos[0], Type: pos[1], To: pos[2]}
	if len(pos) == 4 {
		key, val, ok := strings.Cut(pos[3], "=")
		if !ok || key != "result" {
			return nil, usageErr("link: expected result=<met|missed|>, found %q", pos[3])
		}
		if val == "" {
			ch.ClearResult = true
		} else {
			ch.Result = val
		}
	}
	return stepOf(ch, func(l engine.Linked) (string, any) {
		line := l.From + " " + l.Type + " " + l.To
		out := map[string]string{"from": l.From, "type": l.Type, "to": l.To}
		if l.Result != "" {
			line += "  result=" + l.Result
			out["result"] = l.Result
		}
		return line + "\n", out
	}), nil
}

func planUnlink(c *call) (*step, error) {
	c.flags()
	pos, err := c.parse()
	if err != nil {
		return nil, err
	}
	if err := c.need(pos, 3, 3, "<id> <type> <id>"); err != nil {
		return nil, err
	}
	return stepOf(engine.Unlink{From: pos[0], Type: pos[1], To: pos[2]}, func(l engine.Linked) (string, any) {
		return l.From + " " + l.Type + " " + l.To + "\n", map[string]string{"from": l.From, "type": l.Type, "to": l.To}
	}), nil
}

func planRm(c *call) (*step, error) {
	var force, unlink bool
	c.flags()
	c.fs.BoolVar(&force, "force", false, "remove it even while it is referenced")
	c.fs.BoolVar(&unlink, "unlink", false, "remove links pointing to it while still refusing children or body references")
	pos, err := c.parse()
	if err != nil {
		return nil, err
	}
	if force && unlink {
		return nil, usageErr("rm: --force and --unlink contradict each other")
	}
	if err := c.need(pos, 1, 1, "<id>"); err != nil {
		return nil, err
	}
	return stepOf(engine.Remove{Ref: pos[0], Force: force, Unlink: unlink}, func(r engine.Removed) (string, any) {
		return "removed " + r.ID + "  " + r.Title + "\n", map[string]string{"removed": r.ID, "title": r.Title}
	}), nil
}
