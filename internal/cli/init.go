package cli

// init creates project.pmo and, in a git repository, wires git to merge it with pmo.
func (c *call) init() error {
	c.flags()
	pos, err := c.parse()
	if err != nil {
		return err
	}
	if err := c.need(pos, 0, 0, "no arguments"); err != nil {
		return err
	}
	done, err := c.engine().Init()
	if err != nil {
		return err
	}
	if c.json {
		return c.printJSON(done)
	}
	for _, line := range done {
		c.printf("%s\n", line)
	}
	return nil
}
