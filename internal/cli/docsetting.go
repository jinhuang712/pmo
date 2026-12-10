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

type docsOpts struct {
	write   string
	noWrite string
	dir     string
	noDir   bool
}

// docs lists the docs of the project, or changes which docs of the plan are written or where method docs live.
func (c *call) docs() error {
	var opts docsOpts
	c.flags()
	c.fs.StringVar(&opts.write, "write", "", "write this doc of the plan as a file, next to the store and in each module")
	c.fs.StringVar(&opts.noWrite, "no-write", "", "no longer write this doc of the plan, and remove its files")
	c.fs.StringVar(&opts.dir, "dir", "", "write root generated preset docs under this subfolder relative to the store")
	c.fs.BoolVar(&opts.noDir, "no-dir", false, "write root generated preset docs directly next to the store")
	if err := c.parseNoArgs(); err != nil {
		return err
	}
	if err := opts.validate(); err != nil {
		return err
	}
	switch {
	case opts.write != "" || opts.noWrite != "":
		return c.changeWrite(opts.write, opts.noWrite)
	case opts.dir != "" || opts.noDir:
		return c.changeDocsDir(opts.dir)
	}
	list, err := c.engine().Docs()
	if err != nil {
		return err
	}
	return c.printDocInfos(list, list)
}

func (o docsOpts) validate() error {
	n := 0
	for _, set := range []bool{o.write != "", o.noWrite != "", o.dir != "", o.noDir} {
		if set {
			n++
		}
	}
	if n > 1 {
		return usageErr("docs: give only one of --write, --no-write, --dir and --no-dir")
	}
	return nil
}

func (c *call) changeDocsDir(dir string) error {
	var list []engine.DocInfo
	var err error
	if dir != "" {
		list, err = c.engine().SetDocsDir(dir)
	} else {
		list, err = c.engine().ClearDocsDir()
	}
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
