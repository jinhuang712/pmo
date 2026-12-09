package engine

import (
	"github.com/jinhuang712/pmo/internal/index"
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
}

// Ref is a short form of an item that another one points at.
type Ref struct {
	ID     string `json:"id"`
	Number string `json:"number"`
	Status string `json:"status,omitempty"`
	Title  string `json:"title"`
}

// ItemLink is a relation of an item, out of it or into it.
type ItemLink struct {
	Type      string `json:"type"`
	Direction string `json:"direction"` // "out" or "in"
	Ref
	Missing bool `json:"missing,omitempty"`
}

func refOf(r index.Row) Ref {
	return Ref{ID: r.ID, Number: r.NumberOrMark(), Status: r.Status, Title: r.Title}
}

// Show gives an item in full.
func (e *Engine) Show(ref string) (*Item, error) {
	var it *Item
	err := e.read(func(_ string, x *index.Index) error {
		id, err := x.Resolve(ref)
		if err != nil {
			return fail("%v", err)
		}
		it, err = e.gatherShow(x, id)
		return err
	})
	return it, err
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
	return it, nil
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
		l := ItemLink{Type: ed.Type, Direction: "out", Ref: refOf(ed.Other), Missing: ed.Missing()}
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
		it.Links = append(it.Links, ItemLink{Type: name, Direction: "in", Ref: refOf(ed.Other)})
	}
	return nil
}
