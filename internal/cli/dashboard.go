package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/jinhuang712/pmo/internal/history"
	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/store"
	"github.com/jinhuang712/pmo/internal/views"
)

// pageName is the name of the page that dashboard writes next to the store when it is not told another.
const pageName = "pmo.html"

func (c *call) dashboard() error {
	var out string
	c.flags()
	c.fs.StringVar(&out, "out", "", "the file to write; "+pageName+" next to the store when it is not given")
	pos, err := c.parse()
	if err != nil {
		return err
	}
	if err := c.need(pos, 0, 0, "no arguments"); err != nil {
		return err
	}
	return c.read(func(path string, x *index.Index) error {
		dir := filepath.Dir(path)
		file, err := c.writePage(x, path, out)
		if err != nil {
			return err
		}
		if err := ignorePage(dir, out); err != nil {
			return err
		}
		if c.json {
			return c.printJSON(map[string]string{"path": file})
		}
		c.printf("%s\n", file)
		return nil
	})
}

// ignorePage keeps the page that dashboard writes by default out of git, since it is a view for one moment and not a doc.
func ignorePage(dir, out string) error {
	if out != "" || !inGitRepo(dir) {
		return nil
	}
	if _, err := ensureLine(filepath.Join(dir, ".gitignore"), pageName); err != nil {
		return fail("%v", err)
	}
	return nil
}

// writePage makes the page and writes it, and says where.
func (c *call) writePage(x *index.Index, path, out string) (string, error) {
	m, err := store.Load(path)
	if err != nil {
		return "", fail("%v", err)
	}
	dir, now := filepath.Dir(path), time.Now()
	git := func(args ...string) *exec.Cmd { return gitCmd(dir, args...) }
	page, err := views.Page(x, c.p, views.PageInput{Project: projectName(dir), Dir: dir, Now: now, Times: history.Read(git, path, m, now)})
	if err != nil {
		return "", err
	}
	file, err := c.pagePath(dir, out)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(file), dirMode); err != nil {
		return "", fail("%v", err)
	}
	if err := store.WriteAtomic(file, page); err != nil {
		return "", fail("%v", err)
	}
	return file, nil
}

// pagePath says where the page goes: the file asked for, taken from the folder the command runs in, or the default next to the store.
func (c *call) pagePath(dir, out string) (string, error) {
	if out == "" {
		return filepath.Join(dir, pageName), nil
	}
	if !filepath.IsAbs(out) {
		out = filepath.Join(c.workDir(), out)
	}
	file, err := filepath.Abs(out)
	if err != nil {
		return "", fail("%v", err)
	}
	return file, nil
}
