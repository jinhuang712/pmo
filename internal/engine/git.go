package engine

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
)

func gitCmd(dir string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(context.Background(), "git", args...)
	cmd.Dir = dir
	return cmd
}

// projectName is the name of the folder of the store. At the top of a git worktree it is the name of the repository,
// since a worktree is often named after a branch.
func projectName(dir string) string {
	out, err := gitCmd(dir, "rev-parse", "--path-format=absolute", "--show-prefix", "--git-common-dir").Output()
	prefix, common, ok := strings.Cut(string(out), "\n")
	if repo := strings.TrimSpace(common); err == nil && ok && prefix == "" && filepath.Base(repo) == ".git" {
		return filepath.Base(filepath.Dir(repo))
	}
	return filepath.Base(dir)
}

func inGitRepo(dir string) bool {
	out, err := gitCmd(dir, "rev-parse", "--is-inside-work-tree").Output()
	return err == nil && strings.TrimSpace(string(out)) == "true"
}
