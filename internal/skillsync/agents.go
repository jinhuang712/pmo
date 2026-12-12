// Package skillsync writes the skills that pmo carries into the coding agents of a machine, and says which agent
// holds an old copy. It needs no store and no network: the agents are the files and folders that they leave on disk.
package skillsync

import (
	"io/fs"
	"os"
	"path/filepath"
)

// Env is what the sync reads about the machine, so that a test can put a machine in a temp folder.
type Env struct {
	// Home is the home folder. Every user-level folder of an agent lies below it.
	Home string
	// Version is the version of pmo that writes the files.
	Version string
	// Skills holds the skills as `<name>/SKILL.md`.
	Skills fs.FS
	// LookPath finds a program on the PATH, as exec.LookPath does.
	LookPath func(string) (string, error)
	// Getenv reads an environment variable.
	Getenv func(string) string
	// Apps are the folders that hold Mac apps, such as /Applications and ~/Applications. It is empty off macOS and
	// where a test wants a machine with no apps.
	Apps []string
}

func (e Env) home(parts ...string) string {
	return filepath.Join(append([]string{e.Home}, parts...)...)
}

func (e Env) exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// hasProgram says whether one of the programs is on the PATH.
func (e Env) hasProgram(names ...string) bool {
	for _, n := range names {
		if _, err := e.LookPath(n); err == nil {
			return true
		}
	}
	return false
}

// hasApp says whether one of the Mac apps, named as its bundle is, such as "Cursor.app", is in an app folder.
func (e Env) hasApp(names ...string) bool {
	for _, dir := range e.Apps {
		for _, n := range names {
			if e.exists(filepath.Join(dir, n)) {
				return true
			}
		}
	}
	return false
}

// Agent is a coding agent that reads skills, as a folder of `<name>/SKILL.md` below a user-level directory.
type Agent struct {
	// Name is what a person types: `pmo skills install cursor`.
	Name string
	// Source is the page of the agent's documentation that says where it reads skills. It is for the maintainer: these
	// facts live outside the repository and change often, so look here first when an agent stops finding the skills.
	Source string
	// Dir is the folder that the skills are written to.
	Dir func(Env) string
	// Reads are the other user-level folders that the agent reads skills from. Skills of pmo found there serve the
	// agent already, so that it never holds two copies.
	Reads []func(Env) string
	// Found says whether the agent is on the machine.
	Found func(Env) bool
	// Plugin says whether the pmo plugin of the agent is installed, so that the plugin serves the skills. Nil when
	// the agent has no plugin of pmo.
	Plugin func(Env) bool
}

func homeDir(parts ...string) func(Env) string {
	return func(e Env) string { return e.home(parts...) }
}

// agentsDir is the folder that Codex, Gemini CLI and Cursor all read: one copy serves all of them.
var agentsDir = homeDir(".agents", "skills")

// Agents are the agents that pmo installs skills into, in the order that `pmo skills` lists them. An agent stands after
// the agents whose folder it reads, so that an install that fills the folder has served it before it is looked at.
var Agents = []Agent{
	{
		// https://code.claude.com/docs/en/skills: personal skills are ~/.claude/skills/<name>/SKILL.md, and
		// CLAUDE_CONFIG_DIR moves the ~/.claude folder.
		Name:   "claude-code",
		Source: "https://code.claude.com/docs/en/skills",
		Dir:    claudeDir,
		Found: func(e Env) bool {
			return e.hasProgram("claude") || e.exists(filepath.Dir(claudeDir(e)))
		},
		Plugin: claudePlugin,
	},
	{
		// https://antigravity.google/docs/skills: global skills are ~/.gemini/config/skills/<name>/SKILL.md for the
		// App, the CLI (agy) and the IDE; the older ~/.gemini/antigravity/skills is still read by the IDE. The Mac app
		// is Antigravity.app: the cask "antigravity" of Homebrew installs /Applications/Antigravity.app, as it stands
		// on the machine that this was checked on.
		Name:   "antigravity",
		Source: "https://antigravity.google/docs/skills",
		Dir:    homeDir(".gemini", "config", "skills"),
		Found: func(e Env) bool {
			return e.hasProgram("agy") || e.exists(e.home(".gemini", "config")) || e.hasApp("Antigravity.app")
		},
		Plugin: antigravityPlugin,
	},
	{
		// https://developers.openai.com/codex/skills: the user scope is $HOME/.agents/skills. The Mac app is Codex.app
		// (the cask "codex-app" of Homebrew, now deprecated in favour of the ChatGPT app, which pmo does not take for
		// Codex, since ChatGPT.app is installed by people who never use Codex).
		Name:   "codex",
		Source: "https://developers.openai.com/codex/skills",
		Dir:    agentsDir,
		Found: func(e Env) bool {
			return e.hasProgram("codex") || e.exists(e.home(".codex")) || e.hasApp("Codex.app")
		},
	},
	{
		// https://geminicli.com/docs/cli/skills/: user skills are ~/.gemini/skills/ or its alias ~/.agents/skills/,
		// and the alias wins when both hold a skill. The alias is written to, so that Codex shares the copy.
		Name:   "gemini",
		Source: "https://geminicli.com/docs/cli/skills/",
		Dir:    agentsDir,
		Reads:  []func(Env) string{homeDir(".gemini", "skills")},
		Found: func(e Env) bool {
			return e.hasProgram("gemini") || e.exists(e.home(".gemini", "settings.json"))
		},
	},
	{
		// https://docs.grok.com/build/agents-window/skills, where https://cursor.com/docs/skills redirects to: the
		// user-level folders are ~/.agents/skills/ and ~/.cursor/skills/, and "~/.agents/skills/ is the only
		// directory both surfaces read, so put a skill there when you want it in both." So the skills are written
		// to ~/.agents/skills, where Codex and Gemini CLI share the copy, and a copy in ~/.cursor/skills serves Cursor.
		// The Mac app was Cursor.app and is Grok Build.app now: Homebrew renamed its cask "cursor" to "grok-build-app",
		// whose download is still Cursor-darwin-arm64.zip, so a machine may hold either.
		Name:   "cursor",
		Source: "https://docs.grok.com/build/agents-window/skills",
		Dir:    agentsDir,
		Reads:  []func(Env) string{homeDir(".cursor", "skills")},
		Found: func(e Env) bool {
			return e.hasProgram("cursor", "cursor-agent") || e.exists(e.home(".cursor")) || e.hasApp("Cursor.app", "Grok Build.app")
		},
	},
}

// Lookup finds an agent by its name.
func Lookup(name string) (Agent, bool) {
	for _, a := range Agents {
		if a.Name == name {
			return a, true
		}
	}
	return Agent{}, false
}

// claudeDir is the personal skills folder of Claude Code, which CLAUDE_CONFIG_DIR may move.
func claudeDir(e Env) string {
	if d := e.Getenv("CLAUDE_CONFIG_DIR"); d != "" {
		return filepath.Join(d, "skills")
	}
	return e.home(".claude", "skills")
}
