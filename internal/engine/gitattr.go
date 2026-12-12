package engine

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/jinhuang712/pmo/internal/store"
)

// wireAttrLine makes sure .gitattributes holds the line for the store in the form it has: attrLine for a store in
// text form, and packedAttrLine for a packed one, which takes the place of attrLine. A text store keeps a packed line
// that is there, since another branch may have packed the store already.
func wireAttrLine(dir string) ([]string, error) {
	file := filepath.Join(dir, ".gitattributes")
	if !storeIsPacked(filepath.Join(dir, store.FileName)) {
		added, err := ensureLine(file, attrLine, packedAttrLine)
		if err != nil || !added {
			return nil, err
		}
		return []string{"added `" + attrLine + "` to .gitattributes"}, nil
	}
	replaced, err := replaceLine(file, attrLine, packedAttrLine)
	switch {
	case err != nil:
		return nil, err
	case replaced:
		return []string{"changed `" + attrLine + "` to `" + packedAttrLine + "` in .gitattributes"}, nil
	}
	added, err := ensureLine(file, packedAttrLine)
	if err != nil || !added {
		return nil, err
	}
	return []string{"added `" + packedAttrLine + "` to .gitattributes"}, nil
}

// storeIsPacked says whether the store file is packed. A file that cannot be read is not.
func storeIsPacked(path string) bool {
	f, err := os.Open(filepath.Clean(path))
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	head := make([]byte, len("\x00pmo"))
	n, _ := f.Read(head)
	return store.IsPacked(head[:n])
}

// replaceLine puts line in the place of old in the file, and reports whether old was there.
func replaceLine(path, old, line string) (bool, error) {
	data, err := os.ReadFile(filepath.Clean(path))
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	lines := strings.Split(string(data), "\n")
	found := false
	for i, l := range lines {
		if strings.TrimSpace(l) == old {
			lines[i], found = line, true
		}
	}
	if !found {
		return false, nil
	}
	return true, store.WriteAtomic(path, []byte(strings.Join(lines, "\n")))
}

// wireDiff sets the diff driver of git for the store, so that git diff, git log -p and git show print the text form
// of a packed store.
func wireDiff(dir, prog string, have gitConfig) ([]string, error) {
	key := "diff." + storeDriver + ".textconv"
	set, err := setGitConfig(dir, have, key, prog+" text")
	if err != nil || !set {
		return nil, err
	}
	return []string{"set " + key}, nil
}
