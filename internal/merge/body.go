package merge

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/jinhuang712/pmo/internal/store"
)

const (
	filePerm = 0o600
	// maxConflicts is the largest conflict count that git merge-file reports; more is an error.
	maxConflicts = 127
)

// mergeBody merges three bodies. When both sides changed it, it asks git merge-file.
func mergeBody(b, o, t string) (body string, conflict bool, err error) {
	switch {
	case o == t:
		return o, false, nil
	case o == b:
		return t, false, nil
	case t == b:
		return o, false, nil
	}
	return gitMerge(b, o, t)
}

func gitMerge(b, o, t string) (string, bool, error) {
	out, conflict, err := Text([]byte(lines(b)), []byte(lines(o)), []byte(lines(t)))
	return store.NormalizeBody(string(out)), conflict, err
}

// lines ends a non-empty body with a newline, as a file.
func lines(body string) string {
	if body == "" {
		return ""
	}
	return body + "\n"
}

// Text merges three versions of a text file line by line with git merge-file.
// On a conflict it returns the merge with markers and true.
func Text(base, ours, theirs []byte) ([]byte, bool, error) {
	return mergeFiles(base, ours, theirs, oursAndTheirs)
}

// markerStyle says what a conflict shows.
type markerStyle int

const (
	oursAndTheirs markerStyle = iota // the lines of each side
	withBase                         // and the lines both started from
)

// mergeFiles runs git merge-file on three versions.
func mergeFiles(base, ours, theirs []byte, style markerStyle) ([]byte, bool, error) {
	dir, err := os.MkdirTemp("", "pmo-merge-")
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	files := map[string][]byte{"ours": ours, "base": base, "theirs": theirs}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), data, filePerm); err != nil {
			return nil, false, err
		}
	}
	cmd := mergeCommand(style)
	cmd.Dir = dir
	out, err := cmd.Output()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return out, false, nil
	case errors.As(err, &exit) && exit.ExitCode() > 0 && exit.ExitCode() <= maxConflicts:
		return out, true, nil
	}
	return nil, false, fmt.Errorf("git merge-file: %w", err)
}

func mergeCommand(style markerStyle) *exec.Cmd {
	if style == withBase {
		return exec.CommandContext(context.Background(), "git", "merge-file", "-p", "--diff3", "-L", "ours", "-L", "base", "-L", "theirs", "ours", "base", "theirs")
	}
	return exec.CommandContext(context.Background(), "git", "merge-file", "-p", "-L", "ours", "-L", "base", "-L", "theirs", "ours", "base", "theirs")
}
