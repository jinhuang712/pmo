package engine

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/render"
)

// UnmanagedDocs lists the Markdown files under the folder of the store that pmo does not write: what is still to be
// brought into pmo, or meant to stay outside it. A file counts when git tracks it or would track it, so what
// .gitignore leaves out, such as node_modules, is no doc. The names are relative to the folder of the store, in order.
// A file that a pattern of the setting leave matches is left out, and counted in left.
func (e *Engine) UnmanagedDocs() (out []string, left int, err error) {
	err = e.read(func(path string, x *index.Index) error {
		files, err := render.Render(x, e.p)
		if err != nil {
			return err
		}
		found, err := markdownOnDisk(filepath.Dir(path))
		if err != nil {
			return err
		}
		written := map[string]bool{}
		for _, n := range render.Names(files) {
			written[n] = true
		}
		for _, f := range found {
			if !written[f] {
				out = append(out, f)
			}
		}
		out, left = leftAlone(out, x.Leaves())
		return nil
	})
	return out, left, err
}

// markdownOnDisk lists the Markdown files under dir that git tracks or does not ignore and that lie on disk, each once.
func markdownOnDisk(dir string) ([]string, error) {
	if !inGitRepo(dir) {
		return nil, fail("%s is not in a git repository, and git says which files .gitignore leaves out", dir)
	}
	raw, err := gitCmd(dir, "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--",
		":(icase)*.md", ":(icase)*.markdown").Output()
	if err != nil {
		return nil, failBecause(err, "git could not list the files: %v", err)
	}
	var out []string
	seen := map[string]bool{}
	for name := range bytes.SplitSeq(raw, []byte{0}) {
		f := string(name)
		if f == "" || seen[f] { // an unmerged file is listed once for each side
			continue
		}
		seen[f] = true
		if st, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(f))); err != nil || !st.Mode().IsRegular() {
			continue // tracked and since removed, or no plain file
		}
		out = append(out, f)
	}
	slices.Sort(out)
	return out, nil
}
