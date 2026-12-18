package e2e

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/jinhuang712/pmo/internal/store"
)

// blankFile is a file or a folder of the blank project, held in memory.
type blankFile struct {
	path string
	mode fs.FileMode
	data []byte
}

// blankProject is what newProject makes, made once for the run and written out again for each test: a git repository
// that pmo init set up. In the run on text stores its store is the legacy one, of version 1 in text form, which init
// keeps as it is, so that every test of the commands still runs on that version; in the run on packed stores, and for
// newPackedProject, init makes the store, as it does in a new project, packed. An init runs some twenty git processes,
// which cost more than the rest of most tests, and the tests of init make their own. git is given no template, since
// its sample hooks and the other files of the template are read by nothing here and double what each test writes.
var (
	blank       blankProject
	blankPacked = blankProject{packed: true}
)

type blankProject struct {
	packed bool
	once   sync.Once
	files  []blankFile
	err    error
}

// writeLegacyStore writes into dir the store that pmo init made before it made packed ones: empty, of version 1, in
// text form. A test of a store of version 1 writes it before pmo init, which keeps a store that is there.
func writeLegacyStore(dir string) error {
	return os.WriteFile(filepath.Join(dir, store.FileName), store.New().Bytes(), 0o600)
}

// copyTo writes the blank project into dir.
func (b *blankProject) copyTo(t *testing.T, dir string) {
	t.Helper()
	if err := b.ensure(); err != nil {
		t.Fatalf("the blank project: %v", err)
	}
	copyBlankFiles(t, dir, b.files)
}

func (b *blankProject) ensure() error {
	b.once.Do(func() { b.files, b.err = b.build() })
	return b.err
}

func copyBlankFiles(t *testing.T, dir string, files []blankFile) {
	t.Helper()
	if err := writeBlankFiles(dir, files); err != nil {
		t.Fatal(err)
	}
}

func writeBlankFiles(dir string, files []blankFile) error {
	for _, f := range files {
		to := filepath.Join(dir, f.path)
		var err error
		if f.mode.IsDir() {
			err = os.MkdirAll(to, f.mode.Perm())
		} else {
			err = os.WriteFile(to, f.data, f.mode.Perm())
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func newPackedProject(t *testing.T) *project {
	t.Helper()
	p := &project{t: t, dir: t.TempDir()}
	blankPacked.copyTo(t, p.dir)
	return p
}

// build makes the blank project in a folder of its own and reads it, folders before what they hold.
func (b *blankProject) build() ([]blankFile, error) {
	dir, err := os.MkdirTemp("", "pmo-e2e-blank-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	packed := b.packed || packedRun()
	if r := run(dir, "", "git", "init", "-q", "--template="); r.code != 0 {
		return nil, fmt.Errorf("git init: exit %d\n%s%s", r.code, r.out, r.err)
	}
	if !packed {
		if err := writeLegacyStore(dir); err != nil {
			return nil, err
		}
	}
	if r := run(dir, "", pmoBin, "init"); r.code != 0 {
		return nil, fmt.Errorf("pmo init: exit %d\n%s%s", r.code, r.out, r.err)
	}
	data, err := os.ReadFile(filepath.Clean(filepath.Join(dir, store.FileName)))
	if err != nil {
		return nil, err
	}
	if store.IsPacked(data) != packed {
		return nil, fmt.Errorf("the store of the blank project is packed %v, and the run needs %v", !packed, packed)
	}
	return snapshotDir(dir)
}

// seededProject runs fixed setup once. Each test gets a private copy of
// the files, including Git history and hooks, and the IDs or branch name
// returned by prepare. Only immutable values may be shared between tests.
func seededProject[T any](prepare func(*project) T) func(*testing.T) (*project, T) {
	var once sync.Once
	var files []blankFile
	var info T
	return func(t *testing.T) (*project, T) {
		t.Helper()
		once.Do(func() {
			p := newProject(t)
			info = prepare(p)
			snapshot, err := snapshotDir(p.dir)
			if err != nil {
				t.Fatal(err)
			}
			files = snapshot
		})
		if files == nil {
			t.Fatal("project setup failed in another test")
		}
		p := &project{t: t, dir: t.TempDir()}
		copyBlankFiles(t, p.dir, files)
		return p, info
	}
}

func snapshotDir(dir string) ([]blankFile, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	tree := root.FS()
	var files []blankFile
	err = fs.WalkDir(tree, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || path == "." {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		f := blankFile{path: path, mode: info.Mode()}
		if !d.IsDir() {
			f.data, err = fs.ReadFile(tree, path)
		}
		files = append(files, f)
		return err
	})
	return files, err
}
