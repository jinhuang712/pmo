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
	path, err := c.storePath()
	if err != nil {
		return err
	}
	file, err := c.writePage(path, out)
	if err != nil {
		return err
	}
	if err := ignorePage(filepath.Dir(path), out); err != nil {
		return err
	}
	if c.json {
		return c.printJSON(map[string]string{"path": file})
	}
	c.printf("%s\n", file)
	return nil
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
func (c *call) writePage(path, out string) (string, error) {
	page, err := c.makePage(path)
	if err != nil {
		return "", err
	}
	file, err := c.pagePath(filepath.Dir(path), out)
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

// makePage makes the page. The stamp is taken before the store is read, so a change in between leaves a page that counts as behind.
func (c *call) makePage(path string) ([]byte, error) {
	stamp, err := storeStamp(path)
	if err != nil {
		return nil, err
	}
	m, err := store.Load(path)
	if err != nil {
		return nil, fail("%v", err)
	}
	x, err := index.Build(m, c.p)
	if err != nil {
		return nil, err
	}
	defer x.Close()
	dir, now := filepath.Dir(path), time.Now()
	return views.Page(x, c.p, views.PageInput{Project: projectName(dir), Dir: dir, Now: now, Stamp: stamp, Times: readTimes(path, m, now)})
}

// readTimes reads from git when each item of the store was added, changed and moved.
func readTimes(path string, m *store.Model, now time.Time) map[string]*history.Times {
	git := func(args ...string) *exec.Cmd { return gitCmd(filepath.Dir(path), args...) }
	return history.Read(git, path, m, now)
}

// timesOf is readTimes for a store that is not at hand. A store that cannot be read has no times.
func timesOf(path string) map[string]*history.Times {
	m, err := store.Load(path)
	if err != nil {
		return nil
	}
	return readTimes(path, m, time.Now())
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
