// Package pmo holds what the pmo program carries inside it, so that one binary installs its own skills into a coding agent.
package pmo

import (
	"embed"
	"io/fs"
)

//go:embed skills/*/SKILL.md
var skills embed.FS

// Skills is the skills of pmo, one folder for each, as `<name>/SKILL.md`. It is the same files that the plugins
// of Claude Code and Antigravity serve from skills/.
func Skills() fs.FS {
	sub, err := fs.Sub(skills, "skills")
	if err != nil {
		panic("pmo: the embedded skills have no skills folder: " + err.Error())
	}
	return sub
}
