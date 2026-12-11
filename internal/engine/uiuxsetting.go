package engine

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/store"
)

// UIUXInfo lists the design references and the optional prototype folder.
type UIUXInfo struct {
	Base         []string `json:"base"`
	PrototypeDir string   `json:"prototype_dir,omitempty"`
}

// UIUXSettings adds or removes design references and sets or clears the prototype folder.
type UIUXSettings struct {
	Base, NoBase   []string
	PrototypeDir   string
	NoPrototypeDir bool
}

// UIUX reads the current settings.
func (e *Engine) UIUX() (UIUXInfo, error) {
	var info UIUXInfo
	err := e.read(func(_ string, x *index.Index) error {
		info = uiuxInfo(x)
		return nil
	})
	return info, err
}

func uiuxInfo(x *index.Index) UIUXInfo {
	return UIUXInfo{Base: nonNil(x.DesignBases()), PrototypeDir: x.PrototypeDir()}
}

// SetUIUX changes the settings together and returns the new values.
func (e *Engine) SetUIUX(settings UIUXSettings) (UIUXInfo, error) {
	if settings.PrototypeDir != "" && settings.NoPrototypeDir {
		return UIUXInfo{}, usageErr("uiux: --prototype-dir and --no-prototype-dir contradict each other")
	}
	if len(settings.Base)+len(settings.NoBase) == 0 && settings.PrototypeDir == "" && !settings.NoPrototypeDir {
		return e.UIUX()
	}
	s := &session{e: e}
	after, err := s.mutate(mutation{guard: guarded, fn: func(m *store.Model, _ *index.Index) error {
		return e.applyUIUX(m, settings)
	}})
	if err != nil {
		return UIUXInfo{}, err
	}
	defer after.Close()
	return uiuxInfo(after), nil
}

func (e *Engine) applyUIUX(m *store.Model, settings UIUXSettings) error {
	if m.Version < store.FormatVersion {
		return fail("UI and UX settings require format %d; run pmo upgrade", store.FormatVersion)
	}
	path, err := e.storePath()
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return fail("%v", err)
	}
	defer func() { _ = root.Close() }()
	if err := e.changeDesignBases(m, root, settings); err != nil {
		return err
	}
	return e.changePrototypeDir(m, root, settings)
}

func (e *Engine) changeDesignBases(m *store.Model, root *os.Root, settings UIUXSettings) error {
	seen := map[string]bool{}
	add, err := e.designBasePaths(settings.Base, seen)
	if err != nil {
		return err
	}
	remove, err := e.designBasePaths(settings.NoBase, seen)
	if err != nil {
		return err
	}
	for _, file := range add {
		if st, err := root.Stat(filepath.FromSlash(file)); err != nil || !st.Mode().IsRegular() {
			return fail("%s is not a file under the folder of the store", file)
		}
		m.AddSetting(store.DesignBaseSetting, file)
	}
	for _, file := range remove {
		m.RemoveSetting(store.DesignBaseSetting, file)
	}
	return nil
}

func (e *Engine) designBasePaths(args []string, seen map[string]bool) ([]string, error) {
	var files []string
	for _, arg := range args {
		file, err := e.uiuxSettingPath(arg)
		if err != nil {
			return nil, err
		}
		if seen[file] {
			return nil, usageErr("uiux: design base %q may be given only once", file)
		}
		seen[file] = true
		files = append(files, file)
	}
	return files, nil
}

func (e *Engine) changePrototypeDir(m *store.Model, root *os.Root, settings UIUXSettings) error {
	dir := ""
	if settings.PrototypeDir != "" {
		var err error
		dir, err = e.uiuxSettingPath(settings.PrototypeDir)
		if err != nil {
			return err
		}
		if st, err := root.Stat(filepath.FromSlash(dir)); err != nil || !st.IsDir() {
			return fail("%s is not a directory under the folder of the store", dir)
		}
	} else if !settings.NoPrototypeDir {
		return nil
	}
	for _, old := range m.Setting(store.PrototypeDirSetting) {
		m.RemoveSetting(store.PrototypeDirSetting, old)
	}
	if dir != "" {
		m.AddSetting(store.PrototypeDirSetting, dir)
	}
	return nil
}

func (e *Engine) uiuxSettingPath(arg string) (string, error) {
	if arg == "" {
		return "", usageErr("uiux: a path must not be empty")
	}
	file, err := e.namedFile(arg)
	if err == nil && file != strings.TrimSpace(file) {
		return "", usageErr("uiux: path %q starts or ends with whitespace", file)
	}
	return file, err
}
