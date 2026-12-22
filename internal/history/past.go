package history

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/jinhuang712/pmo/internal/pack"
	"github.com/jinhuang712/pmo/internal/store"
)

// pastFile keeps what was read of the past, in the git folder of the working tree. A commit never changes, so what
// was read up to one stays true. Without the file, or with one that does not fit, everything is read again.
const pastFile = "pmo-times.json"

// pastForm is the form of pastFile. It goes up when the form or the way that times are read changes.
const pastForm = 13

// past is what the commits up to one say about the items.
type past struct {
	Form       int
	Store      string // the store, by its path from the top of the repository
	Commit     string // the commit that was checked out
	Blob       string // the last version of the store up to it, by the name that git has for it
	Shallow    bool   `json:"shallow,omitempty"`
	ShallowCut string `json:"shallow_cut,omitempty"`
	Steps      int    `json:"steps,omitempty"`
	Times      map[string]*Times
}

// place is where the history of a store is read.
type place struct {
	git        Git
	store      string // the path of the store from the top of the repository
	dir        string // the git folder of the working tree
	shallow    bool
	shallowCut string
	noCache    bool
	head       string // the commit that is checked out
}

// InGit reports whether git recognizes a work tree containing the store.
func InGit(git Git) bool {
	return git("rev-parse", "--is-inside-work-tree").Run() == nil
}

func find(git Git, file string) (place, error) {
	out, err := git("rev-parse", "--show-prefix", "--absolute-git-dir", "--is-shallow-repository", "HEAD").Output()
	if err != nil {
		return place{}, err
	}
	const revParseLines = 4
	lines := strings.Split(string(out), "\n")
	if len(lines) < revParseLines {
		return place{}, errors.New("git rev-parse said too little")
	}
	shallow := lines[2] == "true"
	var cut string
	var noCache bool
	if shallow {
		var ok bool
		cut, ok = shallowCutOf(lines[1])
		noCache = !ok
	}
	return place{git: git, store: lines[0] + file, dir: lines[1], shallow: shallow, shallowCut: cut, noCache: noCache, head: lines[3]}, nil
}

func readFileIn(dir, name string) ([]byte, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	return root.ReadFile(name)
}

func shallowCutOf(gitDir string) (string, bool) {
	common := gitDir
	if raw, err := readFileIn(gitDir, "commondir"); err == nil {
		if rel := strings.TrimSpace(string(raw)); rel != "" {
			if filepath.IsAbs(rel) {
				common = rel
			} else {
				common = filepath.Clean(filepath.Join(gitDir, rel))
			}
		}
	}
	b, err := readFileIn(common, "shallow")
	if err != nil {
		return "", false
	}
	cut := strings.TrimSpace(string(b))
	return cut, cut != ""
}

// remember gives the past that was kept, and the walk that goes on from it. It gives nothing when the branch no
// longer runs through the commit it was kept at.
func (p place) remember() (*past, *walk) {
	if p.noCache {
		return nil, nil
	}
	data, err := os.ReadFile(filepath.Join(p.dir, pastFile))
	if err != nil {
		return nil, nil
	}
	old := &past{}
	if json.Unmarshal(data, old) != nil || old.Form != pastForm || old.Store != p.store || old.Shallow != p.shallow || old.ShallowCut != p.shallowCut || !p.leadsOnFrom(old.Commit) {
		return nil, nil
	}
	last, file, err := p.version(old.Blob)
	if err != nil {
		return nil, nil
	}
	return old, &walk{times: old.Times, last: last, file: file, steps: old.Steps}
}

// leadsOnFrom reports whether the line of first parents from the commit that is checked out runs through this one.
func (p place) leadsOnFrom(commit string) bool {
	if commit == p.head {
		return true
	}
	out, err := p.git("rev-list", "--first-parent", "--parents", commit+".."+p.head).Output()
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	oldest := strings.Fields(lines[len(lines)-1])
	return err == nil && len(oldest) > 1 && oldest[1] == commit
}

// version reads one version of the store, and its packed file when it has one.
func (p place) version(blob string) (*store.Model, *pack.Pack, error) {
	data, err := p.git("cat-file", "blob", blob).Output()
	if err != nil {
		return nil, nil, err
	}
	return parse(data, nil, nil)
}

// keep writes down what the walk knows. Nothing is lost when that fails: the next read is only slower.
func (p place) keep(w *walk, blob string) {
	data, err := json.Marshal(past{Form: pastForm, Store: p.store, Commit: p.head, Blob: blob, Shallow: p.shallow, ShallowCut: p.shallowCut, Steps: w.steps, Times: w.times})
	if err == nil {
		_ = store.WriteAtomic(filepath.Join(p.dir, pastFile), data)
	}
}
