package views

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/jinhuang712/pmo/internal/testutil"
)

func TestMarkdownAnchorsLeaveAPipeUnopened(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	const rel = "notes/guide.md"
	writeAuditFile(t, dir, rel, "## Setup\n")
	f := files{dir: dir}
	if anchors, ok := f.anchorsForPath(rel); !ok || !anchors["setup"] {
		t.Fatalf("regular Markdown: %v, %v", anchors, ok)
	}
	path := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	testutil.CheckPipeUnopened(t, path, func() {
		if anchors, ok := f.anchorsForPath(rel); anchors != nil || ok {
			t.Errorf("pipe at Markdown path: %v, %v", anchors, ok)
		}
	})
}

func TestLoadI18nRefusesAPipe(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	const rel = "locale.json"
	testutil.CheckPipeUnopened(t, filepath.Join(dir, rel), func() {
		got, err := LoadI18n(dir, rel)
		if got != nil || err == nil || !strings.Contains(err.Error(), "named pipe") {
			t.Errorf("LoadI18n = %v, %v, want named pipe error", got, err)
		}
	})
}

func TestPictureLeavesASwappedPipeUnopened(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "image.png")
	testutil.CheckPipeUnopened(t, path, func() {
		a := album{}
		// The caller has the size from before the path became a pipe.
		if got := a.picture(path, 16); got != "" {
			t.Errorf("pipe picture = %q", got)
		}
	})
}

func TestProofCatalogLeavesPipesUnopened(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"pipe_test.go", "test_pipe.py", "pipe_test.rs", "pipe.test.js"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			testutil.CheckPipeUnopened(t, filepath.Join(dir, name), func() {
				checkEmptyProofCatalog(t, dir)
			})
		})
		t.Run(name+"/symlink", func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			const target = "target"
			if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
				t.Fatal(err)
			}
			testutil.CheckPipeUnopened(t, filepath.Join(dir, target), func() {
				checkEmptyProofCatalog(t, dir)
			})
		})
	}
}

func checkEmptyProofCatalog(t *testing.T, dir string) {
	t.Helper()
	cat := collectProofCatalog(dir)
	if cat.goT.has || cat.pyT.has || cat.rustT.has || cat.jsT.has {
		t.Errorf("pipe counted as a test file: %+v", cat)
	}
}

func TestProofCatalogFollowsSymlinksToRegularFiles(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for _, test := range []struct{ name, data string }{
		{"linked_test.go", "func TestGo(t *testing.T) {}\n"},
		{"test_linked.py", "def test_py():\n    pass\n"},
		{"linked_test.rs", "#[test]\nfn test_rust() {}\n"},
		{"linked.test.js", "function testJS() {}\n"},
	} {
		target := test.name + ".txt"
		writeAuditFile(t, dir, target, test.data)
		if err := os.Symlink(target, filepath.Join(dir, test.name)); err != nil {
			t.Fatal(err)
		}
	}
	cat := collectProofCatalog(dir)
	for _, test := range []struct {
		symbol string
		lang   langTests
	}{
		{"TestGo", cat.goT},
		{"test_py", cat.pyT},
		{"test_rust", cat.rustT},
		{"testJS", cat.jsT},
	} {
		if !test.lang.has || !test.lang.syms[test.symbol] {
			t.Errorf("missing %s from %+v", test.symbol, test.lang)
		}
	}
}

// The files are read side by side, and what each declares comes together whatever reader took it.
func TestProofCatalogJoinsManyFiles(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	var want []string
	for i := range 5 * scanners {
		name := "Test" + string(rune('A'+i%26)) + strconv.Itoa(i)
		want = append(want, name)
		writeAuditFile(t, dir, "p"+strconv.Itoa(i)+"/a_test.go", "package p\n\nfunc "+name+"(t *testing.T) {}\n")
	}
	writeAuditFile(t, dir, "vendor/a_test.go", "func TestVendored(t *testing.T) {}\n")
	writeAuditFile(t, dir, "web/plain.test.js", "it('has no named function', () => {})\n")
	cat := collectProofCatalog(dir)
	for _, name := range want {
		if !cat.goT.syms[name] {
			t.Errorf("missing %s", name)
		}
	}
	if len(cat.goT.syms) != len(want) || !cat.goT.has || cat.jsT.has || cat.pyT.has || cat.rustT.has {
		t.Errorf("catalog = %d Go tests, js %v, py %v, rust %v; want %d Go tests alone", len(cat.goT.syms), cat.jsT.has, cat.pyT.has, cat.rustT.has, len(want))
	}
}
