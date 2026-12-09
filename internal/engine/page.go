package engine

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/jinhuang712/pmo/internal/history"
	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/store"
	"github.com/jinhuang712/pmo/internal/views"
)

// WritePage makes the page that shows the project and writes it to out, taken from the work folder, or to
// PageName next to the store when out is empty. That one is kept out of git, since it is a view for one moment
// and not a doc. It gives the path of the file it wrote.
func (e *Engine) WritePage(out string) (string, error) {
	path, err := e.storePath()
	if err != nil {
		return "", err
	}
	file, err := e.writePage(path, out)
	if err != nil {
		return "", err
	}
	if err := ignorePage(filepath.Dir(path), out); err != nil {
		return "", err
	}
	return file, nil
}

// ignorePage keeps the page that is written by default out of git.
func ignorePage(dir, out string) error {
	if out != "" || !inGitRepo(dir) {
		return nil
	}
	if _, err := ensureLine(filepath.Join(dir, ".gitignore"), PageName); err != nil {
		return fail("%v", err)
	}
	return nil
}

// writePage makes the page and writes it, and says where.
func (e *Engine) writePage(path, out string) (string, error) {
	page, err := e.makePage(path)
	if err != nil {
		return "", err
	}
	file, err := e.pagePath(filepath.Dir(path), out)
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
func (e *Engine) makePage(path string) ([]byte, error) {
	stamp, err := storeStamp(path)
	if err != nil {
		return nil, err
	}
	m, err := store.Load(path)
	if err != nil {
		return nil, fail("%v", err)
	}
	x, err := index.Build(m, e.p)
	if err != nil {
		return nil, err
	}
	defer x.Close()
	dir, now := filepath.Dir(path), time.Now()
	return views.Page(x, e.p, views.PageInput{Project: projectName(dir), Dir: dir, Now: now, Stamp: stamp, Times: readTimes(path, m, now)})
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

// pagePath says where the page goes: the file asked for, taken from the work folder, or the default next to the store.
func (e *Engine) pagePath(dir, out string) (string, error) {
	if out == "" {
		return filepath.Join(dir, PageName), nil
	}
	if !filepath.IsAbs(out) {
		out = filepath.Join(e.workDir(), out)
	}
	file, err := filepath.Abs(out)
	if err != nil {
		return "", fail("%v", err)
	}
	return file, nil
}

// freshTries is how often KeepPage writes the page while other runs change the store at the same time.
const freshTries = 3

// KeepPage writes the page next to the store again when it does not show the store as it is now. A person reads the
// page and never runs pmo, so every run looks after it. It writes only a page that WritePage has made before.
// It says nothing and fails never: the next run tries again.
func (e *Engine) KeepPage() {
	path, err := e.storePath()
	if err != nil {
		return
	}
	page := filepath.Join(filepath.Dir(path), PageName)
	for range freshTries {
		has, ok := pageStampOf(page)
		if !ok {
			return // there is no page to keep, so the store is not read for it
		}
		stamp, err := storeStamp(path)
		if err != nil || has == stamp {
			return
		}
		if _, err := e.writePage(path, ""); err != nil {
			return
		}
	}
}

func storeStamp(path string) (string, error) {
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return "", fail("%v", err)
	}
	return views.Stamp(data)
}

// pageStampOf reads the stamp of the page, and says whether the file is a page of pmo at all.
func pageStampOf(page string) (string, bool) {
	f, err := os.Open(filepath.Clean(page))
	if err != nil {
		return "", false
	}
	defer func() { _ = f.Close() }()
	head := make([]byte, views.StampWithin)
	n, err := io.ReadFull(f, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return "", false
	}
	return views.StampOf(head[:n])
}
