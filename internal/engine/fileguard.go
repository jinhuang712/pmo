package engine

import (
	"os"
	"path/filepath"
	"slices"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/render"
	"github.com/jinhuang712/pmo/internal/store"
)

// fileGuard keeps pmo from writing over a file that it did not write.
type fileGuard struct {
	p   *preset.Preset
	dir string // the folder of the store
}

// check fails when a change would put a doc in the place of such a file. old is the docs before the change, and
// allow is a path that a doc item may take all the same.
func (g fileGuard) check(before, after *index.Index, old []render.File, allow string) error {
	if err := g.refuseUnsafePaths(after); err != nil {
		return err
	}
	if err := g.refuseHandWritten(before, after, allow); err != nil {
		return err
	}
	return g.refuseTakenDoc(old, after)
}

// refuseUnsafePaths fails when a doc would be written at a path that leaves the folder of the store, or that is
// reserved, so that the change is refused before it is saved and not when its docs are written. It looks at the state
// after the change alone: a store that holds such a path is mended by the change that takes it away.
func (g fileGuard) refuseUnsafePaths(after *index.Index) error {
	rows, err := g.docRows(after)
	if err != nil {
		return err
	}
	for _, r := range rows {
		if r.Path == "" {
			continue
		}
		if err := store.Contained(g.dir, r.Path); err != nil {
			return fail("refused: %s: %v", r.ID, err)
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
		if err := store.Contained(g.dir, name); err != nil {
			return fail("refused: %s: %v", name, err)
		}
	}
	return nil
}

// refuseHandWritten fails when a doc item has taken a path that holds a file pmo did not write.
func (g fileGuard) refuseHandWritten(before, after *index.Index, allow string) error {
	old, err := g.docRows(before)
	if err != nil {
		return err
	}
	was := map[string]string{}
	for _, r := range old {
		was[r.ID] = r.Path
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
		if _, err := os.Stat(file); err == nil && !generated(file) {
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
