package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// machine is a home folder in a temp dir and a PATH that holds no agent, so that a test never reads or writes the
// real home of the person who runs it.
type machine struct {
	t    *testing.T
	home string
	env  []string
}

func newMachine(t *testing.T) *machine {
	t.Helper()
	skipIfPacked(t, "skill installation uses an isolated home and no project store")
	home := t.TempDir()
	return &machine{t: t, home: home, env: []string{"HOME=" + home, "PATH=" + t.TempDir(), "CLAUDE_CONFIG_DIR="}}
}

func (m *machine) pmo(args ...string) result {
	return runEnv(m.home, m.env, pmoBin, args...)
}

func (m *machine) put(rel, text string) {
	m.t.Helper()
	path := filepath.Join(m.home, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		m.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		m.t.Fatal(err)
	}
}

func (m *machine) read(rel string) string {
	m.t.Helper()
	b, err := os.ReadFile(filepath.Clean(filepath.Join(m.home, rel)))
	if err != nil {
		m.t.Fatal(err)
	}
	return string(b)
}

func (m *machine) has(rel string) bool {
	_, err := os.Stat(filepath.Join(m.home, rel))
	return err == nil
}

// states reads `pmo skills` as agent -> state text.
func (m *machine) states() map[string]string {
	m.t.Helper()
	r := m.pmo("skills")
	if r.code != 0 {
		m.t.Fatalf("pmo skills: exit %d: %s", r.code, r.err)
	}
	out := map[string]string{}
	for line := range strings.SplitSeq(strings.TrimSpace(r.out), "\n") {
		f := strings.Fields(line)
		out[f[0]] = strings.Join(f[2:], " ")
	}
	return out
}

func TestSkillsSaysEveryAgentNotFoundOnABareMachine(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	got := m.states()
	for _, a := range []string{"claude-code", "antigravity", "codex", "gemini", "cursor"} {
		if got[a] != "agent not found" {
			t.Errorf("%s: %q", a, got[a])
		}
	}
	if r := m.pmo("skills", "install"); r.code != 0 || !strings.Contains(r.out, "nothing to write") {
		t.Errorf("install on a bare machine: exit %d %q", r.code, r.out)
	}
	if m.has(".agents") || m.has(".cursor") {
		t.Error("an install with no agent found wrote files")
	}
}

