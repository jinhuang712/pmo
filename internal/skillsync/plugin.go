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

// antigravityPlugin says whether the pmo plugin of Antigravity is installed. `agy plugin install` stages a plugin in
// ~/.gemini/config/plugins/<name>/ (https://antigravity.google/docs/plugins), and the folder holds the manifest
// plugin.json or .antigravity-plugin/plugin.json. Antigravity documents no file that lists the installed plugins, so
// the staging folder is the evidence; a "plugins.pmo.enabled: false" in ~/.gemini/config/config.json switches it off.
func antigravityPlugin(e Env) bool {
	dir := e.home(".gemini", "config", "plugins", "pmo")
	if !e.exists(filepath.Join(dir, "plugin.json")) && !e.exists(filepath.Join(dir, ".antigravity-plugin", "plugin.json")) {
		return false
	}
	var cfg struct {
		Plugins map[string]struct {
			Enabled *bool `json:"enabled"`
		} `json:"plugins"`
	}
	readJSON(e.home(".gemini", "config", "config.json"), &cfg)
	if p, ok := cfg.Plugins["pmo"]; ok && p.Enabled != nil && !*p.Enabled {
		return false
	}
	return true
}
