package views

import (
	"fmt"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// ModuleCheckpoints counts the checkpoints of the modules of a project, and how many are open. A project with modules
// keeps its road there, and the items under no module would say "no checkpoints" without it.
type ModuleCheckpoints struct {
	Checkpoints int `json:"checkpoints"`
	Open        int `json:"open"`
	Modules     int `json:"modules"`
}

// moduleCheckpoints counts the checkpoints that stand in a module, or nil when none does.
func moduleCheckpoints(p *preset.Preset, all []index.Row) *ModuleCheckpoints {
	var m ModuleCheckpoints
	modules := map[string]bool{}
	for _, r := range all {
		if r.Kind != p.CheckpointKind() || r.Module == "" {
			continue
		}
		m.Checkpoints++
		modules[r.Module] = true
		if !p.IsClosed(r.Status) {
			m.Open++
		}
	}
	if m.Checkpoints == 0 {
		return nil
	}
	m.Modules = len(modules)
	return &m
}

// text says what the modules hold, after what the items under no module hold.
func (m *ModuleCheckpoints) text() string {
	if m == nil {
		return ""
	}
	modules := "modules"
	if m.Modules == 1 {
		modules = "module"
	}
	return fmt.Sprintf(" of its own; %d in %d %s, %d open", m.Checkpoints, m.Modules, modules, m.Open)
}
