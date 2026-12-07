package cli

import (
	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/store"
)

// step is one change to the store that a command asks for. A step is read from the
// arguments first, and then made on the model, so that batch can make many in one lock.
type step struct {
	// apply makes the change on the model. x shows the model as it is before the change.
	apply func(m *store.Model, x *index.Index) error
	// show says what the command prints, once the change is made: the text, and the value for --json.
	show func(x *index.Index) (text string, v any, err error)
	// guard says whether the change is checked against the rules of the preset.
	guard guard
}

// planner reads the arguments of a command that changes the store.
type planner func(c *call) (*step, error)

// planned makes the run function of a command from its planner.
func planned(p planner) func(*call) error {
	return func(c *call) error { return c.runPlan(p) }
}

// runPlan makes one step in one locked change of the store, and prints what the command prints.
func (c *call) runPlan(plan planner) error {
	s, err := plan(c)
	if err != nil {
		return err
	}
	after, err := c.mutateWith(s.apply, s.guard)
	if err != nil {
		return err
	}
	defer after.Close()
	text, v, err := s.show(after)
	if err != nil {
		return err
	}
	if c.json {
		return c.printJSON(v)
	}
	c.printf("%s", text)
	return nil
}

// itemLine shows an item as add and set do: <id>  <status>  <title>. The ID is read when the step is shown.
func itemLine(id *string) func(x *index.Index) (string, any, error) {
	return func(x *index.Index) (string, any, error) {
		r, ok, err := x.Get(*id)
		if err != nil || !ok {
			return "", nil, fail("item %s vanished", *id)
		}
		return r.ID + "  " + orDash(r.Status) + "  " + r.Title + "\n", r, nil
	}
}
