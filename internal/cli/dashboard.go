package cli

import "github.com/jinhuang712/pmo/internal/engine"

func (c *call) dashboard() error {
	var out string
	c.flags()
	c.fs.StringVar(&out, "out", "", "the file to write; "+engine.PageName+" next to the store when it is not given")
	pos, err := c.parse()
	if err != nil {
		return err
	}
	if err := c.need(pos, 0, 0, "no arguments"); err != nil {
		return err
	}
	file, err := c.engine().WritePage(out)
	if err != nil {
		return err
	}
	if c.json {
		return c.printJSON(map[string]string{"path": file})
	}
	c.printf("%s\n", file)
	return nil
}
