package engine

import (
	"errors"
	"io"
	"os"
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
		return fail("%w", err)
	}
	return nil
}

// writePage makes the page and writes it, and says where.
func (e *Engine) writePage(path, out string) (string, error) {
	file, err := e.pagePath(filepath.Dir(path), out)
	if err != nil {
		return "", err
	}
	page, err := e.makePage(path, filepath.Dir(file))
	if err != nil {
		return "", err
	}
	if out == "" {
		// the page next to the store goes through a root at the folder of the store, as the docs do
		if err := store.WriteIn(filepath.Dir(path), PageName, page); err != nil {
			return "", writeFailure(err)
		}
		return file, nil
	}
	if err := os.MkdirAll(filepath.Dir(file), dirMode); err != nil {
		return "", fail("%w", err)
	}
	if err := store.WriteAtomic(file, page); err != nil {
		return "", fail("%w", err)
	}
	return file, nil
}

// makePage makes the page. The stamp is taken before the store is read, so a change in between leaves a page that counts as behind.
func (e *Engine) makePage(path, outDir string) ([]byte, error) {
	stamp, err := storeStamp(path)
	if err != nil {
		return nil, err
	}
	m, err := store.Load(path)
	if err != nil {
		return nil, fail("%w", err)
	}
	x, err := index.Build(m, e.p)
	if err != nil {
		return nil, err
	}
	defer x.Close()
	dir, now := filepath.Dir(path), time.Now()
	var i18n *views.PageI18n
	if rel := x.I18n(); rel != "" {
		i18n, err = views.LoadI18n(dir, rel)
		if err != nil {
			return nil, fail("i18n %s: %w", rel, err)
		}
	}
	times := readTimes(path, m, now)
	return views.Page(x, e.p, views.PageInput{
		Project: projectName(dir), Dir: dir, OutDir: outDir, Now: now, Stamp: stamp, Times: times,
		History: historySource(path, times), Held: heldBy(dir), I18n: i18n,
	})
}

// readTimes reads from git when each item of the store was added, changed and moved.
func readTimes(path string, m *store.Model, now time.Time) map[string]*history.Times {
	// An unborn branch has no item dates. Other branches can still hold
	// proof files, which are checked separately against all refs.
	if dir := resolveGitDir(filepath.Dir(path)); dir != "" {
		if _, state := fastHeadSHA(dir); state == headUnborn {
			return nil
		}
	}
	if m == nil {
		var err error
		m, err = store.Load(path)
		if err != nil {
			return nil
		}
	}
	if err := m.Hydrate(); err != nil {
		return nil
	}
	return history.Read(gitAt(path), path, m, now)
}

// timesOf reads dates when no complete model is at hand.
func timesOf(path string) map[string]*history.Times {
	return readTimes(path, nil, time.Now())
}

// pagePath says where the page goes: the file asked for, taken from the work folder, or the default next to the store.
func (e *Engine) pagePath(dir, out string) (string, error) {
	if out == "" {
		return filepath.Join(dir, PageName), guardWrite(dir, PageName)
	}
	if !filepath.IsAbs(out) {
		out = filepath.Join(e.workDir(), out)
	}
	file, err := filepath.Abs(out)
	if err != nil {
		return "", fail("%w", err)
	}
	return file, nil
}

// freshTries is how often KeepPage writes the page while other runs change the store at the same time.
const freshTries = 3

// KeepPage writes the page next to the store again when it does not show the store as it is now. A person reads the
// page and never runs pmo, so every run looks after it. It writes only a page that WritePage has made before.
// It says nothing and fails never: the next run tries again.
func (e *Engine) KeepPage() {
	if e.preview != nil {
		return // a preview writes nothing, and the page is a file
	}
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
		return "", fail("%w", err)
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

// DefaultI18nCatalog returns the default English dashboard translation catalog.
func DefaultI18nCatalog() views.PageI18n { return views.DefaultI18nCatalog() }

// SetI18n configures a JSON translation file and reports its unknown catalog keys.
func (e *Engine) SetI18n(file string) ([]string, error) {
	storePath, err := e.storePath()
	if err != nil {
		return nil, err
	}
	_, rel, err := e.underStore(file)
	if err != nil {
		return nil, err
	}
	i18n, err := views.LoadI18n(filepath.Dir(storePath), rel)
	if err != nil {
		return nil, fail("i18n %s: %w", file, err)
	}
	if err := e.mutateI18n(rel); err != nil {
		return nil, err
	}
	return i18n.UnknownKeys(), nil
}

// ClearI18n removes the dashboard translation setting from the store.
func (e *Engine) ClearI18n() error { return e.mutateI18n("") }

func (e *Engine) mutateI18n(rel string) error {
	s := &session{e: e}
	after, err := s.mutate(mutation{guard: guarded, fn: func(m *store.Model, _ *index.Index) error {
		if m.Version < 2 {
			if rel == "" {
				return nil
			}
			return fail("a store of version 1 has no settings; `pmo upgrade` changes it to version 2, which every clone then needs a pmo for")
		}
		for _, old := range m.Setting(store.I18nSetting) {
			m.RemoveSetting(store.I18nSetting, old)
		}
		if rel != "" {
			m.AddSetting(store.I18nSetting, rel)
		}
		return nil
	}})
	if err != nil {
		return err
	}
	after.Close()
	return nil
}
