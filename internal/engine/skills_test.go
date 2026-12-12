package engine

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// bareMachine points the home folder at a temp folder and the PATH at an empty one, so that no real agent is found and
// no file of the person who runs the test is read or written.
func bareMachine(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	return home
}

func TestSkillsAreWrittenBelowTheHomeFolderThatHomeNames(t *testing.T) {
	home := bareMachine(t)
	if got, err := SkillHome(); err != nil || got != home {
		t.Fatalf("SkillHome = %q, %v", got, err)
	}
	if err := os.Mkdir(filepath.Join(home, ".codex"), 0o750); err != nil {
		t.Fatal(err)
	}
	res, err := InstallSkills("7.7.7", nil, SkillOptions{})
	if err != nil || len(res.Written) != 3 {
		t.Fatalf("install: %v %+v", err, res)
	}
	got, err := os.ReadFile(filepath.Clean(filepath.Join(home, ".agents", "skills", "pmo", "SKILL.md")))
	if err != nil || !strings.HasSuffix(string(got), "<!-- pmo-skill: 7.7.7 -->\n") {
		t.Errorf("file: %v %.60s", err, got)
	}
	rep, err := SkillReport("7.7.8")
	if err != nil {
		t.Fatal(err)
	}
	var codex SkillStatus
	for _, s := range rep {
		if s.Agent == "codex" {
			codex = s
		}
	}
	if codex.State != SkillStale || codex.Version != "7.7.7" {
		t.Errorf("codex after an update of pmo: %+v", codex)
	}
}

func TestAnUnknownAgentIsAUsageError(t *testing.T) {
	bareMachine(t)
	_, err := InstallSkills("1", []string{"vim"}, SkillOptions{})
	if ee, ok := errors.AsType[*Error](err); !ok || !ee.Usage || !strings.Contains(ee.Msg, `unknown agent "vim"`) {
		t.Errorf("%v", err)
	}
}
