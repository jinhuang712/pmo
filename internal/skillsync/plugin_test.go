package skillsync

import (
	"path/filepath"
	"testing"
)

func TestClaudeCodePluginServesOnlyAUserInstallThatIsOn(t *testing.T) {
	for _, c := range []struct {
		name, installed, settings string
		want                      bool
	}{
		{"user install", `{"version":2,"plugins":{"pmo@pmo":[{"scope":"user"}]}}`, ``, true},
		{"other marketplace", `{"plugins":{"pmo@somewhere":[{"scope":"user"}]}}`, ``, true},
		{"project install only", `{"plugins":{"pmo@pmo":[{"scope":"project","projectPath":"/x"}]}}`, ``, false},
		{"user and project", `{"plugins":{"pmo@pmo":[{"scope":"project"},{"scope":"user"}]}}`, ``, true},
		{"old single install", `{"plugins":{"pmo@pmo":{"scope":"user"}}}`, ``, true},
		{"switched off", `{"plugins":{"pmo@pmo":[{"scope":"user"}]}}`, `{"enabledPlugins":{"pmo@pmo":false}}`, false},
		{"switched on", `{"plugins":{"pmo@pmo":[{"scope":"user"}]}}`, `{"enabledPlugins":{"pmo@pmo":true}}`, true},
		{"another plugin", `{"plugins":{"pmo-extra@x":[{"scope":"user"}],"wt@x":[{"scope":"user"}]}}`, ``, false},
		{"broken file", `{"plugins":`, ``, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := machine(t)
			put(t, e.home(".claude", "plugins", "installed_plugins.json"), c.installed)
			if c.settings != "" {
				put(t, e.home(".claude", "settings.json"), c.settings)
			}
			if got := claudePlugin(e); got != c.want {
				t.Errorf("claudePlugin = %v, want %v", got, c.want)
			}
		})
	}
	if claudePlugin(machine(t)) {
		t.Error("a machine without Claude Code has the plugin")
	}
}

func TestAntigravityPluginIsTheStagedFolderUnlessSwitchedOff(t *testing.T) {
	e := machine(t)
	if antigravityPlugin(e) {
		t.Fatal("empty machine has the plugin")
	}
	put(t, e.home(".gemini", "config", "plugins", "pmo", "README.md"), "no manifest")
	if antigravityPlugin(e) {
		t.Error("a folder without a manifest is no plugin")
	}
	put(t, e.home(".gemini", "config", "plugins", "pmo", ".antigravity-plugin", "plugin.json"), "{}")
	if !antigravityPlugin(e) {
		t.Error("the staged plugin is not found")
	}
	put(t, e.home(".gemini", "config", "config.json"), `{"plugins":{"pmo":{"enabled":false}}}`)
	if antigravityPlugin(e) {
		t.Error("a plugin that is switched off serves")
	}
	put(t, e.home(".gemini", "config", "config.json"), `{"plugins":{"other":{"enabled":false}}}`)
	if !antigravityPlugin(e) {
		t.Error("another plugin's switch turned pmo off")
	}
}

func TestAntigravityPluginSwitchIsTheConfigEntryThenTheManifest(t *testing.T) {
	e := machine(t)
	dir := e.home(".gemini", "config", "plugins", "pmo")
	put(t, filepath.Join(dir, "plugin.json"), `{"name":"pmo","disabled":true}`)
	if antigravityPlugin(e) {
		t.Error("a plugin that ships disabled serves with no entry in config.json")
	}
	put(t, e.home(".gemini", "config", "config.json"), `{"plugins":{"pmo":{"enabled":true}}}`)
	if !antigravityPlugin(e) {
		t.Error("config.json wins over the manifest")
	}
	put(t, e.home(".gemini", "config", "config.json"), `{"plugins":{"pmo":{}}}`)
	if antigravityPlugin(e) {
		t.Error("an entry without enabled falls back to the manifest")
	}
}
