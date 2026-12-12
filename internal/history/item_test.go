package history

import (
	"context"
	"errors"
	"os/exec"
	"testing"

	"github.com/jinhuang712/pmo/internal/store"
)

// noGit is git where there is no repository: every command fails.
func noGit(...string) *exec.Cmd { return exec.CommandContext(context.Background(), "false") }

func TestOutsideGitThereIsNoHistory(t *testing.T) {
	if _, err := ItemHistory(noGit, "project.pmo", store.New(), "one", "delivers"); !errors.Is(err, ErrNoGit) {
		t.Errorf("ItemHistory: %v", err)
	}
	if _, err := StoreAt(noGit, "project.pmo", "HEAD"); !errors.Is(err, ErrNoGit) {
		t.Errorf("StoreAt: %v", err)
	}
}
