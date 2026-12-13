package views

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
)

func uiuxReminders(x *index.Index, rows []index.Row, dir string) []Reminder {
	bases, proto := x.DesignBases(), x.PrototypeDir()
	if len(bases) == 0 && proto == "" {
		return nil
	}
	root, err := os.OpenRoot(dir)
	if err == nil {
		defer func() { _ = root.Close() }()
	}
	var out []Reminder
	if missing := missingDesignBases(root, bases); len(missing) > 0 {
		out = append(out, Reminder{Text: "design-base file is missing", IDs: missing, Files: true})
	}
	if proto != "" {
		out = append(out, prototypeReminders(root, proto, bases, rows)...)
	}
	return out
}

func missingDesignBases(root *os.Root, bases []string) []string {
	if root == nil {
		return bases
	}
	var out []string
	for _, f := range bases {
		if st, err := root.Stat(filepath.FromSlash(f)); err != nil || !st.Mode().IsRegular() {
			out = append(out, f)
		}
	}
	return out
}

func prototypeReminders(root *os.Root, dir string, bases []string, rows []index.Row) []Reminder {
	missing := []Reminder{{Text: "prototype-dir directory is missing", IDs: []string{dir}, Files: true}}
	if root == nil {
		return missing
	}
	proto, err := root.OpenRoot(filepath.FromSlash(dir))
	if err != nil {
		return missing
	}
	defer func() { _ = proto.Close() }()
	held := map[string]bool{}
	for _, b := range bases {
		held[b] = true
	}
	for _, row := range rows {
		for _, f := range row.Files {
			held[f] = true
		}
	}
	if unattached := unattachedPrototypes(proto.FS(), dir, held); len(unattached) > 0 {
		return []Reminder{{Text: "unattached prototype file in prototype-dir", IDs: unattached, Files: true}}
	}
	return nil
}

func unattachedPrototypes(files fs.FS, dir string, held map[string]bool) []string {
	var out []string
	_ = fs.WalkDir(files, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return fs.SkipDir
		}
		if entry.IsDir() {
			if entry.Name() == "assets" {
				return fs.SkipDir
			}
			return nil
		}
		file := path.Join(dir, name)
		if isPrototypePage(entry.Name()) && !held[file] {
			out = append(out, file)
		}
		return nil
	})
	return out
}

func isPrototypePage(name string) bool {
	if strings.EqualFold(name, "index.html") {
		return false
	}
	ext := strings.ToLower(path.Ext(name))
	return ext == ".html" || ext == ".htm"
}
