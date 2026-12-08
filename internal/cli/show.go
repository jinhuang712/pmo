package cli

import (
	"cmp"
	"fmt"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
)

// showItem is what show prints as JSON.
type showItem struct {
	index.Row
	Was        []string   `json:"was,omitempty"`
	Body       string     `json:"body,omitempty"`
	ParentItem *showRef   `json:"parent_item,omitempty"`
	Children   []showRef  `json:"children"`
	Links      []showLink `json:"links"`
	ReferredBy []showRef  `json:"referred_by"`
}

type showRef struct {
	ID     string `json:"id"`
	Number string `json:"number"`
	Status string `json:"status,omitempty"`
	Title  string `json:"title"`
}

type showLink struct {
	Type      string `json:"type"`
	Direction string `json:"direction"` // "out" or "in"
	showRef
	Missing bool `json:"missing,omitempty"`
}

func refOf(r index.Row) showRef {
	return showRef{ID: r.ID, Number: r.NumberOrMark(), Status: r.Status, Title: r.Title}
}

func (c *call) show() error {
	c.flags()
	pos, err := c.parse()
	if err != nil {
		return err
	}
	if err := c.need(pos, 1, 1, "<id>"); err != nil {
		return err
	}
	return c.read(func(_ string, x *index.Index) error {
		id, err := x.Resolve(pos[0])
		if err != nil {
			return fail("%v", err)
		}
		it, err := c.gatherShow(x, id)
		if err != nil {
			return err
		}
		if c.json {
			return c.printJSON(it)
		}
		c.printShow(it)
		return nil
	})
}

func (c *call) gatherShow(x *index.Index, id string) (*showItem, error) {
	r, _, err := x.Get(id)
	if err != nil {
		return nil, err
	}
	it := &showItem{Row: r, Children: []showRef{}, Links: []showLink{}, ReferredBy: []showRef{}}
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
	if err := c.gatherLinks(x, id, it); err != nil {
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

func (c *call) gatherLinks(x *index.Index, id string, it *showItem) error {
	out, err := x.LinksOut(id)
	if err != nil {
		return err
	}
	in, err := x.LinksIn(id)
	if err != nil {
		return err
	}
	for _, e := range out {
		l := showLink{Type: e.Type, Direction: "out", showRef: refOf(e.Other), Missing: e.Missing()}
		if e.Missing() {
			l.showRef = showRef{ID: e.OtherID}
		}
		it.Links = append(it.Links, l)
	}
	for _, e := range in {
		name := e.Type + "-from"
		if lt, ok := c.p.LinkType(e.Type); ok {
			name = lt.Inverse
		}
		it.Links = append(it.Links, showLink{Type: name, Direction: "in", showRef: refOf(e.Other)})
	}
	return nil
}

func (c *call) printShow(it *showItem) {
	c.printf("%s  %s  %s\n", it.ID, it.NumberOrMark(), it.Kind)
	c.printFields(it)
	switch {
	case it.ParentItem != nil:
		c.printf("parent:   %s  %s  %s\n", it.ParentItem.ID, it.ParentItem.Number, it.ParentItem.Title)
	case it.Parent != "":
		c.printf("parent:   %s  (missing)\n", it.Parent)
	}
	printSection(c, "children:", it.Children, func(r showRef) string {
		return fmt.Sprintf("%s  %s  %s  %s", r.ID, r.Number, orDash(r.Status), r.Title)
	})
	printSection(c, "links:", it.Links, func(l showLink) string {
		if l.Missing {
			return fmt.Sprintf("%s  %s  (missing)", l.Type, l.ID)
		}
		return fmt.Sprintf("%s  %s  %s  %s", l.Type, l.ID, l.Number, l.Title)
	})
	printSection(c, "referred by:", it.ReferredBy, func(r showRef) string {
		return fmt.Sprintf("%s  %s  %s", r.ID, r.Number, r.Title)
	})
	if it.Body != "" {
		c.printf("\n%s\n", it.Body)
	}
}

// printSection prints a heading and one indented line for each row, or nothing when there are no rows.
func printSection[T any](c *call, head string, rows []T, line func(T) string) {
	if len(rows) == 0 {
		return
	}
	c.printf("%s\n", head)
	for _, r := range rows {
		c.printf("  %s\n", line(r))
	}
}

// printFields prints the plain fields of an item, each when it has a value.
func (c *call) printFields(it *showItem) {
	status := ""
	if it.Status != "" {
		status = c.p.Mark(it.Status) + " " + it.Status
		if it.From != "" {
			status += ", after " + it.From
		}
	}
	result := ""
	if k, ok := c.p.Kind(it.Kind); ok && k.Eval {
		result = it.Mark(c.p) + " " + cmp.Or(it.Result, "none")
	}
	for _, f := range []struct{ label, value string }{
		{"title:    ", it.Title}, {"was:      ", strings.Join(it.Was, ", ")}, {"summary:  ", it.Summary},
		{"status:   ", status}, {"target:   ", it.Target}, {"value:    ", it.Value}, {"result:   ", result}, {"proof:    ", it.Proof}, {"path:     ", it.Path}, {"priority: ", it.Priority}, {"class:    ", it.Class},
		{"effort:   ", it.Effort}, {"tags:     ", strings.Join(it.Tags, " ")}, {"files:    ", strings.Join(it.Files, ", ")},
	} {
		if f.value != "" {
			c.printf("%s%s\n", f.label, f.value)
		}
	}
}
