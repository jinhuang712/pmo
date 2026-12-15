package views

import (
	"fmt"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// ModuleCheckpoints counts the checkpoints of the modules of a project, and how many are open. A project with modules
// keeps its road there, and the items under no module would say "no checkpoints" without it. Building counts the
// checkpoints that are building at once, by module: a fact, which pmo judges against no number.
type ModuleCheckpoints struct {
	Checkpoints int           `json:"checkpoints"`
	Open        int           `json:"open"`
	Modules     int           `json:"modules"`
	Building    []ModuleCount `json:"building,omitempty"`
}

// ModuleCount is how many checkpoints of a module are at a stage.
type ModuleCount struct {
	Module string `json:"module"`
	Title  string `json:"-"` // for a text that shows no IDs
	Count  int    `json:"count"`
}

// moduleCheckpoints counts the checkpoints that stand in a module, or nil when none does. What is building at once
// counts the checkpoints of the project itself too, under its name, since they are on the same road.
func moduleCheckpoints(p *preset.Preset, project string, all []index.Row) *ModuleCheckpoints {
	var m ModuleCheckpoints
	modules, titles := map[string]bool{}, map[string]string{"": project}
	for _, r := range all {
		titles[r.ID] = r.Title
		if r.Kind == p.CheckpointKind() && r.Status == stageStarted {
			m.addBuilding(r.Module, titles[r.Module])
		}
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

// addBuilding counts a building checkpoint of a module. The modules keep the order in which they first come.
func (m *ModuleCheckpoints) addBuilding(module, title string) {
	if i := slices.IndexFunc(m.Building, func(b ModuleCount) bool { return b.Module == module }); i >= 0 {
		m.Building[i].Count++
		return
	}
	m.Building = append(m.Building, ModuleCount{Module: module, Title: title, Count: 1})
}

// RoadListCommand lists the open checkpoints of every module by how deep each stands among the waits.
const RoadListCommand = "pmo list checkpoint --open --by road_depth --select module"

// roadText says how many checkpoints are building at once and in which modules, and where to read them in one order.
func (m *ModuleCheckpoints) roadText(r *Refs) string {
	if m == nil {
		return ""
	}
	total, parts := 0, make([]string, len(m.Building))
	for i, b := range m.Building {
		total += b.Count
		name := r.ID(b.Module)
		if name == "" {
			name = b.Title
		}
		parts[i] = fmt.Sprintf("%s %d", name, b.Count)
	}
	said := "none building at once"
	if total > 0 {
		said = fmt.Sprintf("%d building at once: %s", total, strings.Join(parts, ", "))
	}
	return "  road: " + said + "; in the order of their waits: " + RoadListCommand + "\n"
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
