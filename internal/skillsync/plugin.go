package skillsync

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// readJSON reads a JSON file into v. It reports whether the file was there and whole.
func readJSON(path string, v any) bool {
	b, err := os.ReadFile(filepath.Clean(path))
	return err == nil && json.Unmarshal(b, v) == nil
}

// claudePlugin says whether the pmo plugin of Claude Code is installed for the user and not switched off. Claude Code
// records installed plugins in plugins/installed_plugins.json below its config folder, one list of installs for each
// "name@marketplace", and switches in settings.json under "enabledPlugins". Only a user-scope install serves every
// project; a project-scope install serves one.
func claudePlugin(e Env) bool {
	root := filepath.Dir(claudeDir(e))
	var installed struct {
		Plugins map[string]json.RawMessage `json:"plugins"`
	}
	if !readJSON(filepath.Join(root, "plugins", "installed_plugins.json"), &installed) {
		return false
	}
	var settings struct {
		Enabled map[string]bool `json:"enabledPlugins"`
	}
	readJSON(filepath.Join(root, "settings.json"), &settings)
	for key, raw := range installed.Plugins {
		if name, _, _ := strings.Cut(key, "@"); name != "pmo" {
			continue
		}
		if on, set := settings.Enabled[key]; set && !on {
			continue
		}
		if installsForUser(raw) {
			return true
		}
	}
	return false
}

// installsForUser reads the installs of one plugin: a list, or a single install in the older file, each with a scope.
func installsForUser(raw json.RawMessage) bool {
	type install struct {
		Scope string `json:"scope"`
	}
	var list []install
	if json.Unmarshal(raw, &list) != nil {
		var one install
		if json.Unmarshal(raw, &one) != nil {
			return false
		}
		list = []install{one}
	}
	for _, in := range list {
		if in.Scope == "" || in.Scope == "user" {
			return true
		}
	}
	return false
}

// antigravityPlugin says whether the pmo plugin of Antigravity is installed and on. What was seen on a machine with the
// CLI (agy 1.5.13): `agy plugin list --json` reports each plugin with its "path" ~/.gemini/config/plugins/<name> and an
// "enabled" flag, and that folder holds a manifest, plugin.json or .antigravity-plugin/plugin.json. The documentation
// (https://antigravity.google/docs/plugins) names the same folder and manifests, and the help text inside the agy
// program says: "Most discovered plugins are enabled by default; a plugin can ship switched off by declaring
// "disabled": true in its plugin.json. Whether a plugin is active is recorded in your config.json, under a plugins map
// keyed by the plugin's directory name ... config.json wins wherever it has an entry." So the folder with a manifest is
// the install, and the switch is the entry "plugins.pmo.enabled" of ~/.gemini/config/config.json, or else the
// manifest's "disabled". The list of agy itself is not run: it costs a second and the files say the same.
func antigravityPlugin(e Env) bool {
	dir := e.home(".gemini", "config", "plugins", "pmo")
	var manifest struct {
		Disabled bool `json:"disabled"`
	}
	found := false
	for _, rel := range []string{"plugin.json", filepath.Join(".antigravity-plugin", "plugin.json")} {
		if e.exists(filepath.Join(dir, rel)) {
			found = true
			readJSON(filepath.Join(dir, rel), &manifest)
			break
		}
	}
	if !found {
		return false
	}
	var cfg struct {
		Plugins map[string]struct {
			Enabled *bool `json:"enabled"`
		} `json:"plugins"`
	}
	readJSON(e.home(".gemini", "config", "config.json"), &cfg)
	if p, ok := cfg.Plugins["pmo"]; ok && p.Enabled != nil {
		return *p.Enabled
	}
	return !manifest.Disabled
}
