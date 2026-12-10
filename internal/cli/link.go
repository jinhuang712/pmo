package cli

import "github.com/jinhuang712/pmo/internal/engine"

func planLink(c *call) (*step, error) {
	return c.planLinkOrUnlink(func(from, typ, to string) engine.Change { return engine.Link{From: from, Type: typ, To: to} })
}

func planUnlink(c *call) (*step, error) {
	return c.planLinkOrUnlink(func(from, typ, to string) engine.Change { return engine.Unlink{From: from, Type: typ, To: to} })
}

// planLinkOrUnlink adds or removes a relation. Doing what is already done changes nothing and is no failure.
func (c *call) planLinkOrUnlink(build func(from, typ, to string) engine.Change) (*step, error) {
	c.flags()
	pos, err := c.parse()
	if err != nil {
		return nil, err
	}
	if err := c.need(pos, 3, 3, "<id> <type> <id>"); err != nil {
		return nil, err
	}
	return stepOf(build(pos[0], pos[1], pos[2]), func(l engine.Linked) (string, any) {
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
