package cli

// text prints the text form of the store, or of a store file. git calls it to show a diff of a packed store.
func (c *call) text() error {
	c.flags()
	pos, err := c.parse()
	if err != nil {
		return err
	}
	if err := c.need(pos, 0, 1, "[<file>]"); err != nil {
		return err
	}
	file := ""
	if len(pos) == 1 {
		file = pos[0]
	}
	data, err := c.engine().Text(file)
	if err != nil {
		return err
	}
	_, err = c.env.Stdout.Write(data)
	return err
}

// replace puts the content of a store file in place of the content of the store.
func (c *call) replace() error {
	c.flags()
	pos, err := c.parse()
	if err != nil {
		return err
	}
	if err := c.need(pos, 1, 1, "<file>"); err != nil {
		return err
	}
	done, err := c.engine().Replace(pos[0])
	if err != nil {
		return err
	}
	if c.json {
		err = c.printJSON(done)
		c.sayDryRun()
		return err
	}
	settings := "the settings are the same"
	if done.Settings {
		settings = "the settings changed"
	}
	c.printf("replaced the content of project.pmo with %s: %d added, %d changed, %d removed; %s\n",
		done.File, done.Added, done.Changed, done.Removed, settings)
	c.sayDryRun()
	return nil
}