func TestSkillsInstallWritesOneCopyForCodexGeminiAndCursor(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	m.put(".codex/config.toml", "")
	m.put(".gemini/settings.json", "{}")
	m.put(".cursor/mcp.json", "{}")
	r := m.pmo("skills", "install")
	if r.code != 0 {
		t.Fatalf("exit %d: %s", r.code, r.err)
	}
	wantLines(t, r.out,
		"wrote ~/.agents/skills/pmo/SKILL.md  (codex, gemini, cursor)",
		"wrote ~/.agents/skills/pmo-dashboard/SKILL.md  (codex, gemini, cursor)",
	)
	entries, err := os.ReadDir(filepath.Join(m.home, ".agents", "skills"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].Name() != "pmo" || entries[1].Name() != "pmo-dashboard" {
		t.Errorf("installed skill folders: %v", entries)
	}
	if m.has(".cursor/skills") {
		t.Error("Cursor holds a second copy")
	}
	repo, err := moduleRoot()
	if err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile(filepath.Clean(filepath.Join(repo, "skills", "pmo", "SKILL.md")))
	if err != nil {
		t.Fatal(err)
	}
	got := m.read(".agents/skills/pmo/SKILL.md")
	if !strings.HasPrefix(got, string(src)) || !strings.HasSuffix(got, "\n<!-- pmo-skill: "+version(t, m)+" -->\n") {
		t.Errorf("the written skill is not the embedded one with its version:\n%s", got[len(got)-200:])
	}
	if !strings.HasPrefix(got, "---\nname: pmo\n") {
		t.Errorf("the frontmatter is not first:\n%.80s", got)
	}
	st := m.states()
	if st["codex"] != "current" || st["gemini"] != "current" || st["cursor"] != "current" {
		t.Errorf("after the install: %v", st)
	}
	if again := m.pmo("skills", "install"); strings.Contains(again.out, "wrote") || strings.Contains(again.out, "skipped") {
		t.Errorf("a second install wrote again: %q", again.out)
	}
}

func TestSkillsInstalledUnderAPrefixCarryTheirFolderNameAndTheBareNamesStayFree(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	m.put(".codex/config.toml", "")
	preserved := map[string]string{
		".agents/skills/dashboard/SKILL.md": "my own dashboard skill\n",
		".agents/skills/uiux/SKILL.md":      "my own uiux skill\n",
		".agents/skills/pmo-uiux/SKILL.md":  "---\nname: pmo-uiux\n---\n\nold\n\n<!-- pmo-skill: 0.1.17 -->\n",
	}
	for path, body := range preserved {
		m.put(path, body)
	}
	if r := m.pmo("skills", "install"); r.code != 0 || strings.Count(r.out, "wrote ") != 2 || strings.Contains(r.out, "skipped") {
		t.Fatalf("exit %d\n%s", r.code, r.out)
	}
	for _, name := range []string{"pmo", "pmo-dashboard"} {
		if got := m.read(".agents/skills/" + name + "/SKILL.md"); !strings.HasPrefix(got, "---\nname: "+name+"\n") {
			t.Errorf("%s does not carry its folder name:\n%.60s", name, got)
		}
	}
	for path, body := range preserved {
		if m.read(path) != body {
			t.Errorf("%s was changed", path)
		}
	}
	if got := m.states()["codex"]; got != "current" {
		t.Errorf("codex is %q", got)
	}
}

func TestSkillsCursorCopyInItsOwnFolderServesIt(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	m.put(".cursor/skills/pmo/SKILL.md", "---\nname: pmo\n---\n\nold\n\n<!-- pmo-skill: 0.1.5 -->\n")
	if got := m.states()["cursor"]; got != "served by ~/.cursor/skills" {
		t.Errorf("cursor is %q", got)
	}
	r := m.pmo("skills", "install")
	if m.has(".agents") || !strings.Contains(r.out, "skipped cursor: served by ~/.cursor/skills\n") {
		t.Errorf("Cursor got a second copy:\n%s", r.out)
	}
}

func version(t *testing.T, m *machine) string {
	t.Helper()
	var v struct {
		PMO string `json:"pmo"`
	}
	if err := json.Unmarshal([]byte(m.pmo("version", "--json").out), &v); err != nil {
		t.Fatal(err)
	}
	release, _, _ := strings.Cut(v.PMO, "+") // a build between releases adds its commit; skills carry the release
	return release
}

func TestSkillsTellsAStaleCopyAndInstallBringsItUp(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	m.put(".codex/config.toml", "")
	m.pmo("skills", "install")
	path := ".agents/skills/pmo-dashboard/SKILL.md"
	old := strings.Replace(m.read(path), "<!-- pmo-skill: "+version(t, m)+" -->", "<!-- pmo-skill: 0.0.1 -->", 1)
	m.put(path, old)
	if got := m.states()["codex"]; got != "stale (0.0.1)" {
		t.Errorf("codex is %q", got)
	}
	if r := m.pmo("skills"); !strings.Contains(r.err, "pmo skills install") {
		t.Errorf("no reminder on stderr: %q", r.err)
	}
	r := m.pmo("skills", "install")
	if r.code != 0 || r.out != "wrote ~/"+path+"  (codex)\n" {
		t.Errorf("install: exit %d\n%s", r.code, r.out)
	}
	if got := m.states()["codex"]; got != "current" {
		t.Errorf("codex is %q", got)
	}
}

func TestSkillsLeavesTheAgentsThatThePluginServes(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	m.put(".claude/plugins/installed_plugins.json", `{"version":2,"plugins":{"pmo@pmo":[{"scope":"user","version":"0.1.8"}]}}`)
	m.put(".gemini/config/plugins/pmo/.antigravity-plugin/plugin.json", `{"name":"pmo"}`)
	st := m.states()
	if st["claude-code"] != "served by plugin" || st["antigravity"] != "served by plugin" {
		t.Fatalf("%v", st)
	}
	r := m.pmo("skills", "install")
	if r.code != 0 || strings.Contains(r.out, "wrote") || strings.Count(r.out, "skipped") != 2 {
		t.Errorf("install: exit %d\n%s", r.code, r.out)
	}
	if m.has(".claude/skills") || m.has(".gemini/config/skills") {
		t.Error("a plugin agent got a second copy")
	}
	if r := m.pmo("skills", "install", "claude-code"); r.code != 0 || strings.Count(r.out, "wrote ~/.claude/skills/") != 2 {
		t.Errorf("a named plugin agent: exit %d\n%s", r.code, r.out)
	}
}

func TestSkillsInstallKeepsASkillThatPmoDidNotWrite(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	m.put(".codex/config.toml", "")
	m.put(".agents/skills/pmo-dashboard/SKILL.md", "my own dashboard skill\n")
	r := m.pmo("skills", "install")
	if !strings.Contains(r.out, "skipped ~/.agents/skills/pmo-dashboard/SKILL.md (codex): not written by pmo") || strings.Count(r.out, "wrote ") != 1 {
		t.Errorf("%s", r.out)
	}
	if m.read(".agents/skills/pmo-dashboard/SKILL.md") != "my own dashboard skill\n" {
		t.Error("a skill of the person was replaced")
	}
	if got := m.states()["codex"]; got != "blocked (pmo-dashboard not written by pmo)" {
		t.Errorf("codex is %q", got)
	}
	if r := m.pmo("skills", "install", "--force"); r.code != 0 || strings.Count(r.out, "wrote ") != 1 {
		t.Errorf("force: exit %d\n%s", r.code, r.out)
	}
}

func TestSkillsInstallDryRunWritesNothingAndPrintsTheLinesOfARealRun(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	m.put(".codex/config.toml", "")
	dry := m.pmo("skills", "install", "--dry-run")
	if dry.code != 0 || m.has(".agents") {
		t.Fatalf("dry run: exit %d, wrote %v", dry.code, m.has(".agents"))
	}
	if !strings.Contains(dry.err, "pmo: dry run: nothing written; would write 2 files") {
		t.Errorf("stderr %q", dry.err)
	}
	done := m.pmo("skills", "install")
	if strings.ReplaceAll(dry.out, "would write", "wrote") != done.out {
		t.Errorf("dry:\n%s\nreal:\n%s", dry.out, done.out)
	}
}

func TestSkillsSaysItAsJSON(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	m.put(".codex/config.toml", "")
	var list struct {
		Agents []struct{ Agent, Dir, State string } `json:"agents"`
	}
	if err := json.Unmarshal([]byte(m.pmo("skills", "--json").out), &list); err != nil || len(list.Agents) != 5 {
		t.Fatalf("list: %v %+v", err, list)
	}
	var done struct {
		DryRun  bool `json:"dry_run"`
		Written []struct {
			Path, Skill, Action string
			Agents              []string
		} `json:"written"`
		Skipped []any `json:"skipped"`
	}
	r := m.pmo("skills", "install", "--json", "--dry-run")
	if err := json.Unmarshal([]byte(r.out), &done); err != nil || !done.DryRun || len(done.Written) != 2 || done.Written[0].Action != "would write" {
		t.Fatalf("install: %v %+v", err, done)
	}
	if r := m.pmo("skills", "install", "--json", "--select", "written"); strings.Contains(r.out, "skipped") {
		t.Errorf("--select kept skipped: %s", r.out)
	}
}

func TestSkillsRefusesWhatItDoesNotKnow(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	for _, c := range [][]string{
		{"skills", "install", "vim"},
		{"skills", "remove"},
		{"skills", "--dry-run"},
		{"skills", "--force"},
	} {
		if r := m.pmo(c...); r.code != 2 || !failedOnly(r.out, "skills: ") {
			t.Errorf("%v: exit %d %q %q", c, r.code, r.out, r.err)
		}
	}
}

func TestSkillsIsListedInTheHelpAsACommandThatWrites(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	var h helpCommand
	if err := json.Unmarshal([]byte(m.pmo("help", "skills", "--json").out), &h); err != nil {
		t.Fatal(err)
	}
	if h.Group != "store" || h.Risk != "write" {
		t.Errorf("%+v", h)
	}
	names := map[string]bool{}
	for _, f := range h.Flags {
		names[f.Name] = true
	}
	if !names["--dry-run"] || !names["--force"] || !names["--json"] {
		t.Errorf("flags %+v", h.Flags)
	}
	if r := m.pmo("help", "skills"); !strings.Contains(r.out, "risk: write") || !strings.Contains(r.out, "claude-code, antigravity") {
		t.Errorf("%s", r.out)
	}
}
