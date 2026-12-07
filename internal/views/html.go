package views

import (
	_ "embed"
	"encoding/json"
	"html"
	"strings"
	"time"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

//go:embed assets/page.html
var pageTemplate string

// PageTemplate is the template of the page, for tests that look at its code.
func PageTemplate() string { return pageTemplate }

// pageData is everything the page shows. It is written into the page as JSON, and the page builds itself from it.
type pageData struct {
	Project   string     `json:"project"`
	Generated string     `json:"generated"`
	Counts    pageCounts `json:"counts"`
	Preset    pagePreset `json:"preset"`
	Summary   *Summary   `json:"summary"`
	Items     []pageItem `json:"items"`
}

type pageCounts struct {
	Items   int `json:"items"`
	Modules int `json:"modules"`
	Docs    int `json:"docs"`
}

type pagePreset struct {
	Statuses   []pageStatus `json:"statuses"`
	Kinds      []pageKind   `json:"kinds"`
	Priorities []string     `json:"priorities"`
	Classes    []string     `json:"classes"`
	Efforts    []string     `json:"efforts"`
	ClassKinds []string     `json:"classKinds"`
	BoardKinds []string     `json:"boardKinds"`
	LinkTypes  []pageLink   `json:"linkTypes"`
}

type pageStatus struct {
	Name   string `json:"name"`
	Mark   string `json:"mark"`
	Closed bool   `json:"closed"`
}

type pageKind struct {
	Name string `json:"name"`
	Role string `json:"role"`
}

type pageLink struct {
	Name    string `json:"name"`
	Inverse string `json:"inverse"`
}

type pageItem struct {
	ID       string     `json:"id"`
	Kind     string     `json:"kind"`
	Title    string     `json:"title"`
	Summary  string     `json:"summary"`
	Status   string     `json:"status"`
	Priority string     `json:"priority"`
	Class    string     `json:"class"`
	Effort   string     `json:"effort"`
	Tags     []string   `json:"tags"`
	Parent   string     `json:"parent"`
	Module   string     `json:"module"`
	Number   string     `json:"number"`
	Path     string     `json:"path"`
	Body     string     `json:"body"`
	Links    []pageEdge `json:"links"`
	Was      []string   `json:"was"`
}

type pageEdge struct {
	Type   string `json:"type"`
	Target string `json:"target"`
}

// Page makes the page: one file with its style, its code and its data, which loads nothing from a network.
// Everything that comes from the store is data, and the page puts it in as text.
func Page(x *index.Index, p *preset.Preset, project string, now time.Time) ([]byte, error) {
	data, err := makePageData(x, p, project, now)
	if err != nil {
		return nil, err
	}
	// json.Marshal writes < > and & as < > and &, so that no text in the data can end the script.
	raw, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	out := strings.Replace(pageTemplate, "{{TITLE}}", html.EscapeString(project+" · pmo"), 1)
	out = strings.Replace(out, "{{DATA}}", string(raw), 1)
	return []byte(out), nil
}

func makePageData(x *index.Index, p *preset.Preset, project string, now time.Time) (*pageData, error) {
	rows, err := x.List(index.Filter{})
	if err != nil {
		return nil, err
	}
	bodies, err := x.Bodies()
	if err != nil {
		return nil, err
	}
	links, err := x.Links()
	if err != nil {
		return nil, err
	}
	summary, err := MakeSummary(x, p, project, "")
	if err != nil {
		return nil, err
	}
	d := &pageData{Project: project, Generated: now.Format("2006-01-02 15:04"), Preset: presetData(p), Summary: summary}
	edges := map[string][]pageEdge{}
	for _, l := range links {
		edges[l.Src] = append(edges[l.Src], pageEdge{Type: l.Type, Target: l.Dst})
	}
	for _, r := range rows {
		d.Items = append(d.Items, pageItem{ID: r.ID, Kind: r.Kind, Title: r.Title, Summary: r.Summary, Status: r.Status, Priority: r.Priority,
			Class: r.Class, Effort: r.Effort, Tags: nonNilStrings(r.Tags), Parent: r.EParent, Module: r.Module, Number: r.NumberOrMark(),
			Path: r.Path, Body: bodies[r.ID], Links: nonNilEdges(edges[r.ID]), Was: []string{}})
	}
	if err := fillWas(x, d); err != nil {
		return nil, err
	}
	d.Counts = countItems(p, d.Items)
	return d, nil
}

func fillWas(x *index.Index, d *pageData) error {
	for i := range d.Items {
		was, err := x.Was(d.Items[i].ID)
		if err != nil {
			return err
		}
		if len(was) > 0 {
			d.Items[i].Was = was
		}
	}
	return nil
}

func countItems(p *preset.Preset, items []pageItem) pageCounts {
	c := pageCounts{Items: len(items)}
	for _, it := range items {
		switch k, _ := p.Kind(it.Kind); k.Role {
		case preset.RoleModule:
			c.Modules++
		case preset.RoleDoc, preset.RolePage:
			c.Docs++
		case preset.RoleSection, preset.RoleLead:
		}
	}
	return c
}

func presetData(p *preset.Preset) pagePreset {
	d := pagePreset{Priorities: p.Priorities, Classes: p.Classes, Efforts: p.Efforts, ClassKinds: p.ClassKinds(), BoardKinds: p.BoardKinds()}
	for _, s := range p.Statuses {
		d.Statuses = append(d.Statuses, pageStatus{Name: s.Name, Mark: s.Mark, Closed: s.Closed})
	}
	for _, k := range p.Kinds {
		d.Kinds = append(d.Kinds, pageKind{Name: k.Name, Role: string(k.Role)})
	}
	for _, l := range p.LinkTypes {
		d.LinkTypes = append(d.LinkTypes, pageLink{Name: l.Name, Inverse: l.Inverse})
	}
	return d
}

func nonNilStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func nonNilEdges(s []pageEdge) []pageEdge {
	if s == nil {
		return []pageEdge{}
	}
	return s
}
