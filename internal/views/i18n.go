package views

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/store"
)

// PageI18n holds the language tag and flat key-value translation strings baked into the dashboard.
type PageI18n struct {
	Lang    string            `json:"lang"`
	Strings map[string]string `json:"strings"`
}

// LoadI18n reads and validates a dashboard translation JSON file under dir.
func LoadI18n(dir, rel string) (*PageI18n, error) {
	p := filepath.FromSlash(rel)
	if !filepath.IsLocal(p) {
		return nil, fmt.Errorf("%s is not a file under the folder of the store", rel)
	}
	if err := store.Contained(dir, rel); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Clean(filepath.Join(dir, p)))
	if err != nil {
		return nil, err
	}
	var out PageI18n
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("invalid JSON: %w", err)
	}
	if strings.TrimSpace(out.Lang) == "" {
		out.Lang = "en"
	}
	if out.Strings == nil {
		out.Strings = map[string]string{}
	}
	return &out, nil
}

// UnknownKeys lists the supplied strings that this version's dashboard catalog does not recognize.
func (i PageI18n) UnknownKeys() []string {
	catalog := DefaultI18nCatalog()
	var unknown []string
	for key := range i.Strings {
		if _, ok := catalog.Strings[key]; !ok {
			unknown = append(unknown, key)
		}
	}
	slices.Sort(unknown)
	return unknown
}

// DefaultI18nCatalog returns the complete built-in English key catalog for dashboard chrome.
func DefaultI18nCatalog() PageI18n {
	s := make(map[string]string, len(defaultChromeCatalog)+len(defaultPresetStrings))
	for _, entry := range defaultChromeCatalog {
		s[entry.name] = entry.text
	}
	maps.Copy(s, defaultPresetStrings)
	return PageI18n{Lang: "en", Strings: s}
}

