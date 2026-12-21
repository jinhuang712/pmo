package cli

import (
	"regexp"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
)

func (c *call) addPlaceFlags(pf *engine.Place) {
	c.fs.StringVar(&pf.In, "in", "", "put it under this item")
	c.fs.StringVar(&pf.Before, "before", "", "put it before this sibling")
	c.fs.StringVar(&pf.After, "after", "", "put it after this sibling")
}

func (c *call) addMoveFlags(pf *engine.Place) {
	c.fs.BoolVar(&pf.First, "first", false, "put it first among its siblings")
	c.fs.BoolVar(&pf.Last, "last", false, "put it last among its siblings")
	c.fs.BoolVar(&pf.Root, "root", false, "give it no parent")
}

// checkPlace refuses flags that contradict each other.
func checkPlace(pf engine.Place, name string) error {
	n := 0
	for _, set := range []bool{pf.Before != "", pf.After != "", pf.First, pf.Last} {
		if set {
			n++
		}
	}
	if n > 1 {
		return usageErr("%s: give only one of --before, --after, --first and --last", name)
	}
	if pf.Root && pf.In != "" {
		return usageErr("%s: --root and --in contradict each other", name)
	}
	return nil
}

func planAdd(c *call) (*step, error) {
	var sp engine.Add
	var tags, scopes, on stringList
	var bodyFlag textFlag
	c.flags()
	c.fs.StringVar(&sp.Status, "status", "", "status of the item")
	c.fs.StringVar(&sp.Priority, "priority", "", "priority of the item")
	c.fs.StringVar(&sp.Class, "class", "", "class of the item: its sort within its kind, such as must-have for a feature or todo for an issue")
	c.fs.StringVar(&sp.Effort, "effort", "", "effort of the item: how large the work is")
	c.fs.StringVar(&sp.Proof, "proof", "", "what proved the item, or the run that gave an eval its value")
	c.fs.StringVar(&sp.Note, "note", "", "attention or handoff note attached to this item")
	c.fs.StringVar(&sp.Target, "target", "", "what an eval must come to")
	c.fs.StringVar(&sp.Value, "value", "", "what an eval came to when it was last run")
	c.fs.StringVar(&sp.Result, "result", "", "whether that passes: met or missed")
	c.fs.Var(&tags, "tag", "a tag of the item; the flag may repeat")
	c.fs.Var(&scopes, "scope", "path prefix the item applies to; the flag may repeat")
	c.fs.Var(&on, "on", "kind this taskset applies to by default; the flag may repeat")
	c.fs.StringVar(&sp.Summary, "summary", "", "summary of the item")
	c.fs.Var(&bodyFlag, "body", "body: text, - for stdin, or @<file>")
	c.fs.StringVar(&sp.ID, "id", "", "the ID of the item; by default it is made from the title")
	c.fs.StringVar(&sp.Path, "path", "", "where a module or a doc is written, relative to the store")
	c.addPlaceFlags(&sp.Place)
	pos, err := c.parse()
	if err != nil {
		return nil, err
	}
	if len(pos) == 1 && pos[0] == c.engine().LeadKind() {
		pos = append(pos, engine.LeadTitle)
	}
	if err := c.need(pos, 2, -1, "<kind> <title>"); err != nil {
		return nil, err
	}
	if err := checkPlace(sp.Place, "add"); err != nil {
		return nil, err
	}
	sp.Kind, sp.Tags, sp.Scopes, sp.On = pos[0], tags, scopes, on
	if err := c.readAddInput(&sp, pos[1:], bodyFlag); err != nil {
		return nil, err
	}
	return stepOf(sp, itemLine), nil
}

func (c *call) readAddInput(sp *engine.Add, words []string, bodyFlag textFlag) error {
	if err := c.takeWords(sp, words); err != nil {
		return err
	}
	fields := []engine.Field{{Name: "status", Value: sp.Status}, {Name: "priority", Value: sp.Priority}}
	if err := c.readFieldWords(fields); err != nil {
		return err
	}
	sp.Status, sp.Priority = fields[0].Value, fields[1].Value
	if bodyFlag.set || c.inlineBody != nil {
		var err error
		sp.Body, err = c.readBodyFlag("body", bodyFlag)
		return err
	}
	return nil
}

// A single-letter equation such as a=b is title text. A trailing word
// shaped like a field may instead be a misspelled assignment.
var fieldWord = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]+$`)

func (c *call) takeWords(sp *engine.Add, words []string) error {
	var title []string
	for i, w := range words {
		name, value, ok := strings.Cut(w, "=")
		switch {
		case !ok || i >= len(words)-c.literalArgs:
			title = append(title, w)
		case addField(sp, name):
			if err := setAddField(sp, name, value); err != nil {
				return err
			}
		case len(title) > 0 && fieldWord.MatchString(name):
			return c.unknownAddWord(name, sp.Kind)
		default:
			title = append(title, w)
		}
	}
	sp.Title = strings.Join(title, " ")
	return nil
}

func (c *call) unknownAddWord(name, kind string) error {
	hint := "see pmo add --help for the supported fields"
	switch name {
	case "id", "tag", "in", "before", "after", "body":
		hint = "use --" + name
	case "tags":
		hint = "use --tag for each tag"
	case "parent":
		hint = "use --in for the parent"
	case "checkpoint", "owner":
		if c.p.DeliveryWork(kind) {
			hint = "use pmo plan <id> --in <checkpoint> after adding the item"
		}
	}
	return usageErr("add: unknown field %s=; %s, or put -- before literal title text", name, hint)
}

// addField reports whether name is a field that set takes.
func addField(sp *engine.Add, name string) bool {
	return slices.Contains([]string{"title", "kind", "scope", "on"}, name) || addTarget(sp, name) != nil
}

func addTarget(sp *engine.Add, name string) *string {
	return map[string]*string{
		"summary": &sp.Summary, "status": &sp.Status, "priority": &sp.Priority, "class": &sp.Class,
		"effort": &sp.Effort, "proof": &sp.Proof, "note": &sp.Note, "target": &sp.Target,
		"value": &sp.Value, "result": &sp.Result, "path": &sp.Path,
	}[name]
}

func setAddField(sp *engine.Add, name, value string) error {
	switch name {
	case "title", "kind":
		return usageErr("add: give the %s as the words that stand in its place, not as %s=", name, name)
	case "scope":
		sp.Scopes = append(sp.Scopes, value)
	case "on":
		sp.On = append(sp.On, value)
	default:
		dst := addTarget(sp, name)
		if *dst != "" {
			return usageErr("add: %s is given twice, as a flag and as a word", name)
		}
		*dst = value
	}
	return nil
}
