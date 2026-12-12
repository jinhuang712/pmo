package engine

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/jinhuang712/pmo/internal/store"
)

// mebibyte is the unit that the limits are set in and said in.
const mebibyte = 1 << 20

// Limit is how much pmo reads of one kind of input. Every input that a caller names, and that pmo would otherwise read
// until the end, has one: a file that is far larger than any real one is a wrong file, such as a disk image or a device
// that never ends, and reading it would fill the memory of the machine before anything could say so. A limit is high
// enough that no real input meets it. An input over its limit is refused, as a request that is wrong in itself, with
// exit code 2 and the code usage: no part of it is used.
type Limit struct {
	Bytes int64
	// Of says what the limit is for, as it stands in the message: "<what> is larger than <size>, the most that pmo reads of <of>".
	Of string
}

// The limits, in the order that CLI.md lists them.
var (
	// TextLimit is for the text of --body, --old and --new, and for a field that takes @<file> or -. The doc of a large
	// project is a few hundred KiB, so 16 MiB is many times the largest body, and still small enough to hold twice in memory.
	TextLimit = Limit{16 * mebibyte, "a body or another piece of text"}
	// ImportLimit is for the Markdown file that `pmo import` turns into items. It is the size of a doc, as TextLimit is.
	ImportLimit = Limit{16 * mebibyte, "a Markdown file to import"}
	// BatchLimit is for the whole of stdin to `pmo batch`: every command of it is read before one runs, since a batch is
	// all or nothing. It is room for hundreds of docs written as bodies in one step.
	BatchLimit = Limit{64 * mebibyte, "the commands of a batch"}
	// StoreFileLimit is for a store file: the store itself, which every command reads, a file that the merge drivers of
	// git read, and a file that `pmo replace` and `pmo text <file>` read. The store of a project of 5,600 items with 530
	// docs is under 10 MiB, so 256 MiB leaves room for projects many times larger, in text or packed. The store reads
	// its own file, so the number is the one of the store package.
	StoreFileLimit = Limit{store.MaxFileBytes, "a store file"}
	// AttachmentLimit is for a file that `pmo attach` hangs on an item. An attachment is a picture or a recording of a
	// screen, which git has to carry in every clone, so a file over 64 MiB is one that nobody means to keep in the
	// repository. pmo does not read an attachment when it attaches it, and checks the size alone.
	AttachmentLimit = Limit{64 * mebibyte, "an attachment"}
)

// tooLarge is the failure of an input over its limit.
func (l Limit) tooLarge(what string) error {
	return usageErr("%s is larger than %s, the most that pmo reads of %s", what, sizeName(l.Bytes), l.Of)
}

// sizeName says a size in the largest unit that holds it whole, such as 16 MiB.
func sizeName(n int64) string {
	if n >= mebibyte && n%mebibyte == 0 {
		return fmt.Sprintf("%d MiB", n/mebibyte)
	}
	return fmt.Sprintf("%d bytes", n)
}

// capped is a reader that fails when more than the limit can be read from it, and never pulls more than one byte past it.
type capped struct {
	r    io.Reader
	left int64
	err  error
}

// Read passes on what the source gives, and fails once more than the limit has come out of it.
func (c *capped) Read(p []byte) (int, error) {
	if c.left < 0 {
		return 0, c.err
	}
	if int64(len(p)) > c.left+1 {
		p = p[:c.left+1]
	}
	n, err := c.r.Read(p)
	c.left -= int64(n)
	if c.left < 0 {
		return 0, c.err
	}
	return n, err
}

// Capped is the reader that reads from r and fails with the failure of the limit, naming what is read, as soon as r
// holds more than the limit.
func (l Limit) Capped(r io.Reader, what string) io.Reader {
	return &capped{r: r, left: l.Bytes, err: l.tooLarge(what)}
}

// ReadAll reads r to its end, or fails when it is longer than the limit. A failure of the source is "reading <what>: <cause>".
func (l Limit) ReadAll(r io.Reader, what string) ([]byte, error) {
	data, err := io.ReadAll(l.Capped(r, what))
	return data, l.settle(err, what)
}

// ReadFile reads the file named by path in the same way. A file may lie anywhere: the limit is the only thing that
// is asked of it, since an agent passes a scratch file from a folder of its own.
func (l Limit) ReadFile(path, what string) ([]byte, error) {
	f, err := os.Open(filepath.Clean(path))
	if err != nil {
		return nil, l.settle(err, what)
	}
	defer func() { _ = f.Close() }()
	// A file that says it is over the limit is refused before a byte is read. One that says nothing, such as a device or a
	// pipe, is stopped by the reader.
	if st, err := f.Stat(); err == nil && st.Mode().IsRegular() {
		if err := l.CheckSize(st.Size(), what); err != nil {
			return nil, err
		}
	}
	data, err := io.ReadAll(l.Capped(f, what))
	return data, l.settle(err, what)
}

// settle turns the error of a read into the failure that the caller says: the failure of the limit as it is, and any
// other as "reading <what>: <cause>".
func (l Limit) settle(err error, what string) error {
	var e *Error
	switch {
	case err == nil:
		return nil
	case errors.As(err, &e):
		return err
	}
	return fail("reading %s: %w", what, err)
}

// CheckSize fails when a file of this size is over the limit, for an input that pmo does not read.
func (l Limit) CheckSize(size int64, what string) error {
	if size > l.Bytes {
		return l.tooLarge(what)
	}
	return nil
}

// Settle is for a caller that reads through Capped itself, such as a scanner of lines: it says an error of that reading as
// ReadAll does, and also the error of a line that is too long for the scanner as the failure of the limit.
func (l Limit) Settle(err error, what string, tooLong error) error {
	if tooLong != nil && errors.Is(err, tooLong) {
		return l.tooLarge(what)
	}
	return l.settle(err, what)
}
