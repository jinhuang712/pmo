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
type blankProject struct {
	once  sync.Once
	files []blankFile
	err   error
}

var blank blankProject

// copyTo writes the blank project into dir.
func (b *blankProject) copyTo(t *testing.T, dir string) {
	t.Helper()
	b.once.Do(func() { b.files, b.err = makeBlank() })
	if b.err != nil {
		t.Fatalf("the blank project: %v", b.err)
	}
	for _, f := range b.files {
		to := filepath.Join(dir, f.path)
		var err error
		if f.mode.IsDir() {
			err = os.MkdirAll(to, f.mode.Perm())
		} else {
			err = os.WriteFile(to, f.data, f.mode.Perm())
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

// makeBlank makes the blank project in a folder of its own and reads it, folders before what they hold.
func makeBlank() ([]blankFile, error) {
	dir, err := os.MkdirTemp("", "pmo-e2e-blank-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	steps := [][]string{{"git", "init", "-q", "--template="}, {pmoBin, "init"}}
	if packedRun() {
		steps = append(steps, []string{pmoBin, "upgrade"})
	}
	for _, s := range steps {
		if r := run(dir, "", s[0], s[1:]...); r.code != 0 {
			return nil, fmt.Errorf("%v: exit %d\n%s%s", s, r.code, r.out, r.err)
		}
	}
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
