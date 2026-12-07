package cli

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/jinhuang712/pmo/internal/store"
)

const (
	attrLine  = "*.pmo merge=pmo"
	driverKey = "merge.pmo.driver"
	nameKey   = "merge.pmo.name"
	driverDoc = "pmo project store"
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

func inGitRepo(dir string) bool {
	out, err := gitCmd(dir, "rev-parse", "--is-inside-work-tree").Output()
	return err == nil && strings.TrimSpace(string(out)) == "true"
}

// wireGit writes the attribute line and the ignore line and sets the merge driver.
func (c *call) wireGit(dir string) ([]string, error) {
	var done []string
	steps := []struct {
		file, line, said string
	}{
		{".gitattributes", attrLine, "added `" + attrLine + "` to .gitattributes"},
		{".gitignore", store.LockName, "added " + store.LockName + " to .gitignore"},
	}
	for _, s := range steps {
		added, err := ensureLine(filepath.Join(dir, s.file), s.line)
		if err != nil {
			return nil, fail("%v", err)
		}
		if added {
			done = append(done, s.said)
		}
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, fail("cannot find the pmo program: %v", err)
	}
	driver := shellQuote(exe) + " merge-file %O %A %B"
	set, err := setGitConfig(dir, driverKey, driver)
	if err != nil {
		return nil, err
	}
	if set {
		done = append(done, "set "+driverKey)
	}
	if _, err := setGitConfig(dir, nameKey, driverDoc); err != nil {
		return nil, err
	}
	return done, nil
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
