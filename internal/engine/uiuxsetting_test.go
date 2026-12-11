package engine_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jinhuang712/pmo/internal/engine"
)

func TestUIUXSettingsAreVersionedAndAtomic(t *testing.T) {
	e, dir := newProject(t)
	opts := engine.UIUXSettings{Base: []string{"style guide.md"}, PrototypeDir: "shots"}
	if _, err := e.SetUIUX(opts); err == nil || !strings.Contains(err.Error(), "require format 2") {
		t.Fatalf("format 1 mutation: %v", err)
	}
	if _, err := e.Upgrade(); err != nil {
		t.Fatal(err)
	}
	writeUIUXFixture(t, dir, "style guide.md")
	if _, err := e.SetUIUX(opts); err == nil || !strings.Contains(err.Error(), "not a directory") {
		t.Fatalf("missing prototype folder: %v", err)
	}
	info, err := e.UIUX()
	if err != nil || len(info.Base) != 0 || info.PrototypeDir != "" {
		t.Fatalf("failed change left settings %+v: %v", info, err)
	}
	writeUIUXFixture(t, dir, "shots/index.html")
	info, err = e.SetUIUX(opts)
	if err != nil || !slices.Equal(info.Base, opts.Base) || info.PrototypeDir != opts.PrototypeDir {
		t.Fatalf("settings %+v: %v", info, err)
	}
	if err := os.Remove(filepath.Join(dir, opts.Base[0])); err != nil {
		t.Fatal(err)
	}
	info, err = e.SetUIUX(engine.UIUXSettings{NoBase: opts.Base, NoPrototypeDir: true})
	if err != nil || len(info.Base) != 0 || info.PrototypeDir != "" {
		t.Fatalf("cleared settings %+v: %v", info, err)
	}
}

func TestUIUXRejectsDuplicateConflictingAndOutsidePaths(t *testing.T) {
	e, dir := newProject(t)
	if _, err := e.Upgrade(); err != nil {
		t.Fatal(err)
	}
	writeUIUXFixture(t, dir, "guide.md")
	outside := t.TempDir()
	writeUIUXFixture(t, outside, "guide.md")
	if err := os.Symlink(outside, filepath.Join(dir, "outside")); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		opts engine.UIUXSettings
		want string
	}{
		{engine.UIUXSettings{Base: []string{"guide.md", "./guide.md"}}, "may be given only once"},
		{engine.UIUXSettings{Base: []string{"guide.md"}, NoBase: []string{"./guide.md"}}, "may be given only once"},
		{engine.UIUXSettings{PrototypeDir: "shots", NoPrototypeDir: true}, "contradict"},
		{engine.UIUXSettings{Base: []string{"outside/guide.md"}}, "not a file under"},
		{engine.UIUXSettings{Base: []string{"outside"}}, "not a file under"},
		{engine.UIUXSettings{PrototypeDir: "outside"}, "not a directory under"},
		{engine.UIUXSettings{PrototypeDir: "guide.md"}, "not a directory under"},
	} {
		if _, err := e.SetUIUX(tt.opts); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%+v: error %v, want %q", tt.opts, err, tt.want)
		}
	}
}

func writeUIUXFixture(t *testing.T, dir, name string) {
	t.Helper()
	file := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
}
