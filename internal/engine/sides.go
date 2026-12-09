package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Side is one of the two versions that git merges, named by what it is. git calls the two ours and theirs, and
// in a rebase they are the other way round from what a person expects: ours is the branch that is rebased onto,
// and theirs is the commit that is replayed.
type Side struct {
	Word    string `json:"word"`             // git's own word: "ours" or "theirs"
	Role    string `json:"role"`             // what the side is, in words
	Branch  string `json:"branch,omitempty"` // the branch it came from, where there is one
	Commit  string `json:"commit,omitempty"` // the short hash of its commit
	Subject string `json:"subject,omitempty"`
}

// String says the side in one line, without git's word.
func (s Side) String() string {
	if s.Commit == "" {
		return s.Role
	}
	return fmt.Sprintf("%s (%s %s)", s.Role, s.Commit, s.Subject)
}

// operations are the things that leave a file unmerged, each with the file that git writes while it runs.
var operations = []struct{ name, marker string }{
	{"rebase", "rebase-merge"},
	{"rebase", "rebase-apply/rebasing"},
	{"merge", "MERGE_HEAD"},
	{"cherry-pick", "CHERRY_PICK_HEAD"},
	{"revert", "REVERT_HEAD"},
}

// operationOf finds out what git is doing in the repository of dir, which is "" for none that it knows.
func operationOf(dir string) string {
	for _, op := range operations {
		if _, err := os.Stat(gitPath(dir, op.marker)); err == nil {
			return op.name
		}
	}
	return ""
}

// gitPath is the absolute path of a file in the git folder of dir.
func gitPath(dir, name string) string {
	out := gitText(dir, "rev-parse", "--path-format=absolute", "--git-path", name)
	if out == "" {
		return filepath.Join(dir, ".git", name)
	}
	return out
}

// gitText is the output of a git command without the line end, or "" when it fails. It is for naming things,
// where a missing name only makes the words poorer.
func gitText(dir string, args ...string) string {
	out, err := gitCmd(dir, args...).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// fileText is the first line of a file in the git folder, or "".
func fileText(dir, name string) string {
	b, err := os.ReadFile(filepath.Clean(gitPath(dir, name)))
	if err != nil {
		return ""
	}
	first, _, _ := strings.Cut(strings.TrimSpace(string(b)), "\n")
	return first
}

// commitSide fills in the short hash and the subject of a commit.
func commitSide(dir string, s Side, rev string) Side {
	out := gitText(dir, "log", "-1", "--format=%h%x00%s", rev)
	s.Commit, s.Subject, _ = strings.Cut(out, "\x00")
	return s
}

// branchesAt names the branches that point at a commit, with the branches of a remote when no local one does.
func branchesAt(dir, rev string) string {
	for _, space := range []string{"refs/heads", "refs/remotes"} {
		out := gitText(dir, "for-each-ref", "--points-at", rev, "--format=%(refname:short)", space)
		if out != "" {
			return strings.Join(strings.Split(out, "\n"), " or ")
		}
	}
	return ""
}

// sidesOf names the two sides of the operation that git is in the middle of.
func sidesOf(dir, op string) (ours, theirs Side) {
	ours, theirs = Side{Word: "ours"}, Side{Word: "theirs"}
	switch op {
	case "rebase":
		return rebaseSides(dir, ours, theirs)
	case "merge":
		ours = onBranch(dir, ours)
		theirs.Role, theirs.Branch = "the branch you merge in", branchesAt(dir, "MERGE_HEAD")
		if theirs.Branch != "" {
			theirs.Role += ", " + theirs.Branch
		}
		return ours, commitSide(dir, theirs, "MERGE_HEAD")
	case "cherry-pick":
		theirs.Role = "the commit you cherry-pick"
		return onBranch(dir, ours), commitSide(dir, theirs, "CHERRY_PICK_HEAD")
	case "revert":
		theirs.Role = "the reversal of the commit"
		return onBranch(dir, ours), commitSide(dir, theirs, "REVERT_HEAD")
	}
	ours.Role, theirs.Role = "the version that is checked out", "the version that comes in"
	return commitSide(dir, ours, "HEAD"), theirs
}

// onBranch names ours as the branch that is checked out.
func onBranch(dir string, s Side) Side {
	s.Role, s.Branch = "the branch you are on", gitText(dir, "symbolic-ref", "-q", "--short", "HEAD")
	if s.Branch != "" {
		s.Role += ", " + s.Branch
	}
	return commitSide(dir, s, "HEAD")
}

// rebaseSides names the sides of a rebase. Ours is the branch that is rebased onto, with the commits of the
// rebased branch that are already replayed on it, and theirs is the commit that is replayed now.
func rebaseSides(dir string, ours, theirs Side) (Side, Side) {
	dirName := "rebase-merge"
	if _, err := os.Stat(gitPath(dir, dirName)); err != nil {
		dirName = "rebase-apply"
	}
	onto := fileText(dir, dirName+"/onto")
	ours.Role, ours.Branch = "the branch you rebase onto", branchesAt(dir, onto)
	if ours.Branch != "" {
		ours.Role += ", " + ours.Branch
	}
	if n := gitText(dir, "rev-list", "--count", onto+"..HEAD"); n != "" && n != "0" {
		ours.Role += fmt.Sprintf(", with %s of your commits already replayed on it", n)
	}
	ours = commitSide(dir, ours, onto)
	theirs.Role, theirs.Branch = "your commit that is being replayed", strings.TrimPrefix(fileText(dir, dirName+"/head-name"), "refs/heads/")
	if theirs.Branch != "" {
		theirs.Role += ", from " + theirs.Branch
	}
	stopped := "REBASE_HEAD"
	if gitText(dir, "rev-parse", "--verify", "-q", stopped) == "" {
		stopped = fileText(dir, dirName+"/stopped-sha")
	}
	return ours, commitSide(dir, theirs, stopped)
}
