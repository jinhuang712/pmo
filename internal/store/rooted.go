package store

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
)

// The writes and the removes of the files that a path of the store names go through os.Root: the check that a path stays
// in the folder of the store and the write are then one step, so that a link which is put in place after Contained has
// looked cannot lead the write out. A link that stays inside the folder is followed, and one that leaves it, or is absolute,
// is refused by the write itself.

// dirMode is the mode of a folder that a file needs.
const dirMode = 0o750

// tempCount makes the names of the temp files of this process differ.
var tempCount atomic.Uint64

// WriteIn writes data at rel under dir, which is a path with / in it, through a root at dir. It makes the folders on the way,
// writes a temp file beside the target and renames it over the target, and removes the temp files that killed writes of
// the same file left. A part of rel that is a link out of dir fails the write with a *LinkError, and nothing is written.
func WriteIn(dir, rel string, data []byte) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	return outOf(dir, rel, writeAtomicIn(root, rel, data))
}

// outOf says what a failed operation under dir was: a *LinkError when a part of rel leads out of dir, and the failure as it
// was otherwise.
func outOf(dir, rel string, err error) error {
	if err == nil {
		return nil
	}
	var le *LinkError
	if cerr := Contained(dir, rel); errors.As(cerr, &le) {
		return le
	}
	return err
}

func writeAtomicIn(root *os.Root, rel string, data []byte) error {
	rel = filepath.ToSlash(rel)
	mode := os.FileMode(fileMode)
	if st, err := root.Stat(rel); err == nil {
		mode = st.Mode().Perm()
	}
	folder, prefix := path.Dir(rel), "."+path.Base(rel)+tempMark
	if folder != "." {
		if err := root.MkdirAll(folder, dirMode); err != nil {
			return err
		}
	}
	removeLeftTemps(root, folder, prefix)
	tmp, name, err := createTemp(root, folder, prefix, mode)
	if err != nil {
		return err
	}
	fail := func(err error) error {
		_ = tmp.Close()
		_ = root.Remove(name)
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		return fail(err)
	}
	if err := tmp.Chmod(mode); err != nil {
		return fail(err)
	}
	if err := tmp.Sync(); err != nil {
		return fail(err)
	}
	if err := tmp.Close(); err != nil {
		return fail(err)
	}
	if err := root.Rename(name, rel); err != nil {
		_ = root.Remove(name)
		return err
	}
	return nil
}

// createTemp makes a new file for the write, named for the process that writes it, and so that no other write has it.
func createTemp(root *os.Root, folder, prefix string, mode os.FileMode) (*os.File, string, error) {
	for {
		name := path.Join(folder, prefix+strconv.Itoa(os.Getpid())+"-"+strconv.FormatUint(tempCount.Add(1), 10))
		f, err := root.OpenFile(name, os.O_RDWR|os.O_CREATE|os.O_EXCL, mode)
		if !errors.Is(err, fs.ErrExist) {
			return f, name, err
		}
	}
}

// removeLeftTemps removes the temp files in folder with this prefix whose writer no longer runs. The file of a process that
// runs stays, since two writes of one file may run at once and each needs its own. It fails silently: a file that
// is left costs nothing but its bytes, and the next write tries again.
func removeLeftTemps(root *os.Root, folder, prefix string) {
	d, err := root.Open(folder)
	if err != nil {
		return
	}
	names, _ := d.Readdirnames(-1)
	_ = d.Close()
	for _, name := range names {
		rest, ok := strings.CutPrefix(name, prefix)
		if !ok {
			continue
		}
		id, _, _ := strings.Cut(rest, "-")
		if pid, err := strconv.Atoi(id); err == nil && pid > 0 && !running(pid) {
			_ = root.Remove(path.Join(folder, name))
		}
	}
}

// RemoveIn removes the file at rel under dir through a root at dir, so that a link out of dir is refused by the remove
// itself, with a *LinkError.
func RemoveIn(dir, rel string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	return outOf(dir, rel, root.Remove(filepath.FromSlash(rel)))
}

// RenameIn gives the file at from under dir the path to, through a root at dir, so that a link out of dir is refused.
func RenameIn(dir, from, to string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	return outOf(dir, from, root.Rename(filepath.FromSlash(from), filepath.FromSlash(to)))
}

// RemoveEmptyDirsIn removes the folder at rel under dir when it is empty, and the folders above it that it empties in turn,
// up to dir. A folder that holds anything is left, and it is no failure.
func RemoveEmptyDirsIn(dir, rel string) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return
	}
	defer func() { _ = root.Close() }()
	for rel = path.Clean(filepath.ToSlash(rel)); rel != "." && rel != "/"; rel = path.Dir(rel) {
		if root.Remove(rel) != nil {
			return
		}
	}
}
