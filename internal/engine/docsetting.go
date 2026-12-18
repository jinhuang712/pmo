package engine

import (
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/render"
	"github.com/jinhuang712/pmo/internal/store"
)

// Why a doc is written or not.
const (
	WhyItem   = "item"   // someone wrote it as a doc: an item of a kind that is written as the file at its path
	WhyMethod = "method" // the method enables it, for readers outside the work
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
// someone wrote, in tree order, and last the patterns of the files that pmo leaves alone. Each says whether it is written as a file, and why.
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
	rows, err := x.List(index.Filter{})
	if err != nil {
		return nil, err
	}
	written := render.PresetDocsWritten(x, e.p, rows)
	var out []DocInfo
	for _, d := range e.p.Docs {
		out = append(out, presetDocInfo(x, d, written[d.File]))
	}
	for _, r := range rows {
		if k, ok := e.p.Kind(r.Kind); ok && k.IsDocFile() && r.Path != "" {
			out = append(out, DocInfo{File: r.Path, Written: true, Why: WhyItem, Item: r.ID})
		}
	}
	for _, p := range x.Leaves() {
		out = append(out, DocInfo{File: p, Why: WhyLeave})
	}
	return out, nil
}

func presetDocInfo(x *index.Index, d preset.Doc, written bool) DocInfo {
	file := x.DocPath(d.File, "")
	switch {
	case !d.Plan:
		return DocInfo{File: file, Written: written, Why: WhyMethod}
	case render.Written(x, d):
		return DocInfo{File: file, Written: written, Why: WhyAsked}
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

// WriteDoc asks for a doc of the plan to be written in each scope that has items for it. Only a store of version 2
// has settings. Asking for what is asked already changes nothing and is no failure.
func (e *Engine) WriteDoc(file string) (DocInfo, error) {
	list, err := e.WriteDocs([]string{file})
	if err != nil {
		return DocInfo{}, err
	}
	return list[0], nil
}

// WriteDocs asks for one or more docs of the plan to be written as files in one atomic step.
func (e *Engine) WriteDocs(files []string) ([]DocInfo, error) {
	files = splitCommaList(files)
	if len(files) == 0 {
		return nil, nil
	}
	docs := make([]preset.Doc, len(files))
	for i, f := range files {
		d, err := e.planDoc(f)
		if err != nil {
			return nil, err
		}
		docs[i] = d
	}
	s := &session{e: e}
	after, err := s.mutate(mutation{guard: guarded, fn: func(m *store.Model, _ *index.Index) error {
		if m.Version < 2 {
			return fail("a store of version 1 has no settings; `pmo upgrade` changes it to version 2, which every clone then needs a pmo for")
		}
		for _, d := range docs {
			m.AddSetting(store.WriteSetting, d.File)
		}
		return nil
	}})
	if err != nil {
		return nil, err
	}
	defer after.Close()
	rows, err := after.List(index.Filter{})
	if err != nil {
		return nil, err
	}
	written := render.PresetDocsWritten(after, e.p, rows)
	out := make([]DocInfo, len(docs))
	for i, d := range docs {
		out[i] = presetDocInfo(after, d, written[d.File])
	}
	return out, nil
}

// UnwriteDoc asks for a doc of the plan to be no longer written, and removes its files in the same step. It also
// names the files it removed.
func (e *Engine) UnwriteDoc(file string) (DocInfo, []string, error) {
	list, removed, err := e.UnwriteDocs([]string{file})
	if err != nil {
		return DocInfo{}, nil, err
	}
	return list[0], removed, nil
}

type unwriteTarget struct {
	file string
	doc  preset.Doc
	plan bool
	err  error
}

// UnwriteDocs asks for one or more docs of the plan (or stray write settings) to be no longer written, and removes
// their files in one atomic step.
func (e *Engine) UnwriteDocs(files []string) ([]DocInfo, []string, error) {
	if len(files) == 0 {
		return nil, nil, nil
	}
	var targets []unwriteTarget
	s := &session{e: e}
	after, err := s.mutate(mutation{guard: guarded, fn: func(m *store.Model, _ *index.Index) error {
		targets = e.resolveUnwriteTargets(m, files)
		return applyUnwriteTargets(m, targets)
	}})
	if err != nil {
		return nil, nil, err
	}
	defer after.Close()
	return unwriteInfos(after, targets), s.applied.RemovedPlanDocs, nil
}

func (e *Engine) resolveUnwriteTargets(m *store.Model, files []string) []unwriteTarget {
	held := m.Setting(store.WriteSetting)
	var expanded []string
	for _, f := range files {
		if strings.Contains(f, ",") && !slices.Contains(held, f) {
			expanded = append(expanded, splitCommaList([]string{f})...)
			continue
		}
		expanded = append(expanded, f)
	}
	expanded = dedupStrings(expanded)
	targets := make([]unwriteTarget, len(expanded))
	for i, f := range expanded {
		d, err := e.planDoc(f)
		targets[i] = unwriteTarget{file: f, doc: d, plan: err == nil, err: err}
	}
	return targets
}

func splitCommaList(in []string) []string {
	var out []string
	for _, raw := range in {
		added := 0
		for part := range strings.SplitSeq(raw, ",") {
			if part = strings.TrimSpace(part); part != "" {
				out = append(out, part)
				added++
			}
		}
		if added == 0 && raw != "" {
			out = append(out, raw)
		}
	}
	return dedupStrings(out)
}

func applyUnwriteTargets(m *store.Model, targets []unwriteTarget) error {
	hasPlan := slices.ContainsFunc(targets, func(t unwriteTarget) bool { return t.plan })
	if hasPlan && m.Version < 2 {
		return fail("a store of version 1 has no settings; `pmo upgrade` changes it to version 2, which every clone then needs a pmo for")
	}
	for _, t := range targets {
		if t.plan {
			m.RemoveSetting(store.WriteSetting, t.doc.File)
			continue
		}
		if !m.RemoveSetting(store.WriteSetting, t.file) {
			return t.err
		}
	}
	return nil
}

func unwriteInfos(after *index.Index, targets []unwriteTarget) []DocInfo {
	out := make([]DocInfo, len(targets))
	for i, t := range targets {
		if t.plan {
			out[i] = presetDocInfo(after, t.doc, false)
		} else {
			out[i] = DocInfo{File: t.file, Why: WhyStray}
		}
	}
	return out
}

func dedupStrings(in []string) []string {
	var out []string
	seen := make(map[string]bool, len(in))
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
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
