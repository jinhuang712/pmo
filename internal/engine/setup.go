package engine

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/render"
	"github.com/jinhuang712/pmo/internal/store"
)

const (
	// attrLine tells git to merge a store in text form with pmo.
	attrLine = "*.pmo merge=" + storeDriver
	// packedAttrLine tells git that a packed store is binary, so git never merges it line by line or prints its
	// bytes, and still merges it with pmo and shows its diff as text. binary unsets merge and diff, and the two
	// after it set them again.
	packedAttrLine = "*.pmo binary merge=" + storeDriver + " diff=" + storeDriver
	storeDriver    = "pmo"
	docDriver      = render.DocDriver
	attrsDriver    = render.AttrsDriver
	attrsAttrLine  = render.AttrsLine
)

// Init creates project.pmo in the start folder when there is none and, in a git repository, wires git to merge
// it with pmo. A new store is of the newest version of the format, packed, so it needs no upgrade; a store that is
// there already is left as it is, whatever its version and form. It gives one sentence for each thing it did.
func (e *Engine) Init() ([]string, error) {
	dir, err := filepath.Abs(e.startDir())
	if err != nil {
		return nil, err
	}
	done := []string{}
	path := filepath.Join(dir, store.FileName)
	if _, err := os.Stat(path); os.IsNotExist(err) {
		m := store.New()
		m.Pack()
		data, err := m.File()
		if err != nil {
			return nil, fail("%w", err)
		}
		if err := store.WriteAtomic(path, data); err != nil {
			return nil, fail("%w", err)
		}
		done = append(done, "created "+store.FileName)
	}
	if inGitRepo(dir) {
		more, err := e.wireGit(dir)
		if err != nil {
			return nil, err
		}
		done = append(done, more...)
	}
	return done, nil
}

// fileLine is a line that init makes sure a file holds.
type fileLine struct{ file, line, said string }

// wireGit writes the attribute lines and the ignore line, sets the merge drivers and writes the hooks.
func (e *Engine) wireGit(dir string) ([]string, error) {
	done, err := e.wireFiles(dir)
	if err != nil {
		return nil, err
	}
	block, err := e.wireBlock(dir)
	if err != nil {
		return nil, err
	}
	have := readGitConfig(dir)
	drivers, err := wireDrivers(dir, have)
	if err != nil {
		return nil, err
	}
	hooks, err := wireHooks(dir, have)
	return slices.Concat(done, block, drivers, hooks), err
}

func (e *Engine) wireFiles(dir string) ([]string, error) {
	done, err := wireAttrLine(dir)
	if err != nil {
		return nil, fail("%w", err)
	}
	lines := []fileLine{
		{".gitattributes", attrsAttrLine, "added `" + attrsAttrLine + "` to .gitattributes"},
		{".gitignore", store.LockName, "added " + store.LockName + " to .gitignore"},
		{".gitignore", PageName, "added " + PageName + " to .gitignore"},
	}
	for _, l := range lines {
		added, err := ensureLine(filepath.Join(dir, l.file), l.line)
		if err != nil {
			return nil, fail("%w", err)
		}
		if added {
			done = append(done, l.said)
		}
	}
	return done, nil
}

func wireDrivers(dir string, have gitConfig) ([]string, error) {
	prog, err := driverProgram()
	if err != nil {
		return nil, err
	}
	drivers := []struct{ name, command, doc string }{
		{storeDriver, prog + " merge-file %O %A %B", "pmo project store"},
		{docDriver, prog + " merge-doc %O %A %B %P", "pmo generated docs"},
		{attrsDriver, prog + " merge-attrs %O %A %B", "pmo gitattributes"},
	}
	done, err := wireDiff(dir, prog, have)
	if err != nil {
		return nil, err
	}
	for _, d := range drivers {
		set, err := setGitConfig(dir, have, "merge."+d.name+".driver", d.command)
		if err != nil {
			return nil, err
		}
		if set {
			done = append(done, "set merge."+d.name+".driver")
		}
		if _, err := setGitConfig(dir, have, "merge."+d.name+".name", d.doc); err != nil {
			return nil, err
		}
	}
	return done, nil
}

// driverProgram is how a git driver calls pmo: by name when the pmo on the PATH
// is the program that is running, and by its full path otherwise.
func driverProgram() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fail("cannot find the pmo program: %w", err)
	}
	if onPath, err := exec.LookPath("pmo"); err == nil && sameFile(onPath, exe) {
		return "pmo", nil
	}
	return shellQuote(exe), nil
}

func sameFile(a, b string) bool {
	ra, errA := filepath.EvalSymlinks(a)
	rb, errB := filepath.EvalSymlinks(b)
	return errA == nil && errB == nil && ra == rb
}

// ensureLine appends the line to the file unless a line of it, or one of the others, is already there.
func ensureLine(path, line string, others ...string) (bool, error) {
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil && !os.IsNotExist(err) {
		return false, err
	}
	for l := range strings.SplitSeq(string(data), "\n") {
		if l = strings.TrimSpace(l); l == line || slices.Contains(others, l) {
			return false, nil
		}
	}
	if len(data) > 0 && !bytes.HasSuffix(data, []byte("\n")) {
		data = append(data, '\n')
	}
	data = append(data, line+"\n"...)
	return true, store.WriteAtomic(path, data)
}

// gitConfig is what the config of git holds for the keys that init reads, by their names in lower case, as git
// gives them.
type gitConfig map[string]string

// gitConfigKeys matches the keys that init reads: those of the drivers of pmo and the folder of hooks.
const gitConfigKeys = `^(diff\.pmo\.|merge\.pmo(-doc|-attrs)?\.|core\.hookspath$)`

// readGitConfig reads the keys that init reads in one git process rather than one for each, since an init or an
// upgrade asks for nine. A key that git cannot read counts as not set, as it did when each was asked for alone; a
// key that is set more than once has the last value, as git config --get gives it.
func readGitConfig(dir string) gitConfig {
	have := gitConfig{}
	out, err := gitCmd(dir, "config", "-z", "--get-regexp", gitConfigKeys).Output()
	if err != nil {
		return have
	}
	for entry := range strings.SplitSeq(strings.TrimSuffix(string(out), "\x00"), "\x00") {
		key, value, _ := strings.Cut(entry, "\n")
		have[key] = value
	}
	return have
}

// get gives the value of a key and whether it is set.
func (c gitConfig) get(key string) (string, bool) {
	v, ok := c[strings.ToLower(key)]
	return v, ok
}

// setGitConfig sets a key in the git config of the repository and reports whether it changed.
func setGitConfig(dir string, have gitConfig, key, value string) (bool, error) {
	if old, ok := have.get(key); ok && strings.TrimSpace(old) == value {
		return false, nil
	}
	if err := gitCmd(dir, "config", key, value).Run(); err != nil {
		return false, fail("git config %s: %w", key, err)
	}
	return true, nil
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// wireBlock writes the block of .gitattributes that names the docs the store makes.
func (e *Engine) wireBlock(dir string) ([]string, error) {
	storePath := filepath.Join(dir, store.FileName)
	m, err := store.Load(storePath)
	if err != nil {
		return nil, fail("%w", err)
	}
	x, err := index.Build(m, e.p)
	if err != nil {
		return nil, err
	}
	defer x.Close()
	files, err := render.Render(x, e.p)
	if err != nil {
		return nil, err
	}
	st, err := e.syncAttributes(dir, render.Names(files), syncWrite)
	if err != nil {
		return nil, err
	}
	if st.result.Action == "wrote" {
		return []string{"updated the block of docs in .gitattributes"}, nil
	}
	return nil, nil
}
