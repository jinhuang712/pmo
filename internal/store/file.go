package store

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// FileName is the name of the store file.
const FileName = "project.pmo"

const (
	fileMode = 0o644 // mode of a new store file
	lockMode = 0o600
)

// LockName is the name of the lock file next to the store. pmo init puts it in .gitignore.
const LockName = "project.pmo.lock"

// ErrNoStore is returned when no project.pmo is found.
var ErrNoStore = errors.New("no project.pmo here or in any directory above; run `pmo init`")

// Find looks for project.pmo in dir and then in each directory above it.
func Find(dir string) (string, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	for {
		p := filepath.Join(dir, FileName)
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, nil
		}
		up := filepath.Dir(dir)
		if up == dir {
			return "", ErrNoStore
		}
		dir = up
	}
}

// Load reads and parses the store at path.
func Load(path string) (*Model, error) {
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return nil, err
	}
	m, err := Parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return m, nil
}

// LoadForReading reads the store at path for a question. A packed store is read without the bodies of its items,
// and the model unpacks them when Bodies is called; its items must not be read for their bodies, nor the model
// written. A store in text form is read whole.
func LoadForReading(path string) (*Model, error) {
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return nil, err
	}
	parse := Parse
	if IsPacked(data) {
		parse = parseHeads
	}
	m, err := parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return m, nil
}

// Verify reads the store at path whole and says what is wrong with the file, if anything: a line that does not read
// in a store in text form, and in a packed store a part whose checksum is wrong or an item that does not match its
// fingerprint, named.
func Verify(path string) error {
	_, err := Load(path)
	return err
}

// Update takes the lock, loads the store, calls fn, and writes the result back
// whole in one step, in the form the model has, when fn succeeds and the bytes changed. Two Updates at once
// never lose each other's change. When saved is not nil, it runs after the store
// is saved, while the lock is still held, also when fn changed nothing.
func Update(path string, fn func(m *Model) error, saved func(m *Model) error) error {
	unlock, err := Lock(path)
	if err != nil {
		return err
	}
	defer unlock()
	old, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return err
	}
	m, err := Parse(old)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if err := fn(m); err != nil {
		return err
	}
	nu, err := m.File()
	if err != nil {
		return err
	}
	if !bytes.Equal(old, nu) {
		if err := WriteAtomic(path, nu); err != nil {
			return err
		}
	}
	if saved == nil {
		return nil
	}
	return saved(m)
}

// Trial does what Update does, and writes nothing: it takes no lock, does not write the store, and says whether the
// bytes of the store would have changed. saved runs as in Update, and gets the model as it would have been written.
func Trial(path string, fn func(m *Model) error, saved func(m *Model) error) (changed bool, err error) {
	old, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return false, err
	}
	m, err := Parse(old)
	if err != nil {
		return false, fmt.Errorf("%s: %w", path, err)
	}
	if err := fn(m); err != nil {
		return false, err
	}
	nu, err := m.File()
	if err != nil {
		return false, err
	}
	changed = !bytes.Equal(old, nu)
	if saved == nil {
		return changed, nil
	}
	return changed, saved(m)
}

// Lock takes an exclusive advisory lock on the sibling lock file of path.
func Lock(path string) (unlock func(), err error) {
	f, err := os.OpenFile(filepath.Join(filepath.Dir(path), LockName), os.O_CREATE|os.O_RDWR, lockMode)
	if err != nil {
		return nil, err
	}
	for {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
		if !errors.Is(err, syscall.EINTR) {
			break
		}
	}
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}, nil
}

// tempMark follows the name of a file in the name of its temporary file, and the ID of the process that writes it
// follows the mark, so that a later write can tell the file that a killed write left.
const tempMark = ".tmp-"

// WriteAtomic writes data to a temp file in the same directory and renames it over path. It first removes the temp
// files that earlier writes of path left when they were killed.
func WriteAtomic(path string, data []byte) error {
	mode := os.FileMode(fileMode)
	if st, err := os.Stat(path); err == nil {
		mode = st.Mode().Perm()
	}
	dir := filepath.Dir(path)
	prefix := "." + filepath.Base(path) + tempMark
	removeLeftTemps(dir, prefix)
	tmp, err := os.CreateTemp(dir, prefix+strconv.Itoa(os.Getpid())+"-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	fail := func(err error) error {
		_ = tmp.Close()
		_ = os.Remove(name)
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
	if err := os.Rename(name, path); err != nil {
		return fail(err)
	}
	return nil
}

// removeLeftTemps removes the temp files with this prefix whose writer no longer runs. The file of a process that
// runs stays, since two writes of one file may run at once and each needs its own. It fails silently: a file that
// is left costs nothing but its bytes, and the next write tries again.
func removeLeftTemps(dir, prefix string) {
	d, err := os.Open(filepath.Clean(dir))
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
			_ = os.Remove(filepath.Join(dir, name))
		}
	}
}

// running says whether a process with this ID exists. One that belongs to another user counts as running.
func running(pid int) bool {
	return !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH)
}
