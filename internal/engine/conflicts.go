package engine

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/jinhuang712/pmo/internal/merge"
	"github.com/jinhuang712/pmo/internal/store"
)

// Conflicts is what is left to settle in a store that git holds as unmerged. The conflicts are worked out again
// from the three versions that git keeps, so nothing is stored for them. A store that git does not hold as
// unmerged has no conflicts, and neither has one whose conflicts the three versions no longer show.
type Conflicts struct {
	// Store is the path of the store file, from the top of the repository.
	Store string `json:"store"`
	// Unmerged says that git holds the store as unmerged.
	Unmerged bool `json:"unmerged"`
	// Operation is what git is doing: rebase, merge, cherry-pick, revert, or "" for none that pmo knows.
	Operation string `json:"operation"`
	Ours      Side   `json:"ours"`
	Theirs    Side   `json:"theirs"`
	// Missing is "ours" or "theirs" when that side has no store file, such as one that removed it.
	Missing   string     `json:"missing,omitempty"`
	Conflicts []Conflict `json:"conflicts"`
}

// Conflicts lists the conflicts of the store. It reads the three versions that git keeps of an unmerged store
// and merges them again.
func (e *Engine) Conflicts() (Conflicts, error) {
	path, err := e.storePath()
	if err != nil {
		return Conflicts{}, err
	}
	dir := filepath.Dir(path)
	out := Conflicts{Conflicts: []Conflict{}}
	stages, full := unmergedStages(dir, filepath.Base(path))
	if len(stages) == 0 {
		return out, nil
	}
	out.Store, out.Unmerged = full, true
	versions, err := stageModels(dir, stages)
	if err != nil {
		return out, err
	}
	if stages[2] == "" {
		out.Missing = "ours"
	} else if stages[3] == "" {
		out.Missing = "theirs"
	}
	_, found, err := merge.Models(versions[0], versions[1], versions[2])
	if err != nil {
		return out, &MergeError{Err: err}
	}
	out.Conflicts = nonNil(found)
	out.Operation = operationOf(dir)
	out.Ours, out.Theirs = sidesOf(dir, out.Operation)
	return out, nil
}

// unmergedStages gives the blob that git holds for a file at stage 1, 2 and 3: the version both sides came from,
// ours and theirs. A stage is missing when a side added or removed the file. full is the path from the top of the
// repository. Where git has no unmerged entry, or there is no git, it gives none.
func unmergedStages(dir, name string) (stages map[int]string, full string) {
	out, err := gitCmd(dir, "ls-files", "-u", "-z", "--full-name", "--", name).Output()
	if err != nil {
		return nil, ""
	}
	stages = map[int]string{}
	for entry := range strings.SplitSeq(string(out), "\x00") {
		meta, path, ok := strings.Cut(entry, "\t")
		fields := strings.Fields(meta)
		if !ok || len(fields) != 3 {
			continue
		}
		if stage, err := strconv.Atoi(fields[2]); err == nil {
			stages[stage], full = fields[1], path
		}
	}
	return stages, full
}

// stageModels reads the three versions: the base, ours and theirs. A missing one is an empty store.
func stageModels(dir string, stages map[int]string) ([3]*store.Model, error) {
	var out [3]*store.Model
	for i, label := range []string{"common ancestor", "our version", "their version"} {
		var data []byte
		if sha := stages[i+1]; sha != "" {
			var err error
			if data, err = gitCmd(dir, "cat-file", "blob", sha).Output(); err != nil {
				return out, fail("reading the %s of the store from git: %w", label, err)
			}
		}
		m, err := store.ParseBase(data)
		if err != nil {
			return out, fail("the %s of the store: %w", label, err)
		}
		out[i] = m
	}
	return out, nil
}

// conflictReminders is what a check says about a store that git holds as unmerged. It stays a reminder: the
// store can be read and changed while it is unmerged, and settling a conflict is done with those commands.
func (e *Engine) conflictReminders() []Reminder {
	c, err := e.Conflicts()
	switch {
	case err != nil:
		return []Reminder{{Text: "git holds the store as unmerged, and `pmo conflicts` says why the conflicts cannot be listed", IDs: []string{}}}
	case !c.Unmerged:
		return nil
	case len(c.Conflicts) == 0:
		return []Reminder{{Text: "git holds the store as unmerged and no conflict is left; `git add " + c.Store + "` marks it as merged", IDs: []string{}}}
	}
	var ids []string
	for _, cf := range c.Conflicts {
		if !slices.Contains(ids, cf.ID) {
			ids = append(ids, cf.ID)
		}
	}
	text := "git holds the store as unmerged and " + strconv.Itoa(len(c.Conflicts)) + " conflicts are left, which `pmo conflicts` lists"
	if len(c.Conflicts) == 1 {
		text = "git holds the store as unmerged and 1 conflict is left, which `pmo conflicts` lists"
	}
	return []Reminder{{Text: text, IDs: ids}}
}
