package engine

import (
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/render"
	"github.com/jinhuang712/pmo/internal/store"
)

// Why a doc is written or not.
const (
	WhyItem   = "item"   // someone wrote it as a doc: an item of a kind that is written as the file at its path
	WhyMethod = "method" // the method always writes it, for readers outside the work
	WhyAsked  = "asked"  // a doc of the plan that the settings of the project ask for
	WhyPlan   = "plan"   // a doc of the plan, which is not written
	WhyStray  = "stray"  // no doc of the plan: a name that a setting held and that --no-write took out of it
)

// DocInfo is a doc that pmo knows for the project. A doc of the preset is made next to the store and in the
// folder of each module that has items for it; File is its name. A doc that someone wrote is one file, at its path.
type DocInfo struct {
	File    string `json:"file"`
	Written bool   `json:"written"`
	Why     string `json:"why"`
	Item    string `json:"item,omitempty"` // the doc item, for a doc that someone wrote
}

// Docs lists every doc that pmo knows for the project: the docs of the preset in its order, then every doc that
// someone wrote, in tree order. Each says whether it is written as a file, and why.
func (e *Engine) Docs() ([]DocInfo, error) {
	var out []DocInfo
	err := e.read(func(_ string, x *index.Index) error {
		var err error
		out, err = e.docsOf(x)
		return err
	})
	return out, err
}

func (e *Engine) docsOf(x *index.Index) ([]DocInfo, error) {
	var out []DocInfo
	for _, d := range e.p.Docs {
		out = append(out, presetDocInfo(x, d))
	}
	var kinds []string
	for _, k := range e.p.Kinds {
		if k.IsDocFile() {
			kinds = append(kinds, k.Name)
		}
	}
	rows, err := x.List(index.Filter{Kinds: kinds})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		if r.Path != "" {
			out = append(out, DocInfo{File: r.Path, Written: true, Why: WhyItem, Item: r.ID})
		}
	}
	return out, nil
}

func presetDocInfo(x *index.Index, d preset.Doc) DocInfo {
	file := x.DocPath(d.File, "")
	switch {
	case !d.Plan:
		return DocInfo{File: file, Written: true, Why: WhyMethod}
	case render.Written(x, d):
		return DocInfo{File: file, Written: true, Why: WhyAsked}
	}
	return DocInfo{File: file, Why: WhyPlan}
}

// SetDocsDir configures the subfolder where root generated preset docs are written.
func (e *Engine) SetDocsDir(dir string) ([]DocInfo, error) {
	clean, ok := store.CleanPath(dir)
	if !ok {
		return nil, fail("path %q: %s", dir, store.PathRules)
	}
	return e.mutateDocsDir(clean)
}

// ClearDocsDir resets generated preset docs back to the repository root next to the store.
func (e *Engine) ClearDocsDir() ([]DocInfo, error) { return e.mutateDocsDir("") }

func (e *Engine) mutateDocsDir(clean string) ([]DocInfo, error) {
	s := &session{e: e}
	after, err := s.mutate(mutation{guard: guarded, fn: func(m *store.Model, _ *index.Index) error {
		if m.Version < 2 {
			return fail("a store of version 1 has no settings; `pmo upgrade` changes it to version 2, which every clone then needs a pmo for")
		}
		for _, old := range m.Setting(store.DocsDirSetting) {
			m.RemoveSetting(store.DocsDirSetting, old)
		}
		if clean != "" {
			m.AddSetting(store.DocsDirSetting, clean)
		}
		return nil
	}})
	if err != nil {
		return nil, err
	}
	defer after.Close()
	return e.docsOf(after)
}

// WriteDoc asks for a doc of the plan to be written as a file. The doc is written in the same step, next to the
// store and in each module. Only a store of version 2 has settings. Asking for what is asked already changes nothing
// and is no failure.
func (e *Engine) WriteDoc(file string) (DocInfo, error) {
	d, _, err := e.setWrite(file, (*store.Model).AddSetting)
	return d, err
}

// UnwriteDoc asks for a doc of the plan to be no longer written, and removes its files in the same step. It also
// names the files it removed.
func (e *Engine) UnwriteDoc(file string) (DocInfo, []string, error) {
	if _, err := e.planDoc(file); err != nil {
		return e.dropStrayWrite(file, err)
	}
	return e.setWrite(file, (*store.Model).RemoveSetting)
}

// dropStrayWrite takes out of the settings a write that names no doc of the plan. A merge can bring such a setting
// in, `pmo check` names it, and this is how it leaves. A name that the settings do not hold is refused with notPlan.
func (e *Engine) dropStrayWrite(file string, notPlan error) (DocInfo, []string, error) {
	s := &session{e: e}
	after, err := s.mutate(mutation{guard: guarded, fn: func(m *store.Model, _ *index.Index) error {
		if !m.RemoveSetting(store.WriteSetting, file) {
			return notPlan
		}
		return nil
	}})
	if err != nil {
		return DocInfo{}, nil, err
	}
	after.Close()
	return DocInfo{File: file, Why: WhyStray}, nil, nil
}

// setWrite changes the setting write for a doc of the plan with change.
func (e *Engine) setWrite(file string, change func(m *store.Model, key, value string) bool) (DocInfo, []string, error) {
	d, err := e.planDoc(file)
	if err != nil {
		return DocInfo{}, nil, err
	}
	s := &session{e: e}
	after, err := s.mutate(mutation{guard: guarded, fn: func(m *store.Model, _ *index.Index) error {
		if m.Version < 2 {
			return fail("a store of version 1 has no settings; `pmo upgrade` changes it to version 2, which every clone then needs a pmo for")
		}
		change(m, store.WriteSetting, d.File)
		return nil
	}})
	if err != nil {
		return DocInfo{}, nil, err
	}
	defer after.Close()
	return presetDocInfo(after, d), s.applied.RemovedPlanDocs, nil
}

// planDoc finds the doc of the plan that a file names.
func (e *Engine) planDoc(file string) (preset.Doc, error) {
	var names []string
	for _, d := range e.p.Docs {
		if !d.Plan {
			continue
		}
		if d.File == file {
			return d, nil
		}
		names = append(names, d.File)
	}
	return preset.Doc{}, usageErr("%s is not a doc of the plan; only these can be asked for: %s", file, strings.Join(names, ", "))
}
