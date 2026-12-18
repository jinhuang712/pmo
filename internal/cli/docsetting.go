package cli

import (
	"fmt"
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
)

type repeatStrings []string

func (s *repeatStrings) String() string { return strings.Join(*s, ",") }

func (s *repeatStrings) Set(v string) error {
	if v != "" {
		*s = append(*s, v)
	}
	return nil
}

// whyWords says in words why a doc is written or not.
var whyWords = map[string]string{
	engine.WhyItem:    "written as a doc",
	engine.WhyMethod:  "the method writes it",
	engine.WhyAsked:   "the project asked for it",
	engine.WhyPlan:    "a doc of the plan",
	engine.WhyStray:   "no doc of the plan",
	engine.WhyLeave:   "docs --unmanaged skips the files it matches",
	engine.WhyNoLeave: "docs --unmanaged lists the files it matches again",
}

// patternStates names the state of a pattern of --leave, which is no doc and so neither written nor not written.
var patternStates = map[string]string{
	engine.WhyLeave:   "left alone",
	engine.WhyNoLeave: "listed",
}

type docsOpts struct {
	write   repeatStrings
	noWrite repeatStrings
	dir     string
	noDir   bool
	leave   repeatStrings
	noLeave repeatStrings
	// unmanaged lists the Markdown files on disk that pmo does not write.
	unmanaged bool
}

// docs lists the docs of the project, or changes which docs of the plan are written or where method docs live.
func (c *call) docs() error {
	var opts docsOpts
	c.flags()
	c.fs.Var(&opts.write, "write", "enable this plan doc at the root and in modules with matching items (repeatable)")
	c.fs.Var(&opts.noWrite, "no-write", "no longer write this doc of the plan, and remove its files (repeatable)")
	c.fs.StringVar(&opts.dir, "dir", "", "write root generated preset docs under this subfolder relative to the store")
	c.fs.BoolVar(&opts.noDir, "no-dir", false, "write root generated preset docs directly next to the store")
	c.fs.Var(&opts.leave, "leave", "leave the Markdown files that this pattern of .gitignore matches out of --unmanaged (repeatable)")
	c.fs.Var(&opts.noLeave, "no-leave", "take this pattern out of those of --leave, so that --unmanaged lists its files again (repeatable)")
	c.fs.BoolVar(&opts.unmanaged, "unmanaged", false, "list the Markdown files that git does not ignore and that pmo does not write")
	if err := c.parseNoArgs(); err != nil {
		return err
	}
	if err := opts.validate(); err != nil {
		return err
	}
	switch {
	case len(opts.write) > 0 || len(opts.noWrite) > 0:
		return c.changeWrite(opts.write, opts.noWrite)
	case opts.dir != "" || opts.noDir:
		return c.changeDocsDir(opts.dir)
	case len(opts.leave) > 0 || len(opts.noLeave) > 0:
		return c.changeLeave(opts.leave, opts.noLeave)
	case opts.unmanaged:
		return c.unmanagedDocs()
	}
	list, err := c.engine().Docs()
	if err != nil {
		return err
	}
	c.readOnly = true
	return c.printDocInfos(list, list)
}

func (o docsOpts) validate() error {
	n := 0
	for _, set := range []bool{
		len(o.write) > 0, len(o.noWrite) > 0, o.dir != "", o.noDir, len(o.leave) > 0, len(o.noLeave) > 0, o.unmanaged,
	} {
		if set {
			n++
		}
	}
	if n > 1 {
		return usageErr("docs: give only one of --write, --no-write, --dir, --no-dir, --leave, --no-leave and --unmanaged")
	}
	return nil
}

// unmanagedFile is a line of docs --unmanaged in JSON.
type unmanagedFile struct {
	File string `json:"file"`
}

// unmanagedDocs prints the Markdown files on disk that pmo does not write, one a line, and how to bring one in. How
// many files a pattern of --leave left out is said on stderr, since it is no part of the result.
func (c *call) unmanagedDocs() error {
	files, left, err := c.engine().UnmanagedDocs()
	if err != nil {
		return err
	}
	if left > 0 {
		_, _ = fmt.Fprintf(c.env.Stderr, "pmo: note: left out %s that a pattern of docs --leave matches; pmo docs lists the patterns\n", plural(left, "file", "files"))
	}
	if len(files) > 0 {
		c.emitHint("bring a file into pmo as a doc with its sections: pmo import <file>")
	}
	if c.json {
		out := make([]unmanagedFile, len(files))
		for i, f := range files {
			out[i] = unmanagedFile{f}
		}
		return c.printJSON(out)
	}
	for _, f := range files {
		c.printf("%s\n", f)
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

// changeLeave adds patterns of files that pmo leaves alone, or takes them out, and prints a line for each.
func (c *call) changeLeave(leave, noLeave []string) error {
	var list []engine.DocInfo
	var err error
	if len(leave) > 0 {
		list, err = c.engine().Leave(leave)
	} else {
		list, err = c.engine().NoLeave(noLeave)
	}
	if err != nil {
		return err
	}
	var js any = list
	if len(list) == 1 {
		js = list[0]
	}
	return c.printDocInfos(list, js)
}

// changeWrite asks for one or more docs of the plan to be written, or no longer written, and prints their lines.
func (c *call) changeWrite(write, noWrite []string) error {
	var list []engine.DocInfo
	var removed []string
	var err error
	if len(write) > 0 {
		list, err = c.engine().WriteDocs(write)
	} else {
		list, removed, err = c.engine().UnwriteDocs(noWrite)
	}
	if err != nil {
		return err
	}
	c.sayPlanDocsRemoved(removed)
	var js any = list
	if len(list) == 1 {
		js = list[0]
	}
	return c.printDocInfos(list, js)
}

// printDocInfos prints a line for each doc: <file>  <written|-> <why>, and the item of a doc that someone wrote. A
// write of the settings prints after them the links of the bodies that it kept and broke.
func (c *call) printDocInfos(list []engine.DocInfo, js any) error {
	if c.json {
		return c.printWrite("", js)
	}
	var text strings.Builder
	width := 0
	for _, d := range list {
		width = max(width, len(d.File))
	}
	for _, d := range list {
		state, why := docStatus(d)
		line := d.File + spaces(width-len(d.File)) + "  " + state + spaces(len("not written")-len(state)) + "  " + why
		if id := c.ref(d.Item); id != "" {
			line += "  [" + id + "]"
		}
		text.WriteString(line + "\n")
	}
	return c.printWrite(text.String(), nil)
}

func docStatus(d engine.DocInfo) (state, why string) {
	why = whyWords[d.Why]
	if s, ok := patternStates[d.Why]; ok {
		return s, why
	}
	if d.Written {
		return "written", why
	}
	if d.Why == engine.WhyMethod || d.Why == engine.WhyAsked {
		why = "no items to write"
	}
	return "not written", why
}

func spaces(n int) string {
	b := make([]byte, max(n, 0))
	for i := range b {
		b[i] = ' '
	}
	return string(b)
}
