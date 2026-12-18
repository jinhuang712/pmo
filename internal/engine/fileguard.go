package engine

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/render"
	"github.com/jinhuang712/pmo/internal/store"
)

// fileGuard keeps pmo from writing over a file that it did not write.
type fileGuard struct {
	p       *preset.Preset
	dir     string            // the folder of the store
	planned map[string]string // folder spellings across this one change
}

// check fails when a change would put a doc in the place of such a file. old is the docs before the change, and
// allow is a path that a doc item may take all the same.
func (g fileGuard) check(before, after *index.Index, old []render.File, allow string) error {
	if err := g.refuseUnsafePaths(before, after); err != nil {
		return err
	}
	if err := g.refuseHandWritten(before, after, allow); err != nil {
		return err
	}
	return g.refuseTakenDoc(old, after)
}

// docPathError checks existing folders only. A missing folder may be
// created with the requested spelling, and a file can be renamed by respell.
func docPathError(dir, name string) error {
	if err := store.Contained(dir, name); err != nil {
		return err
	}
	parts := strings.Split(name, "/")
	for _, part := range parts[:len(parts)-1] {
		next := filepath.Join(dir, part)
		info, err := os.Lstat(next)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if actual := folderAlias(dir, part, info); actual != "" {
			return fmt.Errorf("path %s must use the folder spelling %s instead of %s", name, actual, part)
		}
		dir = next
	}
	return nil
}

// Only a confirmed alias is a mismatch. A searchable directory need
// not be readable, and distinct folders can differ only in case.
func folderAlias(dir, part string, info os.FileInfo) string {
	entries, _ := os.ReadDir(dir)
	for _, entry := range entries {
		if entry.Name() == part {
			return ""
		}
		if !strings.EqualFold(entry.Name(), part) {
			continue
		}
		if other, err := entry.Info(); err == nil && os.SameFile(info, other) {
			return entry.Name()
		}
	}
	return ""
}

// checkPath also compares folders that a batch will create. Until the
// first write the folder may not exist, so use the store itself to tell
// whether the project filesystem resolves both spellings to the same file.
func (g fileGuard) checkPath(name string) error {
	if err := docPathError(g.dir, name); err != nil {
		return err
	}
	for folder := path.Dir(name); folder != "."; folder = path.Dir(folder) {
		key := strings.ToLower(folder)
		if prior := g.planned[key]; prior != "" && prior != folder && foldsStoreName(g.dir) {
			return fmt.Errorf("path %s must use the folder spelling %s instead of %s", name, prior, folder)
		}
		g.planned[key] = folder
	}
	return nil
}

func foldsStoreName(dir string) bool {
	lower, err := os.Stat(filepath.Join(dir, store.FileName))
	if err != nil {
		return false
	}
	upper, err := os.Stat(filepath.Join(dir, strings.ToUpper(store.FileName)))
	return err == nil && os.SameFile(lower, upper)
}

// refuseUnsafePaths fails when a doc would be written at a path that leaves the folder of the store, or that is
// reserved, so that the change is refused before it is saved and not when its docs are written. It looks at the state
// after the change alone: a store that holds such a path is mended by the change that takes it away.
func (g fileGuard) refuseUnsafePaths(before, after *index.Index) error {
	g.planned = make(map[string]string)
	rows, err := g.docRows(after)
	if err != nil {
		return err
	}
	was, err := g.pathsOf(before)
	if err != nil {
		return err
	}
	for _, r := range rows {
		if r.Path == "" {
			continue
		}
		if err := g.checkPath(r.Path); err != nil {
			return fail("refused: %s: %s", r.ID, intoOwnFile(err, was[r.ID]))
		}
	}
	folders, err := g.folders(after)
	if err != nil {
		return err
	}
	for _, folder := range folders {
		if err := g.refuseUnsafeFolder(after, folder); err != nil {
			return err
		}
	}
	return nil
}

// refuseUnsafeFolder fails when a doc of the preset that is written in the folder would go where it must not.
func (g fileGuard) refuseUnsafeFolder(x *index.Index, folder string) error {
	for _, d := range g.p.Docs {
		name := x.DocPath(d.File, folder)
		if !render.Written(x, d) {
			continue
		}
		if err := g.checkPath(name); err != nil {
			return fail("refused: %s: %v", name, err)
		}
	}
	return nil
}

// intoOwnFile says why a doc cannot go into a folder at the path of its own file, as Guides.md to Guides.md/index.md,
// and the ways on: the same folder without the extension, or a move to an unused path first. Any other failure of the
// path is said as it is.
func intoOwnFile(err error, was string) string {
	nf, ok := errors.AsType[*store.NotFolderError](err)
	if !ok || nf.File != was {
		return err.Error()
	}
	out := fmt.Sprintf("%s is the file of this doc now, and path %s needs a folder there; ", nf.File, nf.Path)
	if base, cut := strings.CutSuffix(nf.File, path.Ext(nf.File)); cut && base != nf.File {
		out += fmt.Sprintf("use %s%s, or ", base, strings.TrimPrefix(nf.Path, nf.File))
	}
	return out + fmt.Sprintf("move the doc to an unused path first and then to %s", nf.Path)
}

