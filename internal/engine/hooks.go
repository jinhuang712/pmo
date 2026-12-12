package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/jinhuang712/pmo/internal/store"
)

// hookMark is in every hook that init wrote, and tells it from one of somebody else.
const hookMark = "Written by pmo init."

// hookText is a hook that writes the docs of the stores in the repository again. It keeps to those that init set up, since
// another one may be the data of a test. Git merges a doc before it knows how
// the store comes out, so a doc can be one step behind after a merge. The hook names what it wrote, and an agent commits it:
// git has fixed the tree of a merge commit before any hook runs, so no hook can put a file into it.
// A hook runs at the top of the worktree, with variables that would point the git of a store in a subfolder elsewhere.
// It never fails, since the merge is done by then.
const hookText = `#!/bin/sh
# ` + hookMark + ` It writes the generated docs again, since a merge can leave one behind the store.
[ "$1" = amend ] && exit 0
command -v {{PMO}} >/dev/null || exit 0
unset $(git rev-parse --local-env-vars)
git ls-files project.pmo '*/project.pmo' | while IFS= read -r store; do
  dir=$(dirname "$store")
  grep -qsxF -e '` + attrLine + `' -e '` + packedAttrLine + `' "$dir/.gitattributes" || continue
  {{PMO}} -C "$dir" render | while read -r action file; do
    [ "$action" = unchanged ] || echo "pmo: $action $dir/$file after the merge; commit it" >&2
  done
done
exit 0
`

// hookMode lets git run a hook.
const hookMode = 0o755

// hookFiles are the hooks that git runs after a merge and after a rebase.
var hookFiles = []string{"post-merge", "post-rewrite"}

// wireHooks writes the hooks. One that somebody else wrote is left alone, and so is a folder of hooks that the
// repository was told to use, since that folder is often a part of the project.
func wireHooks(dir string) ([]string, error) {
	if out, err := gitCmd(dir, "config", "--get", "core.hooksPath").Output(); err == nil {
		if hp := strings.TrimSpace(string(out)); hp != "" {
			return []string{fmt.Sprintf("skipped git hooks (core.hooksPath is %s; run `pmo render` after merges)", hp)}, nil
		}
		return nil, nil
	}
	out, err := gitCmd(dir, "rev-parse", "--path-format=absolute", "--git-path", "hooks").Output()
	if err != nil {
		return nil, fail("cannot find the hooks of git: %w", err)
	}
	prog, err := driverProgram()
	if err != nil {
		return nil, err
	}
	var done []string
	for _, name := range hookFiles {
		wrote, err := writeHook(filepath.Join(strings.TrimSpace(string(out)), name), strings.ReplaceAll(hookText, "{{PMO}}", prog))
		if err != nil {
			return nil, fail("%w", err)
		}
		if wrote {
			done = append(done, "wrote the git hook "+name)
		}
	}
	return done, nil
}

func writeHook(file, text string) (bool, error) {
	old, err := os.ReadFile(filepath.Clean(file))
	if err == nil && (string(old) == text || !strings.Contains(string(old), hookMark)) {
		return false, nil
	}
	if err != nil && !os.IsNotExist(err) {
		return false, err
	}
	if err := os.MkdirAll(filepath.Dir(file), dirMode); err != nil {
		return false, err
	}
	if err := store.WriteAtomic(file, []byte(text)); err != nil {
		return false, err
	}
	return true, os.Chmod(file, hookMode)
}
