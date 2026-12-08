package cli

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/jinhuang712/pmo/internal/views"
)

// freshTries is how often keepPage writes the page while other commands change the store at the same time.
const freshTries = 3

// keepPage writes the page next to the store again when it does not show the store as it is now. A person reads the
// page and never runs pmo, so every command looks after it. It writes only a page that dashboard has made before.
// It says nothing: the command has done its work, and the next one tries again.
func (c *call) keepPage() {
	path, err := c.storePath()
	if err != nil {
		return
	}
	for range freshTries {
		stamp, err := storeStamp(path)
		if err != nil || !isBehind(filepath.Join(filepath.Dir(path), pageName), stamp) {
			return
		}
		if _, err := c.writePage(path, ""); err != nil {
			return
		}
	}
}

// keepsPage reports whether a command looks after the page. Git calls the merge drivers while the store is half merged.
func keepsPage(name string) bool { return !strings.HasPrefix(name, "merge-") }

func storeStamp(path string) (string, error) {
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return "", fail("%v", err)
	}
	return views.Stamp(data)
}

// isBehind reports whether the file is a page of pmo with another stamp.
func isBehind(page, stamp string) bool {
	f, err := os.Open(filepath.Clean(page))
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	head := make([]byte, views.StampWithin)
	n, err := io.ReadFull(f, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return false
	}
	has, ok := views.StampOf(head[:n])
	return ok && has != stamp
}
