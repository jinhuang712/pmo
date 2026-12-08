package cli

import (
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
)

// setSpec is what set was asked to change.
type setSpec struct {
	ref      string
	assigns  [][2]string
	bodyFlag string
	body     string
}

func planSet(c *call) (*step, error) {
	var sp setSpec
	c.flags()
	c.fs.StringVar(&sp.bodyFlag, "body", "", "replace the body: - for stdin or @<file>")
	pos, err := c.parse()
	if err != nil {
		return nil, err
	}
	if err := c.need(pos, 1, -1, "<id> <field>=<value>... or --body"); err != nil {
		return nil, err
	}
	if len(pos) == 1 && sp.bodyFlag == "" {
		return nil, usageErr("set: nothing to change; give <field>=<value> or --body")
	}
	sp.ref = pos[0]
	if sp.assigns, err = parseAssigns(pos[1:]); err != nil {
		return nil, err
	}
	if sp.bodyFlag != "" {
		if sp.body, err = c.readBody(sp.bodyFlag); err != nil {
			return nil, err
		}
	}
	var id string
	return &step{
		apply: func(m *store.Model, x *index.Index) error {
			var err error
			id, err = c.applySet(m, x, sp)
			return err
		},
		show: itemLine(&id),
	}, nil
}

func (c *call) applySet(m *store.Model, x *index.Index, sp setSpec) (string, error) {
	id, err := x.Resolve(sp.ref)
	if err != nil {
		return "", fail("%v", err)
	}
	it := m.Items[id]
	was := *it
	for _, a := range sp.assigns {
		if err := assign(it, a[0], a[1]); err != nil {
			return "", err
		}
	}
	followStatus(c.p, it, was)
	followValue(it, was, sp.assigns)
	if sp.bodyFlag != "" {
		if it.Body, err = resolveRefs(x, sp.body); err != nil {
			return "", err
		}
	}
	return id, nil
}

// followStatus keeps the fields that depend on the status in step with it. An item that goes beside the main line keeps
// the stage it left, and one that comes back drops it. Work that is taken up again is no longer proven, so its old proof goes.
func followStatus(p *preset.Preset, it *store.Item, was store.Item) {
	switch {
	case !p.IsSide(it.Status):
		it.From = ""
	case it.From == "" && !p.IsSide(was.Status):
		it.From = was.Status
	}
	reopened := was.Status == p.DoneStatus && it.Status != p.DoneStatus && !p.IsSide(it.Status)
	if reopened && it.Proof == was.Proof {
		it.Proof = ""
	}
}

// followValue drops what a new value or a new target leaves behind. The old result judged the old value against the old target,
// and the old proof names the run that gave the old value, so each goes unless the same command gives it anew.
func followValue(it *store.Item, was store.Item, assigns [][2]string) {
	given := func(field string) bool {
		return slices.ContainsFunc(assigns, func(a [2]string) bool { return a[0] == field })
	}
	if (it.Value != was.Value || it.Target != was.Target) && !given("result") {
		it.Result = ""
	}
	if it.Value != was.Value && !given("proof") {
		it.Proof = ""
	}
}

func parseAssigns(words []string) ([][2]string, error) {
	var out [][2]string
	for _, w := range words {
		field, value, ok := strings.Cut(w, "=")
		if !ok || field == "" {
			return nil, usageErr("set: expected <field>=<value>, found %q", w)
		}
		out = append(out, [2]string{field, value})
	}
	return out, nil
}
