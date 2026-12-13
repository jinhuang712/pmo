package skillsync

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEveryAgentNamesItsSource(t *testing.T) {
	want := "claude-code antigravity codex gemini cursor"
	var got []string
	for _, a := range Agents {
		got = append(got, a.Name)
		if !strings.HasPrefix(a.Source, "https://") {
			t.Errorf("%s has no source: %q", a.Name, a.Source)
		}
		if _, ok := Lookup(a.Name); !ok {
			t.Errorf("Lookup(%s) fails", a.Name)
		}
	}
	if strings.Join(got, " ") != want {
		t.Errorf("agents = %v, want %s", got, want)
	}
	if _, ok := Lookup("vim"); ok {
		t.Error("Lookup found an agent that is not there")
	}
}

func TestAnAgentIsFoundByItsProgramOrItsFolder(t *testing.T) {
	e := machine(t)
	if got := stateOf(t, e, "codex").State; got != StateNotFound {
		t.Fatalf("empty machine: codex is %s", got)
	}
	put(t, e.home(".codex", "config.toml"), "")
	if got := stateOf(t, e, "codex").State; got != StateMissing {
		t.Errorf("codex folder: %s", got)
	}
	e = machine(t, "gemini", "agy", "cursor-agent")
	for _, a := range []string{"gemini", "antigravity", "cursor"} {
		if got := stateOf(t, e, a).State; got != StateMissing {
			t.Errorf("%s with its program: %s", a, got)
		}
	}
}

func TestAnAgentIsFoundByItsMacApp(t *testing.T) {
	for _, c := range []struct{ agent, app string }{
		{"antigravity", "Antigravity.app"}, {"codex", "Codex.app"}, {"cursor", "Cursor.app"}, {"cursor", "Grok Build.app"},
	} {
		e := machine(t)
		system, user := t.TempDir(), e.home("Applications")
		e.Apps = []string{user, system}
		if got := stateOf(t, e, c.agent).State; got != StateNotFound {
			t.Fatalf("%s with no app: %s", c.agent, got)
		}
		for _, dir := range []string{system, user} {
			if err := os.MkdirAll(filepath.Join(dir, c.app, "Contents"), 0o750); err != nil {
				t.Fatal(err)
			}
			if got := stateOf(t, e, c.agent).State; got != StateMissing {
				t.Errorf("%s with %s in %s: %s", c.agent, c.app, dir, got)
			}
			if err := os.RemoveAll(filepath.Join(dir, c.app)); err != nil {
				t.Fatal(err)
			}
		}
	}
	e := machine(t)
	if err := os.MkdirAll(filepath.Join(e.Home, "Applications", "Cursor.app"), 0o750); err != nil {
		t.Fatal(err)
	}
	if got := stateOf(t, e, "cursor").State; got != StateNotFound {
		t.Errorf("a machine with no app folders reads %s", got)
	}
}

func TestClaudeConfigDirMovesTheClaudeFolder(t *testing.T) {
	e := machine(t)
	moved := t.TempDir()
	e.Getenv = func(k string) string {
		if k == "CLAUDE_CONFIG_DIR" {
			return moved + string(os.PathSeparator)
		}
		return ""
	}
	s := stateOf(t, e, "claude-code")
	wantDir := filepath.Join(moved, "skills")
	if s.Dir != wantDir || s.State != StateMissing {
		t.Errorf("claude-code = %+v", s)
	}
	other := t.TempDir()
	if s.Dir == filepath.Join(other, "skills") {
		t.Errorf("different directory matched %s", s.Dir)
	}
}

func TestAnAgentStandsAfterTheAgentsWhoseFolderItReads(t *testing.T) {
	e := machine(t)
	for i, a := range Agents {
		for _, r := range a.Reads {
			for j, other := range Agents {
				if other.Dir(e) == r(e) && j > i {
					t.Errorf("%s reads the folder of %s, which stands after it", a.Name, other.Name)
				}
			}
		}
	}
}
