package engine

import (
	"errors"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/store"
)

// Item is an item in full: its row, its body and what stands around it.
type Item struct {
	index.Row
	Was        []string   `json:"was,omitempty"`
	Body       string     `json:"body,omitempty"`
	ParentItem *Ref       `json:"parent_item,omitempty"`
	Children   []Ref      `json:"children"`
	Links      []ItemLink `json:"links"`
	ReferredBy []Ref      `json:"referred_by"`
	// ByTitle is the title that named the item, when show was given a title in place of an ID.
	ByTitle string `json:"-"`
	// Context is filled by show --context: what a session that takes the item up needs first.
	Context *ItemContext `json:"context,omitempty"`
}

// Ref is a short form of an item that another one points at.
type Ref struct {
	ID     string `json:"id"`
	Number string `json:"number"`
	Status string `json:"status,omitempty"`
	Title  string `json:"title"`
	// Replaced says what replaced it, when it is a decision or a design rule that another replaces.
	Replaced *index.Replaced `json:"replaced,omitempty"`
}

// ItemLink is a relation of an item, out of it or into it.
type ItemLink struct {
	Type      string `json:"type"`
	Direction string `json:"direction"` // "out" or "in"
	Ref
	Missing bool `json:"missing,omitempty"`
	// Values are the values that the link holds, by key, such as the step of what a checkpoint delivers. Only a
	// store of version 2 has them, and they are the same from both ends of the link.
	Values map[string]string `json:"values,omitempty"`
}

// valuesOf gives the values that the link of an edge holds, or nil when it holds none.
func valuesOf(ed index.Edge) map[string]string {
	if ed.Step == "" && ed.Result == "" && ed.Trigger == "" {
		return nil
	}
	vals := map[string]string{}
	if ed.Step != "" {
		vals[store.StepKey] = ed.Step
	}
	if ed.Result != "" {
		vals[store.ResultKey] = ed.Result
	}
	if ed.Trigger != "" {
		vals[store.TriggerKey] = ed.Trigger
	}
	return vals
}

func refOf(r index.Row) Ref {
	return Ref{ID: r.ID, Number: r.NumberOrMark(), Status: r.Status, Title: r.Title}
}

// Show gives an item in full.
func (e *Engine) Show(ref string) (*Item, error) {
	var it *Item
	err := e.read(func(_ string, x *index.Index) error {
		id, byTitle, err := resolveOrTitle(x, ref)
		if err != nil {
			return fail("%w", err)
		}
		it, err = e.gatherShow(x, id)
		if it != nil && byTitle {
			it.ByTitle = strings.TrimSpace(ref)
		}
		return err
	})
	return it, err
}

// resolveOrTitle resolves a reference as an ID, and else as the title of one item. A title that several items have is
// an error that lists them, with what tells them apart.
func resolveOrTitle(x *index.Index, ref string) (string, bool, error) {
	id, err := x.Resolve(ref)
	re, ok := errors.AsType[*index.ResolveError](err)
	if !ok || re.Ambiguous {
		return id, false, err
	}
	switch titled := x.Titled(ref); {
	case len(titled) == 1:
		return titled[0].ID, true, nil
	case len(titled) > 1:
		return "", false, &index.ResolveError{Ref: strings.TrimSpace(ref), Ambiguous: true, Title: true, Close: titled}
	}
	return "", false, err
}

func (e *Engine) gatherShow(x *index.Index, id string) (*Item, error) {
	r, _, err := x.Get(id)
	if err != nil {
		return nil, err
	}
	it := &Item{Row: r, Children: []Ref{}, Links: []ItemLink{}, ReferredBy: []Ref{}}
	if it.Body, err = x.Body(id); err != nil {
		return nil, err
	}
	if it.Was, err = x.Was(id); err != nil {
		return nil, err
	}
	if p, ok, err := x.Get(r.Parent); err != nil {
		return nil, err
	} else if ok {
		ref := refOf(p)
		it.ParentItem = &ref
	}
	kids, err := x.Children(id)
	if err != nil {
		return nil, err
	}
	for _, k := range kids {
		it.Children = append(it.Children, refOf(k))
	}
	if err := e.gatherLinks(x, id, it); err != nil {
		return nil, err
	}
	refs, err := x.ReferredBy(id)
	if err != nil {
		return nil, err
	}
	for _, rr := range refs {
		it.ReferredBy = append(it.ReferredBy, refOf(rr))
	}
	return it, e.markShownReplaced(x, it)
}

func (e *Engine) gatherLinks(x *index.Index, id string, it *Item) error {
	out, err := x.LinksOut(id)
	if err != nil {
		return err
	}
	in, err := x.LinksIn(id)
	if err != nil {
		return err
	}
	for _, ed := range out {
		l := ItemLink{Type: ed.Type, Direction: "out", Ref: refOf(ed.Other), Missing: ed.Missing(), Values: valuesOf(ed)}
		if ed.Missing() {
			l.Ref = Ref{ID: ed.OtherID}
		}
		it.Links = append(it.Links, l)
	}
	for _, ed := range in {
		name := ed.Type + "-from"
		if lt, ok := e.p.LinkType(ed.Type); ok {
			name = lt.Inverse
		}
		it.Links = append(it.Links, ItemLink{Type: name, Direction: "in", Ref: refOf(ed.Other), Values: valuesOf(ed)})
	}
	return nil
}

// Titles gives the title of every item by its ID, so that a reference can be said by the title it leads to.
func (e *Engine) Titles() (map[string]string, error) {
	out := map[string]string{}
	err := e.read(func(_ string, x *index.Index) error {
		rows, err := x.List(index.Filter{})
		for _, r := range rows {
			out[r.ID] = r.Title
		}
		return err
	})
	return out, err
}
