package e2e

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// blankFile is a file or a folder of the blank project, held in memory.
type blankFile struct {
	path string
	mode fs.FileMode
	data []byte
}

// blankProject is what newProject makes, made once for the run and written out again for each test: a git repository
// with a store that pmo init made, packed in the run on packed stores. An init runs some twenty git processes, which
// cost more than the rest of most tests, and the tests of init make their own. git is given no template, since its
// sample hooks and the other files of the template are read by nothing here and double what each test writes.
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
	steps := [][]string{{"git", "init", "-q", "--template="}, {pmoBin, "init"}}
	if b.packed || packedRun() {
		steps = append(steps, []string{pmoBin, "upgrade"})
	}
	for _, s := range steps {
		if r := run(dir, "", s[0], s[1:]...); r.code != 0 {
			return nil, fmt.Errorf("%v: exit %d\n%s%s", s, r.code, r.out, r.err)
		}
	}
	return snapshotDir(dir)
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
