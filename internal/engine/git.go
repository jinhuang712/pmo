package engine

import (
	"context"
	"os"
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
//
// It reads the .git of the folder and runs no git, since a question such as pmo summary has to be quick: a folder
// .git is a repository at its top, and a file .git is a linked worktree, whose git folder git keeps at
// <repository>/.git/worktrees/<name>. Anything else, such as a submodule or a folder inside a repository, is named by
// itself.
func projectName(dir string) string {
	own := filepath.Base(dir)
	dotGit := filepath.Join(dir, ".git")
	st, err := os.Stat(dotGit)
	if err != nil || st.IsDir() {
		return own
	}
	link, err := os.ReadFile(filepath.Clean(dotGit))
	gitDir, ok := strings.CutPrefix(strings.TrimSpace(string(link)), "gitdir: ")
	if err != nil || !ok {
		return own
	}
	if !filepath.IsAbs(gitDir) {
		gitDir = filepath.Join(dir, gitDir)
	}
	worktrees := filepath.Dir(filepath.Clean(gitDir))
	if repo := filepath.Dir(worktrees); filepath.Base(worktrees) == "worktrees" && filepath.Base(repo) == ".git" {
		return filepath.Base(filepath.Dir(repo))
	}
	return own
}

func inGitRepo(dir string) bool {
	out, err := gitCmd(dir, "rev-parse", "--is-inside-work-tree").Output()
	return err == nil && strings.TrimSpace(string(out)) == "true"
}
