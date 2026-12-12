package skillsync

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func paths(r Result) []string {
	var out []string
	for _, w := range r.Written {
		out = append(out, w.Path)
	}
	return out
}

func install(t *testing.T, e Env, o Options, names ...string) Result {
	t.Helper()
	r, err := Install(e, names, o)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestInstallWritesEveryFoundAgentOnceAndNeverTwoCopies(t *testing.T) {
	e := machine(t, "codex", "gemini", "cursor")
	r := install(t, e, Options{})
	shared := e.home(".agents", "skills")
	want := []string{filepath.Join(shared, "pmo-alpha", "SKILL.md"), filepath.Join(shared, "pmo-beta", "SKILL.md")}
	if !slices.Equal(paths(r), want) {
		t.Fatalf("written %v, want %v", paths(r), want)
	}
	if !slices.Equal(r.Written[0].Agents, []string{"codex", "gemini", "cursor"}) || r.Written[0].Action != "wrote" {
		t.Errorf("%+v", r.Written[0])
	}
	if len(r.Skipped) != 0 {
		t.Errorf("skipped %+v", r.Skipped)
	}
	if _, err := os.Stat(e.home(".cursor", "skills")); err == nil {
		t.Error("Cursor got a second copy")
	}
	got, err := os.ReadFile(filepath.Clean(want[0]))
	if err != nil || !strings.HasSuffix(string(got), "<!-- pmo-skill: 1.2.3 -->\n") {
		t.Errorf("file %q, %v", got, err)
	}
	if again := install(t, e, Options{}); len(again.Written) != 0 {
		t.Errorf("a second install wrote %v", paths(again))
	}
}

func TestInstallLeavesAnAgentNotFoundAndWritesAgentsThatAreNamed(t *testing.T) {
	e := machine(t)
	if r := install(t, e, Options{}); len(r.Written)+len(r.Skipped) != 0 {
		t.Errorf("an empty machine: %+v", r)
	}
	r := install(t, e, Options{}, "cursor")
	if len(r.Written) != 2 || !strings.HasPrefix(r.Written[0].Path, e.home(".agents", "skills")) {
		t.Errorf("%+v", r)
	}
}

func TestACursorCopyInTheCursorFolderServesCursorSoItGetsNoSecond(t *testing.T) {
	e := machine(t, "cursor")
	own := e.home(".cursor", "skills")
	put(t, filepath.Join(own, "pmo-alpha", "SKILL.md"), string(render([]byte("old"), "pmo-alpha", "0.1.5")))
	r := install(t, e, Options{})
	if len(r.Written) != 0 || len(r.Skipped) != 1 || r.Skipped[0].Reason != "served by "+own {
		t.Errorf("%+v", r)
	}
	if _, err := os.Stat(e.home(".agents")); err == nil {
		t.Error("Cursor got a second copy")
	}
}

func TestInstallSkipsAPluginAgentUnlessNamed(t *testing.T) {
	e := machine(t)
	put(t, e.home(".claude", "plugins", "installed_plugins.json"), `{"plugins":{"pmo@pmo":[{"scope":"user"}]}}`)
	put(t, e.home(".gemini", "config", "plugins", "pmo", "plugin.json"), `{}`)
	r := install(t, e, Options{})
	if len(r.Written) != 0 || len(r.Skipped) != 2 || r.Skipped[0].Reason != "served by plugin" {
		t.Fatalf("%+v", r)
	}
	if r := install(t, e, Options{}, "claude-code"); len(r.Written) != 2 {
		t.Errorf("a named plugin agent is not written: %+v", r)
	}
}

func TestInstallUpdatesAStaleCopyAndKeepsAForeignOne(t *testing.T) {
	e := machine(t, "codex")
	dir := e.home(".agents", "skills")
	put(t, filepath.Join(dir, "pmo-alpha", "SKILL.md"), string(render([]byte("old"), "pmo-alpha", "0.1.5")))
	put(t, filepath.Join(dir, "pmo-beta", "SKILL.md"), "my own beta\n")
	r := install(t, e, Options{})
	if len(r.Written) != 1 || r.Written[0].Skill != "pmo-alpha" {
		t.Fatalf("written %+v", r.Written)
	}
	if len(r.Skipped) != 1 || r.Skipped[0].Path != filepath.Join(dir, "pmo-beta", "SKILL.md") {
		t.Errorf("skipped %+v", r.Skipped)
	}
	if b, _ := os.ReadFile(filepath.Clean(filepath.Join(dir, "pmo-beta", "SKILL.md"))); string(b) != "my own beta\n" {
		t.Errorf("the foreign skill was replaced: %q", b)
	}
	if r := install(t, e, Options{Force: true}); len(r.Written) != 1 || r.Written[0].Skill != "pmo-beta" {
		t.Errorf("force: %+v", r)
	}
}

func TestADryRunWritesNothing(t *testing.T) {
	e := machine(t, "codex")
	r := install(t, e, Options{DryRun: true})
	if len(r.Written) != 2 || r.Written[0].Action != "would write" {
		t.Errorf("%+v", r)
	}
	if _, err := os.Stat(e.home(".agents")); err == nil {
		t.Error("a dry run made a folder")
	}
}

func TestInstallRefusesAnUnknownAgent(t *testing.T) {
	_, err := Install(machine(t), []string{"codex", "vim"}, Options{})
	if err == nil || !strings.Contains(err.Error(), `unknown agent "vim"`) || !strings.Contains(err.Error(), "claude-code") {
		t.Errorf("%v", err)
	}
}

func TestAFailedWriteLeavesNoHalfFile(t *testing.T) {
	e := machine(t, "codex")
	dir := e.home(".agents", "skills")
	put(t, filepath.Join(dir, "pmo-alpha"), "a file where a folder should be")
	if _, err := Install(e, nil, Options{}); err == nil {
		t.Fatal("no error")
	}
	entries, _ := os.ReadDir(dir)
	for _, ent := range entries {
		if strings.HasPrefix(ent.Name(), ".SKILL.md") {
			t.Errorf("a temp file is left: %s", ent.Name())
		}
	}
}

func TestAnAgentThatIsNotFoundIsLeftOutEvenWhenItsFolderIsFilled(t *testing.T) {
	e := machine(t, "codex")
	install(t, e, Options{})
	put(t, filepath.Join(e.home(".agents", "skills"), "pmo-alpha", "SKILL.md"), string(render([]byte("old"), "pmo-alpha", "0.1.5")))
	r := install(t, e, Options{})
	if len(r.Written) != 1 || !slices.Equal(r.Written[0].Agents, []string{"codex"}) {
		t.Errorf("%+v", r.Written)
	}
}
