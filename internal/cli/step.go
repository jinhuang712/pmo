package cli

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
)

// step is one change to the store that a command asks for. A step is read from the
// arguments first, and then made by the engine, so that batch can make many in one lock.
type step struct {
	change engine.Change
	// show says what the command prints, once the change is made: the text, and the value for --json.
	show func(result any) (text string, v any, err error)
}

// stepOf makes a step whose change gives a result of the type R, which show turns into what is printed.
func stepOf[R any](ch engine.Change, show func(R) (text string, v any)) *step {
	return &step{change: ch, show: func(result any) (string, any, error) {
		r, ok := result.(R)
		if !ok {
			return "", nil, fmt.Errorf("the engine gave a %T for a %T", result, ch)
		}
		text, v := show(r)
		return text, v, nil
	}}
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
	if err := c.checkSelectFirst(s); err != nil {
		return err
	}
	applied, err := c.engine().Do(s.change)
	c.sayApplied(applied)
	if err != nil {
		return err
	}
	text, v, err := s.show(applied.Results[0])
	if err != nil {
		return err
	}
	if err := c.printResult(text, v, asideOf(applied)); err != nil {
		return err
	}
	c.emitStepHint(s.change, applied.Results[0], applied)
	c.sayDryRun()
	return nil
}

// checkSelectFirst refuses a --select that names no key of the result before the write is made, so that a usage
// error leaves the store as it was and a caller who tries again does not make the change twice. It makes the change
// once in a preview, which writes nothing, to learn the result. Where the preview fails, the real run says why.
func (c *call) checkSelectFirst(s *step) error {
	if !c.json || !c.selectSet || c.dry {
		return nil
	}
	raw, known, ok := c.previewResult(s)
	if !ok {
		return nil
	}
	_, err := selectKeys(raw, c.selected, known)
	return err
}

// previewResult makes the change of a step in a preview, which writes nothing, and gives its JSON result and the keys
// that such a result can have. It says false when the preview fails.
func (c *call) previewResult(s *step) (raw []byte, known []string, ok bool) {
	var links engine.Links
	pre := engine.New(engine.Options{Dir: c.dir, WorkDir: c.env.Dir, Preview: &engine.Preview{}, Version: Version, Links: &links})
	applied, err := pre.Do(s.change)
	if err != nil || len(applied.Results) == 0 {
		return nil, nil, false
	}
	_, v, err := s.show(applied.Results[0])
	if err != nil {
		return nil, nil, false
	}
	raw, err = json.Marshal(v)
	return raw, c.writeKeys(v), err == nil
}

// writeKeys gives the keys that the JSON result of a write can have: those of its value, and those of the links in
// bodies that a write keeps, breaks and loses, which are there only when it kept, broke or lost one, and for set that
// of what it dropped. A value that is no object, such as the items that plan placed, stands under result when links
// come with it.
func (c *call) writeKeys(v any) []string {
	keys := slices.Concat(jsonKeys(reflect.TypeOf(v)), linkKeys)
	if c.name == "set" {
		keys = append(keys, droppedKey)
	}
	if t := reflect.TypeOf(v); t != nil && (t.Kind() == reflect.Slice || t.Kind() == reflect.Array) {
		keys = unionKeys(keys, []string{"result"})
	}
	return keys
}

// printResult prints what a write made, and after it what the write did besides.
func (c *call) printResult(text string, v any, a aside) error {
	if c.json {
		known := c.writeKeys(v)
		v, err := withAside(v, a)
		if err != nil {
			return err
		}
		return c.printJSONKnown(v, known)
	}
	for _, line := range a.lines() {
		text += line + "\n"
	}
	c.markText(text)
	c.printf("%s", text)
	return nil
}

// sayApplied says on stderr what a person must know of a run of changes: the tags that are new to the project and
// close to others, and the docs of the plan that the write removed. The line on stdout stays one line.
func (c *call) sayApplied(a engine.Applied) {
	for _, t := range a.NewTags {
		near := make([]string, len(t.Near))
		for i, k := range t.Near {
			near[i] = fmt.Sprintf("%s (%d)", k.Tag, k.Items)
		}
		_, _ = fmt.Fprintf(c.env.Stderr, "pmo: note: the tag %q is new to the project; close to it: %s\n", t.Tag, strings.Join(near, ", "))
	}
	c.sayPlanDocsRemoved(a.RemovedPlanDocs)
	c.sayDocsLeft(a.DocsLeft)
	c.sayHandWritten(a.DocsKept)
	c.sayDocsForVersion(a.DocsForVersion, byChange)
	c.sayWaitsKept(a.WaitsKept)
}

// sayWaitsKept says of each wait that an unlink left standing why it stands and what changes it, so that the line of
// the unlink is not read as its end.
func (c *call) sayWaitsKept(waits []engine.KeptWait) {
	for _, w := range waits {
		if w.Why == engine.WaitShipped {
			_, _ = fmt.Fprintf(c.env.Stderr, "pmo: note: %s still waits for %s, which it ships, and no link makes that wait: pmo unlink %s ships %s changes it\n", w.From, w.To, w.From, w.To)
			continue
		}
		_, _ = fmt.Fprintf(c.env.Stderr, "pmo: note: %s still waits for %s by its place on the road, and no link makes that wait: moving either of the two changes it\n", w.From, w.To)
	}
}

// sayPlanDocsRemoved names the docs of the plan that an older pmo wrote and that a write has removed, so that
// a person who finds a file gone knows why.
func (c *call) sayPlanDocsRemoved(files []string) {
	if c.dry {
		return // nothing was removed
	}
	for _, f := range files {
		_, _ = fmt.Fprintf(c.env.Stderr, "pmo: removed %s, a doc of the plan, which pmo no longer writes\n", f)
	}
}

// itemLine shows an item as add and set do: <id>  <status>  <title>.
func itemLine(r engine.Row) (string, any) {
	return r.ID + "  " + orDash(r.Status) + "  " + r.Title + "\n", r
}
