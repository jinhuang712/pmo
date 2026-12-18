package engine

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"

	"github.com/jinhuang712/pmo/internal/views"
)

func gitCmd(dir string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(context.Background(), "git", args...)
	cmd.Dir = dir
	return cmd
}

// folderOf is the folder of a project with its history, for the views that check the files a proof names.
func folderOf(dir string) views.Folder { return views.Folder{Dir: dir, Held: heldBy(dir)} }

// A new repository has no commit to check. An orphan branch alone
// proves nothing about refs on other branches or linked worktrees.
func emptyHistory(dir string) bool {
	gitDir := filepath.Join(dir, ".git")
	if _, state := fastHeadSHA(gitDir); state != headUnborn {
		return false
	}
	if _, err := os.Stat(filepath.Join(gitDir, "worktrees")); !os.IsNotExist(err) {
		return false
	}
	refs := filepath.Join(gitDir, "refs")
	dirs, err := os.ReadDir(refs)
	if err != nil {
		return false
	}
	for _, d := range dirs {
		if !d.IsDir() || (d.Name() != "heads" && d.Name() != "tags") {
			return false
		}
		if entries, err := os.ReadDir(filepath.Join(refs, d.Name())); err != nil || len(entries) != 0 {
			return false
		}
	}
	return true
}

// historyOf says whether the history of dir is whole, and whether it holds a commit at all: on a branch or a tag, or
// at HEAD alone, as in a clone of a commit with no branch. A HEAD on a new branch with no commit yet, beside branches
// that have commits, still has their history.
func historyOf(dir string) (whole, ok bool) {
	if emptyHistory(dir) {
		return false, false
	}
	probe, err := gitCmd(dir, "rev-parse", "--is-shallow-repository", "--all").Output()
	lines := strings.Fields(string(probe))
	if err != nil || len(lines) == 0 {
		return false, false
	}
	if len(lines) == 1 && gitCmd(dir, "rev-parse", "--verify", "-q", "HEAD").Run() != nil {
		return false, false
	}
	return lines[0] == "false", true
}

// heldBy answers which of the paths, relative to dir, git has held in any commit of any branch, and whether that history
// is whole. Git checks the requested paths together. A file a proof names that git once held and that is gone is evidence that went missing; one that a whole
// history never held is an input the proof speaks of. Outside git and before the first commit there is no history, and a
// shallow clone stops at its cut, where a file deleted before it would look like one git never held.
func heldBy(dir string) views.Held {
	return func(paths []string) (map[string]bool, bool) {
		whole, ok := historyOf(dir)
		if !ok {
			return nil, false
		}
		held, err := historicalPaths(dir, paths)
		if err != nil {
			return nil, false
		}
		if runtime.GOOS == "darwin" && len(held) != 0 {
			whole = matchPrecomposed(dir, paths, held) && whole
		}
		return held, whole
	}
}

func historicalPaths(dir string, paths []string) (map[string]bool, error) {
	args := append([]string{"--literal-pathspecs", "log", "--all", "--format=", "--name-only", "-z", "--relative", "--no-renames", "--"}, paths...)
	out, err := gitCmd(dir, args...).Output()
	if err != nil {
		return nil, err
	}
	held := map[string]bool{}
	for name := range strings.SplitSeq(string(out), "\x00") {
		if name != "" {
			held[name] = true
		}
	}
	return held, nil
}

// Git on macOS can compose a path argument before matching it, then return
// a different spelling. Let Git confirm that spelling for the specific
// literal argument. A pathspec can also match files beneath a directory.
func matchPrecomposed(dir string, paths []string, held map[string]bool) bool {
	complete := true
	for _, path := range paths {
		if held[path] || strings.IndexFunc(path, mayCompose) < 0 {
			continue
		}
		matches, err := historicalPaths(dir, []string{path})
		if err != nil {
			complete = false
			continue
		}
		if matchedFile(path, matches, held) {
			held[path] = true
		}
	}
	return complete
}

func matchedFile(path string, matches, held map[string]bool) bool {
	depth := strings.Count(path, "/")
	for name := range matches {
		if held[name] && strings.Count(name, "/") == depth {
			return true
		}
	}
	return false
}

func mayCompose(r rune) bool {
	return unicode.IsMark(r) || unicode.Is(unicode.Hangul, r)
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
