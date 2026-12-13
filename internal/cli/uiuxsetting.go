package cli

import (
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
)

func (c *call) uiux() error {
	var opts engine.UIUXSettings
	c.flags()
	c.fs.Func("base", "add a design reference file (repeatable)", appendUIUXPath(&opts.Base))
	c.fs.Func("no-base", "remove a design reference file (repeatable)", appendUIUXPath(&opts.NoBase))
	c.fs.Func("prototype-dir", "set the prototype directory", func(dir string) error {
		if dir == "" {
			return usageErr("prototype directory must not be empty")
		}
		opts.PrototypeDir = dir
		return nil
	})
	c.fs.BoolVar(&opts.NoPrototypeDir, "no-prototype-dir", false, "clear the prototype directory")
	if err := c.parseNoArgs(); err != nil {
		return err
	}
	info, err := c.engine().SetUIUX(opts)
	if err != nil {
		return err
	}
	return c.printUIUX(info)
}

func appendUIUXPath(paths *[]string) func(string) error {
	return func(path string) error {
		if path == "" {
			return usageErr("design reference file must not be empty")
		}
		*paths = append(*paths, path)
		return nil
	}
}

func (c *call) printUIUX(info engine.UIUXInfo) error {
	var text strings.Builder
	for _, f := range info.Base {
		text.WriteString("design-base: " + f + "\n")
	}
	if info.PrototypeDir != "" {
		text.WriteString("prototype-dir: " + info.PrototypeDir + "\n")
	}
	return c.printWrite(text.String(), info)
}
