package cli

import (
	"encoding/json"
	"fmt"

	"github.com/jinhuang712/pmo/internal/engine"
)

type dashboardOpts struct {
	out      string
	i18nFile string
	noI18n   bool
	i18nKeys bool
}

func (c *call) dashboard() error {
	var opts dashboardOpts
	c.flags()
	c.fs.StringVar(&opts.out, "out", "", "the file to write; "+engine.PageName+" next to the store when it is not given")
	c.fs.StringVar(&opts.i18nFile, "i18n", "", "use this JSON file to translate the dashboard")
	c.fs.BoolVar(&opts.noI18n, "no-i18n", false, "remove the dashboard translation setting and write in English")
	c.fs.BoolVar(&opts.i18nKeys, "i18n-keys", false, "print the default English translation catalog as JSON")
	if err := c.parseNoArgs(); err != nil {
		return err
	}
	if err := opts.validate(); err != nil {
		return err
	}
	if opts.i18nKeys {
		return c.printI18nKeys()
	}
	return c.writeDashboard(opts)
}

func (o dashboardOpts) validate() error {
	if o.i18nKeys && (o.i18nFile != "" || o.noI18n || o.out != "") {
		return usageErr("dashboard: --i18n-keys cannot go with --i18n, --no-i18n or --out")
	}
	if o.i18nFile != "" && o.noI18n {
		return usageErr("dashboard: --i18n and --no-i18n cannot go together")
	}
	return nil
}

func (c *call) printI18nKeys() error {
	b, err := json.MarshalIndent(engine.DefaultI18nCatalog(), "", "  ")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(c.env.Stdout, "%s\n", b)
	return err
}

func (c *call) writeDashboard(opts dashboardOpts) error {
	e := c.engine()
	if opts.i18nFile != "" {
		unknown, err := e.SetI18n(opts.i18nFile)
		if err != nil {
			return err
		}
		if len(unknown) > 0 {
			_, _ = fmt.Fprintf(c.env.Stderr, "pmo: warning: dashboard translation %q has unknown keys %q\n", opts.i18nFile, unknown)
		}
	} else if opts.noI18n {
		if err := e.ClearI18n(); err != nil {
			return err
		}
	}
	file, err := e.WritePage(opts.out)
	if err != nil {
		return err
	}
	return c.printWrite(file+"\n", pathJSON{Path: file})
}