// pathsOf maps each doc item to its path.
func (g fileGuard) pathsOf(x *index.Index) (map[string]string, error) {
	rows, err := g.docRows(x)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, r := range rows {
		out[r.ID] = r.Path
	}
	return out, nil
}

// refuseHandWritten fails when a doc item has taken a path that holds a file pmo did not write, or a folder.
func (g fileGuard) refuseHandWritten(before, after *index.Index, allow string) error {
	was, err := g.pathsOf(before)
	if err != nil {
		return err
	}
	now, err := g.docRows(after)
	if err != nil {
		return err
	}
	for _, r := range now {
		if r.Path == "" || r.Path == allow || was[r.ID] == r.Path {
			continue
		}
		file := filepath.Join(g.dir, filepath.FromSlash(r.Path))
		st, err := os.Stat(file)
		switch {
		case err != nil:
		case st.IsDir() && strings.HasPrefix(was[r.ID], r.Path+"/"):
			return fail("refused: %s: %s is the folder of the file of this doc now, and a doc is a file; move the doc to an unused path first and then to %s", r.ID, r.Path, r.Path)
		case st.IsDir():
			return fail("refused: %s: %s is a folder, and a doc is a file; give the doc another path", r.ID, r.Path)
		case !generated(file):
			return fail("refused: %s: %s is a file that pmo did not write; `pmo import %s` makes a doc of it, or give the doc another path", r.ID, r.Path, r.Path)
		}
	}
	return nil
}

// refuseTakenDoc fails when a change makes pmo write a doc of the preset for the first time and a file that pmo did not
// write is in its place, since that file may hold text that is nowhere else.
func (g fileGuard) refuseTakenDoc(old []render.File, after *index.Index) error {
	taken, err := g.handWritten(after)
	if err != nil || len(taken) == 0 {
		return err
	}
	files, err := render.Render(after, g.p)
	if err != nil {
		return err
	}
	now, had := render.Names(files), render.Names(old)
	for _, name := range taken {
		if slices.Contains(now, name) && !slices.Contains(had, name) {
			return fail("refused: %s is a file that pmo did not write, and this item would be written there; move the file away first, and bring what it says into items", name)
		}
	}
	return nil
}

// handWritten lists the places of the preset's docs, next to the store and in each module, that hold a file pmo did not write.
// The docs of the plan that the project does not ask for are left out: pmo does not write them, so no item can take their place.
func (g fileGuard) handWritten(x *index.Index) ([]string, error) {
	folders, err := g.folders(x)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, folder := range folders {
		for _, d := range g.p.Docs {
			name := x.DocPath(d.File, folder)
			if render.Written(x, d) && g.holdsOthersFile(name) {
				out = append(out, name)
			}
		}
	}
	return out, nil
}

// folders lists the folders that hold docs of the preset: the one next to the store, and one for each module.
func (g fileGuard) folders(x *index.Index) ([]string, error) {
	modules, err := x.List(index.Filter{Kinds: []string{g.p.KindOfRole(preset.RoleModule)}})
	if err != nil {
		return nil, err
	}
	folders := []string{""}
	for _, m := range modules {
		if m.Path != "" {
			folders = append(folders, m.Path)
		}
	}
	return folders, nil
}

// holdsOthersFile reports whether a file is at the place and pmo did not write it.
func (g fileGuard) holdsOthersFile(name string) bool {
	file := filepath.Join(g.dir, filepath.FromSlash(name))
	_, err := os.Stat(file)
	return err == nil && !generated(file)
}

// docRows lists the items that are written as the file at their path: the docs and the pages.
func (g fileGuard) docRows(x *index.Index) ([]index.Row, error) {
	var kinds []string
	for _, k := range g.p.Kinds {
		if k.IsDocFile() {
			kinds = append(kinds, k.Name)
		}
	}
	return x.List(index.Filter{Kinds: kinds})
}

func (e *Engine) checkMutation(dir string, before, after *index.Index, files []render.File, imported string) error {
	if err := e.refuseNewSince(after, before); err != nil {
		return err
	}
	guard := fileGuard{p: e.p, dir: dir}
	if err := guard.check(before, after, files, imported); err != nil || imported == "" {
		return err
	}
	// Import can replace its source only during this write. If a newer writer
	// prevents that, a later render would keep it as hand-written forever.
	_, on, err := e.docsOnDisk(dir, after)
	if err != nil {
		return err
	}
	if by := newestWriter(on); newerThan(by, e.version) {
		return fail("refused: cannot import %s because pmo %s wrote the docs; upgrade pmo and import again", imported, by)
	}
	return nil
}
