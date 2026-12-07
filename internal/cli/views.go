package cli

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/views"
)

// resolveIn turns the value of --in into an ID, or "" when it is empty.
func resolveIn(x *index.Index, in string) (string, error) {
	if in == "" {
		return "", nil
	}
	id, err := x.Resolve(in)
	if err != nil {
		return "", fail("--in: %v", err)
	}
	return id, nil
}

// findArgs are what find was asked for.
type findArgs struct {
	text  string
	kinds stringList
	in    string
	limit int
}

func (c *call) parseFind() (findArgs, error) {
	var a findArgs
	var limit string
	c.flags()
	c.fs.Var(&a.kinds, "kind", "keep items of this kind")
	c.fs.StringVar(&a.in, "in", "", "keep the descendants of this item")
	c.fs.StringVar(&limit, "limit", "", "the most hits to print; 20 when it is not given")
	pos, err := c.parse()
	if err != nil {
		return a, err
	}
	if err := c.need(pos, 1, -1, "<text>"); err != nil {
		return a, err
	}
	if err := checkValues("kind", a.kinds, c.p.KindNames()); err != nil {
		return a, err
	}
	a.text = strings.Join(pos, " ")
	a.limit, err = parseLimit(limit)
	return a, err
}

func (c *call) find() error {
	a, err := c.parseFind()
	if err != nil {
		return err
	}
	return c.read(func(_ string, x *index.Index) error {
		id, err := resolveIn(x, a.in)
		if err != nil {
			return err
		}
		hits, err := views.Find(x, views.FindOpts{Text: a.text, Kinds: a.kinds, In: id, Limit: a.limit})
		if err != nil {
			return err
		}
		if c.json {
			return c.printJSON(nonNil(hits))
		}
		for _, h := range hits {
			c.printf("%s  %s  %s\n  %s\n", h.ID, h.Kind, h.Title, h.Snippet)
		}
		return nil
	})
}

func parseLimit(s string) (int, error) {
	if s == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 {
		return 0, usageErr("--limit takes a number of 1 or more, not %q", s)
	}
	return n, nil
}

func (c *call) board() error {
	var o views.BoardOpts
	var in string
	c.flags()
	c.fs.StringVar(&in, "in", "", "keep the descendants of this item")
	c.fs.StringVar(&o.By, "by", "", "split each block by "+strings.Join(views.ByFields, ", "))
	c.fs.BoolVar(&o.All, "all", false, "also print the statuses that an item is done with")
	pos, err := c.parse()
	if err != nil {
		return err
	}
	if err := checkValues("kind", pos, c.p.KindNames()); err != nil {
		return err
	}
	if o.By != "" && !slices.Contains(views.ByFields, o.By) {
		return usageErr("--by takes one of: %s", strings.Join(views.ByFields, ", "))
	}
	o.Kinds = pos
	return c.read(func(_ string, x *index.Index) error {
		var err error
		if o.In, err = resolveIn(x, in); err != nil {
			return err
		}
		b, err := views.MakeBoard(x, c.p, o)
		if err != nil {
			return err
		}
		if c.json {
			return c.printJSON(b)
		}
		c.printf("%s", b.Text())
		return nil
	})
}

func (c *call) summary() error {
	var in string
	c.flags()
	c.fs.StringVar(&in, "in", "", "print this module only")
	pos, err := c.parse()
	if err != nil {
		return err
	}
	if err := c.need(pos, 0, 0, "no arguments"); err != nil {
		return err
	}
	return c.read(func(path string, x *index.Index) error {
		id, err := c.moduleIn(x, in)
		if err != nil {
			return err
		}
		s, err := views.MakeSummary(x, c.p, filepath.Base(filepath.Dir(path)), id)
		if err != nil {
			return err
		}
		if c.json {
			return c.printJSON(s)
		}
		c.printf("%s", s.Text(c.p))
		return nil
	})
}

// moduleIn resolves the value of --in, which must name a module, or be empty.
func (c *call) moduleIn(x *index.Index, in string) (string, error) {
	id, err := resolveIn(x, in)
	if err != nil || id == "" {
		return id, err
	}
	return id, c.requireModule(x, id)
}

// requireModule fails unless the item is a module.
func (c *call) requireModule(x *index.Index, id string) error {
	r, ok, err := x.Get(id)
	if err != nil || !ok {
		return fail("item %s vanished", id)
	}
	if k, _ := c.p.Kind(r.Kind); k.Role != preset.RoleModule {
		return fail("--in: %s is a %s, and summary shows a module", id, r.Kind)
	}
	return nil
}

func (c *call) matrix() error {
	var in string
	c.flags()
	c.fs.StringVar(&in, "in", "", "keep the descendants of this item")
	pos, err := c.parse()
	if err != nil {
		return err
	}
	if err := c.need(pos, 0, 0, "no arguments"); err != nil {
		return err
	}
	return c.read(func(_ string, x *index.Index) error {
		id, err := resolveIn(x, in)
		if err != nil {
			return err
		}
		m, err := views.MakeMatrix(x, c.p, id)
		if err != nil {
			return err
		}
		if c.json {
			return c.printJSON(m)
		}
		c.printf("%s", m.Text())
		return nil
	})
}
