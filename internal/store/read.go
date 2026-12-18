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
	clean := filepath.Clean(path)
	// Even a nonblocking open can wake a waiting writer. Refuse a pipe without opening it when possible.
	if st, err := os.Stat(clean); err == nil && st.Mode()&os.ModeNamedPipe != 0 {
		return nil, namedPipeError(path)
	}
	// The path may change before open, so also check the opened file without waiting for a writer.
	f, err := os.OpenFile(clean, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if st.Mode()&os.ModeNamedPipe != 0 {
		return nil, namedPipeError(path)
	}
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

func namedPipeError(path string) error {
	return fmt.Errorf("%s: expected a store file, found a named pipe", path)
}
