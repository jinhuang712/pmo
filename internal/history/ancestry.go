package history

import (
	"errors"
	"os/exec"
	"strings"
)

// Ancestry answers whether one commit is in the past of another. The first question reads the parents of every commit
// from git, since a dashboard asks about many pairs and a run of git for each pair costs more than all the parents.
type Ancestry struct {
	git     Git
	parents map[string][]string        // of each commit up to the one that is checked out; nil until it is read
	past    map[string]map[string]bool // the commits up to one, itself included, for each that was asked about
}

// NewAncestry readies the questions about the repository that git runs in.
func NewAncestry(git Git) *Ancestry {
	return &Ancestry{git: git, past: map[string]map[string]bool{}}
}

// Includes reports whether later has earlier in its past or is that commit, and whether git knows both.
func (a *Ancestry) Includes(earlier, later string) (included, known bool) {
	if a.parents == nil {
		a.parents = readParents(a.git)
	}
	if !a.has(earlier) || !a.has(later) {
		return a.ask(earlier, later)
	}
	if a.past[later] == nil {
		a.past[later] = a.upTo(later)
	}
	return a.past[later][earlier], true
}

func (a *Ancestry) has(commit string) bool {
	_, ok := a.parents[commit]
	return ok
}

// ask puts one pair to git. It is for a commit that the one checked out does not lead to.
func (a *Ancestry) ask(earlier, later string) (included, known bool) {
	err := a.git("merge-base", "--is-ancestor", earlier, later).Run()
	var exit *exec.ExitError
	return err == nil, err == nil || (errors.As(err, &exit) && exit.ExitCode() == 1)
}

func (a *Ancestry) upTo(commit string) map[string]bool {
	seen := map[string]bool{commit: true}
	for next := []string{commit}; len(next) > 0; {
		c := next[len(next)-1]
		next = next[:len(next)-1]
		for _, p := range a.parents[c] {
			if !seen[p] {
				seen[p] = true
				next = append(next, p)
			}
		}
	}
	return seen
}

// readParents gives the parents of each commit up to the one that is checked out. When git cannot answer it gives an
// empty map, and every pair is then asked on its own.
func readParents(git Git) map[string][]string {
	parents := map[string][]string{}
	out, err := git("rev-list", "--parents", "HEAD").Output()
	if err != nil {
		return parents
	}
	for line := range strings.Lines(string(out)) {
		if names := strings.Fields(line); len(names) > 0 {
			parents[names[0]] = names[1:]
		}
	}
	return parents
}