var defaultPresetStrings = map[string]string{
	"effort.L":                 "L",
	"effort.M":                 "M",
	"effort.S":                 "S",
	"effort.XL":                "XL",
	"eval.met":                 "met",
	"eval.missed":              "missed",
	"eval.not measured":        "not measured",
	"eval.recorded":            "recorded",
	"kind.bug":                 "bug",
	"kind.checkpoint":          "checkpoint",
	"kind.decision":            "decision",
	"kind.design":              "design",
	"kind.doc":                 "doc",
	"kind.eval":                "eval",
	"kind.feature":             "feature",
	"kind.feature-group":       "feature group",
	"kind.issue":               "issue",
	"kind.lead":                "lead",
	"kind.milestone":           "milestone",
	"kind.module":              "module",
	"kind.objective":           "objective",
	"kind.page":                "page",
	"kind.release":             "release",
	"kind.screen":              "screen",
	"kind.section":             "section",
	"kind.story":               "user story",
	"kind.task":                "task",
	"kind.taskset":             "taskset",
	"kind_cap_many.bug":        "Bugs",
	"kind_cap_many.checkpoint": "Checkpoints",
	"kind_cap_many.decision":   "Decisions",
	"kind_cap_many.design":     "Designs",
	"kind_cap_many.doc":        "Docs",
	"kind_cap_many.eval":       "Evals",
	"kind_cap_many.feature":    "Features",
	"kind_cap_many.issue":      "Issues",
	"kind_cap_many.lead":       "Leads",
	"kind_cap_many.milestone":  "Milestones",
	"kind_cap_many.module":     "Modules",
	"kind_cap_many.objective":  "Objectives",
	"kind_cap_many.page":       "Pages",
	"kind_cap_many.release":    "Releases",
	"kind_cap_many.screen":     "Screens",
	"kind_cap_many.section":    "Sections",
	"kind_cap_many.story":      "User stories",
	"kind_cap_many.task":       "Tasks",
	"kind_cap_many.taskset":    "Tasksets",
	"kind_many.bug":            "bugs",
	"kind_many.checkpoint":     "checkpoints",
	"kind_many.decision":       "decisions",
	"kind_many.design":         "designs",
	"kind_many.doc":            "docs",
	"kind_many.eval":           "evals",
	"kind_many.feature":        "features",
	"kind_many.issue":          "issues",
	"kind_many.lead":           "leads",
	"kind_many.milestone":      "milestones",
	"kind_many.module":         "modules",
	"kind_many.objective":      "objectives",
	"kind_many.page":           "pages",
	"kind_many.release":        "releases",
	"kind_many.screen":         "screens",
	"kind_many.section":        "sections",
	"kind_many.story":          "user stories",
	"kind_many.task":           "tasks",
	"kind_many.taskset":        "tasksets",
	"legend.board":             "board",
	"legend.chevron":           "fold",
	"legend.clip":              "files",
	"legend.clock":             "by last change",
	"legend.copy":              "copy the ID",
	"legend.decisions":         "decision",
	"legend.designs":           "design",
	"legend.discussion":        "discussion",
	"legend.docs":              "doc",
	"legend.eval":              "eval",
	"legend.eye":               "hide completed",
	"legend.eye-off":           "show completed",
	"legend.f-checkpoint":      "by checkpoint",
	"legend.f-effort":          "by effort",
	"legend.f-objective":       "by objective",
	"legend.f-priority":        "by priority",
	"legend.f-status":          "by status",
	"legend.f-tag":             "by tag",
	"legend.f-tree":            "as a tree",
	"legend.f-type":            "by type",
	"legend.features":          "feature",
	"legend.gate":              "milestone",
	"legend.goals":             "goal",
	"legend.issues":            "issue",
	"legend.letters":           "by title",
	"legend.list":              "list",
	"legend.matrix":            "matrix",
	"legend.note":              "note",
	"legend.p9":                "no priority",
	"legend.ring":              "part done",
	"legend.roadmap":           "checkpoint",
	"legend.sort":              "sort",
	"legend.story":             "user story",
	"legend.tag":               "release",
	"legend.tasks":             "task",
	"legend.taskset":           "taskset",
	"legend.uiux":              "screen",
	"link.awaited-by":          "awaited by",
	"link.blocked-by":          "blocked by",
	"link.blocks":              "blocks",
	"link.checked-by":          "checked by",
	"link.checks":              "checks",
	"link.covered-by":          "covered by",
	"link.covers":              "covers",
	"link.delivered-by":        "delivered by",
	"link.delivers":            "delivers",
	"link.drawn-by":            "drawn by",
	"link.draws":               "draws",
	"link.holds":               "holds",
	"link.leads-to":            "leads to",
	"link.mentioned-in":        "mentioned in",
	"link.mentions":            "mentions",
	"link.must-pass":           "must pass",
	"link.must-pass-for":       "must pass for",
	"link.needs":               "needs",
	"link.reached-from":        "reached from",
	"link.relates":             "relates",
	"link.replaced-by":         "replaced by",
	"link.replaces":            "replaces",
	"link.runs-on":             "runs on",
	"link.serves":              "serves",
	"link.shaped-by":           "shaped by",
	"link.shapes":              "shapes",
	"link.shipped-by":          "shipped by",
	"link.ships":               "ships",
	"link.used-in":             "used in",
	"link.uses":                "uses",
	"link.waits-for":           "waits for",
	"link.watched-by":          "watched by",
	"link.watches":             "watches",
	"phase.delivered":          "delivered",
	"phase.delivery":           "delivery",
	"phase.implementation":     "implementation",
	"phase.planning":           "planning",
	"phase.testing":            "testing",
	"status.agreed":            "agreed",
	"status.archived":          "archived",
	"status.building":          "building",
	"status.claimed":           "claimed",
	"status.halted":            "halted",
	"status.idea":              "idea",
	"status.not-planned":       "not planned",
	"status.on-hold":           "on hold",
	"status.specced":           "specced",
	"status.verified":          "verified",
	"type.benchmark":           "benchmark",
	"type.bug":                 "bug",
	"type.comparison":          "comparison",
	"type.constraint":          "constraint",
	"type.discussion":          "discussion",
	"type.good-to-have":        "good-to-have",
	"type.magical":             "magical",
	"type.measure":             "measure",
	"type.menu":                "Menu",
	"type.must-have":           "must-have",
	"type.normal":              "normal",
	"type.part":                "Part",
	"type.screen":              "Screen",
	"type.state":               "State",
	"type.threshold":           "threshold",
	"type.todo":                "todo",
	"type.verdict":             "verdict",
}
