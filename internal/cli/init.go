package cli

import (
	"bytes"
	"context"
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
	attrLine    = "*.pmo merge=" + storeDriver
	storeDriver = "pmo"
	docDriver   = render.DocDriver
)

// init creates project.pmo and, in a git repository, wires git to merge it with pmo.
func (c *call) init() error {
	c.flags()
	pos, err := c.parse()
	if err != nil {
		return err
	}
	if err := c.need(pos, 0, 0, "no arguments"); err != nil {
		return err
	}
	dir, err := filepath.Abs(c.startDir())
	if err != nil {
		return err
	}
	var done []string
	path := filepath.Join(dir, store.FileName)
	if _, err := os.Stat(path); os.IsNotExist(err) {
		if err := store.WriteAtomic(path, store.New().Bytes()); err != nil {
			return fail("%v", err)
		}
		done = append(done, "created "+store.FileName)
	}
	if inGitRepo(dir) {
		more, err := c.wireGit(dir)
		if err != nil {
			return err
		}
		done = append(done, more...)
	}
	if c.json {
		return c.printJSON(append([]string{}, done...))
	}
	for _, line := range done {
		c.printf("%s\n", line)
	}
	return nil
}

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

// fileLine is a line that init makes sure a file holds.
type fileLine struct{ file, line, said string }

// wireGit writes the attribute lines and the ignore line, sets the merge drivers and writes the hooks.
func (c *call) wireGit(dir string) ([]string, error) {
	done, err := c.wireFiles(dir)
	if err != nil {
		return nil, err
	}
	block, err := c.wireBlock(dir)
	if err != nil {
		return nil, err
	}
	drivers, err := wireDrivers(dir)
	if err != nil {
		return nil, err
	}
	hooks, err := wireHooks(dir)
	return slices.Concat(done, block, drivers, hooks), err
}

func (c *call) wireFiles(dir string) ([]string, error) {
	lines := []fileLine{{".gitattributes", attrLine, "added `" + attrLine + "` to .gitattributes"}}
	lines = append(lines, fileLine{".gitignore", store.LockName, "added " + store.LockName + " to .gitignore"},
		fileLine{".gitignore", pageName, "added " + pageName + " to .gitignore"})
	var done []string
	for _, l := range lines {
		added, err := ensureLine(filepath.Join(dir, l.file), l.line)
		if err != nil {
			return nil, fail("%v", err)
		}
		if added {
			done = append(done, l.said)
		}
	}
	return done, nil
}

func wireDrivers(dir string) ([]string, error) {
	prog, err := driverProgram()
	if err != nil {
		return nil, err
	}
	drivers := []struct{ name, command, doc string }{
		{storeDriver, prog + " merge-file %O %A %B", "pmo project store"},
		{docDriver, prog + " merge-doc %O %A %B %P", "pmo generated docs"},
	}
	var done []string
	for _, d := range drivers {
		set, err := setGitConfig(dir, "merge."+d.name+".driver", d.command)
		if err != nil {
			return nil, err
		}
		if set {
			done = append(done, "set merge."+d.name+".driver")
		}
		if _, err := setGitConfig(dir, "merge."+d.name+".name", d.doc); err != nil {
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
		return "", fail("cannot find the pmo program: %v", err)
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

// ensureLine appends the line to the file unless a line of it is already there.
func ensureLine(path, line string) (bool, error) {
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil && !os.IsNotExist(err) {
		return false, err
	}
	for l := range strings.SplitSeq(string(data), "\n") {
		if strings.TrimSpace(l) == line {
			return false, nil
		}
	}
	if len(data) > 0 && !bytes.HasSuffix(data, []byte("\n")) {
		data = append(data, '\n')
	}
	data = append(data, line+"\n"...)
	return true, store.WriteAtomic(path, data)
}

// setGitConfig sets a key in the git config of the repository and reports whether it changed.
func setGitConfig(dir, key, value string) (bool, error) {
	out, err := gitCmd(dir, "config", "--get", key).Output()
	if err == nil && strings.TrimSpace(string(out)) == value {
		return false, nil
	}
	if err := gitCmd(dir, "config", key, value).Run(); err != nil {
		return false, fail("git config %s: %v", key, err)
	}
	return true, nil
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// wireBlock writes the block of .gitattributes that names the docs the store makes.
func (c *call) wireBlock(dir string) ([]string, error) {
	storePath := filepath.Join(dir, store.FileName)
	m, err := store.Load(storePath)
	if err != nil {
		return nil, fail("%v", err)
	}
	x, err := index.Build(m, c.p)
	if err != nil {
		return nil, err
	}
	defer x.Close()
	files, err := render.Render(x, c.p)
	if err != nil {
		return nil, err
	}
	st, err := c.syncAttributes(dir, render.Names(files), syncWrite)
	if err != nil {
		return nil, err
	}
	if st.result.Action == "wrote" {
		return []string{"updated the block of docs in .gitattributes"}, nil
	}
	return nil, nil
}
