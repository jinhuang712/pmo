package skillsync

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

// machine is an Env whose home is a temp folder, with two skills and no program on the PATH.
func machine(t *testing.T, programs ...string) Env {
	t.Helper()
	have := map[string]bool{}
	for _, p := range programs {
		have[p] = true
	}
	return Env{
		Home:    t.TempDir(),
		Version: "1.2.3",
		Skills: fstest.MapFS{
			"alpha/SKILL.md": {Data: []byte("---\nname: alpha\n---\n\nAlpha.\n")},
			"beta/SKILL.md":  {Data: []byte("---\nname: beta\n---\n\nBeta.\n")},
		},
		LookPath: func(n string) (string, error) {
			if have[n] {
				return "/bin/" + n, nil
			}
			return "", errors.New("not found")
		},
		Getenv: func(string) string { return "" },
	}
}

func put(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func stateOf(t *testing.T, e Env, agent string) Status {
	t.Helper()
	rep, err := Report(e)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range rep {
		if s.Agent == agent {
			return s
		}
	}
	t.Fatalf("no agent %s", agent)
	return Status{}
}
