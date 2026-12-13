package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jinhuang712/pmo/internal/engine"
)

func TestTildeWritesTheHomeFolderAsATilde(t *testing.T) {
	home := filepath.Join(string(os.PathSeparator), "home", "me")
	sep := string(os.PathSeparator)
	for _, c := range []struct{ home, path, want string }{
		{home, filepath.Join(home, ".agents", "skills"), filepath.Join("~", ".agents", "skills")},
		{home + sep, filepath.Join(home, ".agents", "skills"), filepath.Join("~", ".agents", "skills")},
		{home, home + sep + sep + filepath.Join(".agents", "skills"), filepath.Join("~", ".agents", "skills")},
		{home, filepath.Join(home+"x", "skills"), filepath.Join(home+"x", "skills")},
		{home, home, home},
	} {
		if got := tilde(c.home, c.path); got != c.want {
			t.Errorf("tilde(%q, %q) = %q, want %q", c.home, c.path, got, c.want)
		}
	}
}

func TestSkillsNamesAnUnknownAgentAsAUsageError(t *testing.T) {
	var out, errb bytes.Buffer
	t.Setenv("HOME", t.TempDir())
	code := Run([]string{"skills", "install", "vim"}, Env{Stdout: &out, Stderr: &errb, Stdin: strings.NewReader("")})
	if code != ExitUsage || !strings.Contains(errb.String(), `unknown agent "vim"`) {
		t.Errorf("exit %d %q", code, errb.String())
	}
}

func TestSlicesHasFindsAState(t *testing.T) {
	rep := []engine.SkillStatus{{State: "current"}, {State: engine.SkillStale}}
	if !slicesHas(rep, engine.SkillStale) || slicesHas(rep, "blocked") {
		t.Error("slicesHas is wrong")
	}
}
