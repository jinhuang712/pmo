package engine

import (
	"os"
	"path/filepath"
	"slices"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/store"
)

// Attach hangs files on an item, and Detach takes them off. A file is named from the work folder and must lie
// under the folder of the store; one to attach must be there. The result of each is an Attached.
type Attach struct {
	Ref   string
	Files []string
	Role  string
	// Dir, when it is not empty, is where the search for the store whose folder the files are taken from starts,
	// in place of the engine's own.
	Dir string
}

// Detach takes files off an item. A file to take off may be gone.
type Detach Attach

// Attached is an item and the files that hang on it now, in order.
type Attached struct {
	ID        string
	Files     []string
	FileRoles map[string]string `json:"file_roles,omitempty"`
}

func (a Attach) guarded() bool { return true }
func (d Detach) guarded() bool { return true }

func (a Attach) apply(s *session, m *store.Model, x *index.Index) (outcome, error) {
	if a.Role != "" {
		if m.Version < store.FormatVersion {
			return nil, fail("file roles require format %d; run pmo upgrade", store.FormatVersion)
		}
		if !s.e.p.ValidFileRole(a.Role) {
			return nil, usageErr("attach: unknown file role %q", a.Role)
		}
	}
	f := s.e.filesFrom(a.Dir)
	find := f.existingFile
	if m.Version >= store.FormatVersion && a.Role == "" {
		find = func(arg string) (string, error) {
			file, err := f.existingFile(arg)
			if err == nil && store.HasRoleSuffix(file) {
				return "", usageErr("attach: %q ends with reserved role suffix; pass --role or rename the file", file)
			}
			return file, err
		}
	}
	return changeFiles(m, x, a, fileChange{find, a.addFile})
}

func (d Detach) apply(s *session, m *store.Model, x *index.Index) (outcome, error) {
	f := s.e.filesFrom(d.Dir)
	return changeFiles(m, x, Attach(d), fileChange{f.namedFile, dropFile})
}

// filesFrom is the engine that finds the store the files are taken from.
func (e *Engine) filesFrom(dir string) *Engine {
	if dir == "" {
		return e
	}
	return &Engine{p: e.p, dir: dir, work: e.work, preview: e.preview}
}

// fileChange is what to do with each file that a change names.
type fileChange struct {
	find  func(arg string) (string, error) // the path from the store that a name means
	apply func(it *store.Item, file string) error
}

func changeFiles(m *store.Model, x *index.Index, a Attach, ch fileChange) (outcome, error) {
	id, err := x.Resolve(a.Ref)
	if err != nil {
		return nil, fail("%w", err)
	}
	for _, arg := range a.Files {
		file, err := ch.find(arg)
		if err != nil {
			return nil, err
		}
		if err := ch.apply(m.Items[id], file); err != nil {
			return nil, err
		}
	}
	return func(after *index.Index) (any, error) {
		r, err := rowOf(after, id)
		if err != nil {
			return nil, err
		}
		return Attached{ID: r.ID, Files: nonNil(r.Files), FileRoles: r.FileRoles}, nil
	}, nil
}

// storeDir is the folder of the store, which is the root of every path in it.
func (e *Engine) storeDir() (string, error) {
	p, err := e.storePath()
	return filepath.Dir(p), err
}

// existingFile is the path of a file that is there.
func (e *Engine) existingFile(arg string) (string, error) {
	abs, rel, err := e.underStore(arg)
	if err != nil {
		return "", err
	}
	dir, err := e.storeDir()
	if err != nil {
		return "", err
	}
	if err := store.Contained(dir, rel); err != nil {
		return "", fail("%s: %v", arg, err)
	}
	st, err := os.Stat(abs)
	if err != nil || !st.Mode().IsRegular() {
		return "", fail("%s is not a file", arg)
	}
	if err := AttachmentLimit.CheckSize(st.Size(), arg); err != nil {
		return "", err
	}
	return rel, nil
}

// namedFile is the path of a file that may be gone.
func (e *Engine) namedFile(arg string) (string, error) {
	_, rel, err := e.underStore(arg)
	return rel, err
}

func (a Attach) addFile(it *store.Item, file string) error {
	if !slices.Contains(it.Files, file) {
		it.Files = append(it.Files, file)
		slices.Sort(it.Files)
	}
	if a.Role != "" {
		it.SetFileRole(file, a.Role)
	}
	return nil
}

func dropFile(it *store.Item, file string) error {
	i := slices.Index(it.Files, file)
	if i < 0 {
		return fail("%s does not hang on %s", file, it.ID)
	}
	it.Files = slices.Delete(it.Files, i, i+1)
	it.SetFileRole(file, "")
	return nil
}

// underStore finds a file that was named from the work folder, and gives its path from the store.
func (e *Engine) underStore(arg string) (abs, rel string, err error) {
	abs = arg
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(e.workDir(), arg)
	}
	storePath, err := e.storePath()
	if err != nil {
		return "", "", err
	}
	rel, err = filepath.Rel(filepath.Dir(storePath), abs)
	if err != nil || !store.ValidPath(filepath.ToSlash(rel)) {
		return "", "", fail("%s is not a file under the folder of the store", arg)
	}
	return abs, filepath.ToSlash(rel), nil
}
