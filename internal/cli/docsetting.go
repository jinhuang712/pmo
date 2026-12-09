package cli

import "github.com/jinhuang712/pmo/internal/engine"

// whyWords says in words why a doc is written or not.
var whyWords = map[string]string{
	engine.WhyItem:   "written as a doc",
	engine.WhyMethod: "the method writes it",
	engine.WhyAsked:  "the project asked for it",
	engine.WhyPlan:   "a doc of the plan",
	engine.WhyStray:  "no doc of the plan",
}

// docs lists the docs of the project, or with --write or --no-write changes whether a doc of the plan is written.
func (c *call) docs() error {
	var write, noWrite string
	c.flags()
	c.fs.StringVar(&write, "write", "", "write this doc of the plan as a file, next to the store and in each module")
	c.fs.StringVar(&noWrite, "no-write", "", "no longer write this doc of the plan, and remove its files")
	pos, err := c.parse()
	if err != nil {
		return err
	}
	if err := c.need(pos, 0, 0, "no arguments"); err != nil {
		return err
	}
	if write != "" && noWrite != "" {
		return usageErr("docs: --write and --no-write cannot go together")
	}
	if write != "" || noWrite != "" {
		return c.changeWrite(write, noWrite)
	}
	list, err := c.engine().Docs()
	if err != nil {
		return err
	}
	return c.printDocInfos(list, list)
}

// changeWrite asks for a doc of the plan to be written, or no longer written, and prints its line.
func (c *call) changeWrite(write, noWrite string) error {
	var d engine.DocInfo
	var removed []string
	var err error
	if write != "" {
		d, err = c.engine().WriteDoc(write)
	} else {
		d, removed, err = c.engine().UnwriteDoc(noWrite)
	}
	if err != nil {
		return err
	}
	c.sayPlanDocsRemoved(removed)
	return c.printDocInfos([]engine.DocInfo{d}, d)
}

// printDocInfos prints a line for each doc: <file>  <written|-> <why>, and the item of a doc that someone wrote.
func (c *call) printDocInfos(list []engine.DocInfo, js any) error {
	if c.json {
		return c.printJSON(js)
	}
	width := 0
	for _, d := range list {
		width = max(width, len(d.File))
	}
	for _, d := range list {
		state := "not written"
		if d.Written {
			state = "written"
		}
		line := d.File + spaces(width-len(d.File)) + "  " + state + spaces(len("not written")-len(state)) + "  " + whyWords[d.Why]
		if d.Item != "" {
			line += "  [" + d.Item + "]"
		}
		c.printf("%s\n", line)
	}
	return nil
}

func spaces(n int) string {
	b := make([]byte, max(n, 0))
	for i := range b {
		b[i] = ' '
	}
	return string(b)
}
