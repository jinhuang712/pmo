package store

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

// MaxFileBytes is the most that pmo reads of one store file, or of a file that a merge driver of git hands it: 256 MiB.
// The store of a project of 5,600 items with 530 docs is under 10 MiB, so only a wrong file, such as a disk image or a
// device that never ends, meets the limit, and reading it whole would fill the memory of the machine.
const MaxFileBytes = 256 * mebibyte

const mebibyte = 1 << 20

// TooLargeError is a file over the limit. The request is wrong in itself, so it is a failure of usage.
type TooLargeError struct {
	Path string
	// Max is the limit that the file is over.
	Max int64
}

func (e *TooLargeError) Error() string {
	size := fmt.Sprintf("%d bytes", e.Max)
	if e.Max%mebibyte == 0 {
		size = fmt.Sprintf("%d MiB", e.Max/mebibyte)
	}
	return fmt.Sprintf("%s is larger than %s, the most that pmo reads of a store file", e.Path, size)
}

// ReadCapped reads the file at path whole and fails with a *TooLargeError when it is over MaxFileBytes. A regular file
// over the limit is refused before a byte is read. Other sources are stopped at the limit. A named pipe is refused.
func ReadCapped(path string) ([]byte, error) { return readCapped(path, MaxFileBytes) }

func readCapped(path string, limit int64) ([]byte, error) {
	f, st, err := openRead(path, storeInput)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	over := &TooLargeError{Path: path, Max: limit}
	if st.Mode().IsRegular() && st.Size() > limit {
		return nil, over
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, over
	}
	return data, nil
}

// OpenRegular opens a regular file for reading, following symlinks. It refuses
// named pipes before opening them and checks the opened file again in case
// the path changed.
func OpenRegular(path string) (*os.File, error) {
	f, _, err := openRead(path, regularInput)
	return f, err
}

// ReadRegular reads the contents of a regular file with the same checks as OpenRegular.
func ReadRegular(path string) ([]byte, error) {
	f, err := OpenRegular(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return io.ReadAll(f)
}

type readKind string

const (
	storeInput   readKind = "a store file"
	regularInput readKind = "a regular file"
)

func openRead(path string, kind readKind) (*os.File, os.FileInfo, error) {
	clean := filepath.Clean(path)
	// Even a nonblocking open can wake a waiting writer. Refuse a pipe without opening it when possible.
	if st, err := os.Stat(clean); err == nil {
		if err := readModeError(path, st.Mode(), kind); err != nil {
			return nil, nil, err
		}
	}
	// The path may change before open, so also check the descriptor without waiting for a writer.
	f, err := os.OpenFile(clean, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil, err
	}
	st, err := f.Stat()
	if err == nil {
		err = readModeError(path, st.Mode(), kind)
	}
	if err != nil {
		_ = f.Close()
		return nil, nil, err
	}
	return f, st, nil
}

func readModeError(path string, mode os.FileMode, kind readKind) error {
	if mode&os.ModeNamedPipe != 0 {
		return fmt.Errorf("%s: expected %s, found a named pipe", path, kind)
	}
	if kind == regularInput && !mode.IsRegular() {
		return fmt.Errorf("%s: expected %s", path, kind)
	}
	return nil
}
