package cli

import (
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
)

// checkPlan refuses a place in the order that says too much or nothing.
func checkPlan(wp engine.Plan) error {
	n := 0
	for _, set := range []bool{wp.Before != "", wp.After != "", wp.First} {
		if set {
			n++
		}
	}
	switch {
	case n > 1:
		return usageErr("plan: give only one of --before, --after and --first")
	case n == 0 && wp.In == "":
		return usageErr("plan: say where to: --in, --before, --after or --first")
	}
	return nil
}

// planWork puts items in the work of one checkpoint, at a place in its order, and takes them out of the others.
func planWork(c *call) (*step, error) {
	var wp engine.Plan
	c.flags()
	c.fs.StringVar(&wp.In, "in", "", "the checkpoint that is to deliver the items")
	c.fs.StringVar(&wp.Before, "before", "", "put them before this item in the work of its checkpoint")
	c.fs.StringVar(&wp.After, "after", "", "put them after this item in the work of its checkpoint")
	c.fs.BoolVar(&wp.First, "first", false, "put them first in the work of the checkpoint")
	changes := c.fs.Bool("changes", false, "report prior checkpoints, including inherited ones, and every changed step")
	pos, err := c.parse()
	if err != nil {
		return nil, err
	}
	if err := c.need(pos, 1, -1, "<id>..."); err != nil {
		return nil, err
	}
	if err := checkPlan(wp); err != nil {
		return nil, err
	}
	wp.Refs = pos
	if *changes {
		return stepOf(wp, showChanges), nil
	}
	return stepOf(wp, showWork), nil
}

// showChanges prints prior ownership and whether each named item or additional step changed.
func showChanges(p engine.Planned) (string, any) {
	var out strings.Builder
	for _, mv := range p.Moves {
		was, word := "-", "unchanged"
		if len(mv.Was) > 0 {
			was = strings.Join(mv.Was, ",")
		}
		if mv.WasVia != "" {
			was += " (via " + mv.WasVia + ")"
		}
		to := mv.Checkpoint
		switch {
		case mv.AlsoChanged:
			to = was
			word = "step changed in " + strings.Join(mv.StepCheckpoints, ",")
		case mv.Changed:
			word = "changed"
		}
		out.WriteString(engine.Cols(mv.ID, was+" -> "+to, word, mv.Title) + "\n")
	}
	return out.String(), p.Moves
}

// showWork prints one line for each item that was planned.
func showWork(p engine.Planned) (string, any) {
	var out strings.Builder
	for _, r := range p.Rows {
		out.WriteString(r.ID + "  " + p.Checkpoint + "  " + r.Title + "\n")
	}
	return out.String(), p.Rows
}
