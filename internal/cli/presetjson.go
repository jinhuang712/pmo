package cli

import "github.com/jinhuang712/pmo/internal/engine"

// presetInfo is the preset as `pmo help --json` says it. It is read from the preset that the engine checks changes with,
// so what it lists is what pmo accepts.
type presetInfo struct {
	Kinds []kindInfo `json:"kinds"`
	// Statuses are taken by every kind whose status is true. Priorities and efforts go with a status.
	Statuses     []statusInfo `json:"statuses"`
	Priorities   []string     `json:"priorities"`
	Efforts      []string     `json:"efforts"`
	Classes      []string     `json:"classes"`
	DefaultClass string       `json:"default_class"`
	Results      []string     `json:"results"`
	FileRoles    []string     `json:"file_roles"`
	Links        []linkInfo   `json:"links"`
}

type kindInfo struct {
	Name string `json:"name"`
	Role string `json:"role,omitempty"`
	// Under lists the kinds it may sit under, and any_parent says under any kind but those in except.
	Under       []string `json:"under,omitempty"`
	AnyParent   bool     `json:"any_parent,omitempty"`
	Except      []string `json:"except,omitempty"`
	NeedsParent bool     `json:"needs_parent,omitempty"`
	MaxDepth    int      `json:"max_depth,omitempty"`
	// Status says that the kind takes a status, a priority and an effort.
	Status bool `json:"status"`
	// Classes are the classes that the kind takes, when it takes any.
	Classes []string `json:"classes,omitempty"`
	// Path says that the kind has a path and needs one.
	Path bool `json:"path,omitempty"`
}

type statusInfo struct {
	Name   string `json:"name"`
	Mark   string `json:"mark"`
	Means  string `json:"means"`
	Closed bool   `json:"closed,omitempty"`
	Side   bool   `json:"side,omitempty"`
}

type linkInfo struct {
	Name    string `json:"name"`
	Inverse string `json:"inverse"`
	// From and To list the kinds that it may start and end at, and none listed means any kind.
	From   []string `json:"from,omitempty"`
	To     []string `json:"to,omitempty"`
	NotTo  []string `json:"not_to,omitempty"`
	Values []string `json:"values,omitempty"`
	// Results lists what the result value of the link may be, when it takes one.
	Results []string `json:"results,omitempty"`
}

func describePreset(p *engine.Preset) presetInfo {
	out := presetInfo{
		Statuses: []statusInfo{}, Kinds: []kindInfo{}, Links: []linkInfo{},
		Priorities: p.Priorities, Efforts: p.Efforts, Classes: p.Classes, DefaultClass: p.DefaultClass,
		Results: p.Results, FileRoles: p.FileRoles,
	}
	for _, k := range p.Kinds {
		out.Kinds = append(out.Kinds, kindInfo{
			Name: k.Name, Role: string(k.Role), Under: k.Under, AnyParent: k.AnyParent, Except: k.Except,
			NeedsParent: k.NeedsParent, MaxDepth: k.MaxDepth, Status: k.Status, Classes: p.ClassesOf(k), Path: k.Path,
		})
	}
	for _, s := range p.Statuses {
		out.Statuses = append(out.Statuses, statusInfo{Name: s.Name, Mark: s.Mark, Means: s.Means, Closed: s.Closed, Side: s.Side})
	}
	for _, l := range p.LinkTypes {
		li := linkInfo{Name: l.Name, Inverse: l.Inverse, From: l.From, To: l.To, NotTo: l.ToNot, Values: l.Values}
		if l.Takes(engine.ValueResult) {
			li.Results = p.Results
		}
		out.Links = append(out.Links, li)
	}
	return out
}
