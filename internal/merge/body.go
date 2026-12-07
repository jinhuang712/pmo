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
	dir, err := os.MkdirTemp("", "pmo-merge-")
	if err != nil {
		return "", false, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	paths := map[string]string{"ours": o, "base": b, "theirs": t}
	for name, body := range paths {
		text := body
		if text != "" {
			text += "\n"
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), filePerm); err != nil {
			return "", false, err
		}
	}
	cmd := exec.CommandContext(context.Background(), "git", "merge-file", "-p", "-L", "ours", "-L", "base", "-L", "theirs", "ours", "base", "theirs")
	cmd.Dir = dir
	out, err := cmd.Output()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return store.NormalizeBody(string(out)), false, nil
	case errors.As(err, &exit) && exit.ExitCode() > 0 && exit.ExitCode() <= maxConflicts:
		return store.NormalizeBody(string(out)), true, nil
	}
	return "", false, fmt.Errorf("git merge-file: %w", err)
}
