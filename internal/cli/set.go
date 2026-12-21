package cli

import (
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
)

func planSet(c *call) (*step, error) {
	var bodyFlag, appendFlag textFlag
	c.flags()
	c.fs.Var(&bodyFlag, "body", "replace the body: text, - for stdin, or @<file>")
	c.fs.Var(&appendFlag, "append", "append to the body: text, - for stdin, or @<file>")
	pos, err := c.parseSet()
	if err != nil {
		return nil, err
	}
	if err := c.need(pos, 1, -1, "<id> <field>=<value>..., --body or --append"); err != nil {
		return nil, err
	}
	if bodyFlag.set && appendFlag.set {
		return nil, usageErr("set: give only one of --body and --append")
	}
	if len(pos) == 1 && !bodyFlag.set && !appendFlag.set && c.inlineBody == nil {
		return nil, usageErr("set: nothing to change; give <field>=<value>, --body or --append")
	}
	sp := engine.Set{Ref: pos[0]}
	if sp.Fields, err = c.readAssigns(pos[1:]); err != nil {
		return nil, err
	}
	if err := c.setBodyChanges(&sp, bodyFlag, appendFlag); err != nil {
		return nil, err
	}
	if mv, err := parentMove(sp); mv != nil || err != nil {
		return mv, err
	}
	return stepOf(sp, itemLine), nil
}

func (c *call) setBodyChanges(sp *engine.Set, bodyFlag, appendFlag textFlag) error {
	if appendFlag.set {
		text, err := c.readBodyFlag("append", appendFlag)
		if err != nil {
			return err
		}
		sp.Append = &text
		return nil
	}
	if bodyFlag.set || c.inlineBody != nil {
		text, err := c.readBodyFlag("body", bodyFlag)
		if err != nil {
			return err
		}
		sp.Body = &text
	}
	return nil
}

// readAssigns reads the changes of set, with the words of other tools for a status and a priority as pmo says them.
func (c *call) readAssigns(words []string) ([]engine.Field, error) {
	fields, err := parseAssigns(words, c.literalArgs)
	if err != nil {
		return nil, err
	}
	return fields, c.readFieldWords(fields)
}

func parseAssigns(words []string, literal int) ([]engine.Field, error) {
	var out []engine.Field
	for i, w := range words {
		field, value, ok := strings.Cut(w, "=")
		if !ok || field == "" {
			return nil, usageErr("set: expected <field>=<value>, found %q", w)
		}
		if i < len(words)-literal && strings.HasPrefix(value, "@") && len(value) > 1 {
			return nil, usageErr("set: %s= takes text; only --body @<file> and --append @<file> read a file. Give the text directly or use -- %s=@<text> for a literal leading @", field, field)
		}
		out = append(out, engine.Field{Name: field, Value: value})
	}
	return out, nil
}

// setArgs reads the changes of `pmo set` in every form that assignsOf takes, leaving its first word, the ID, as it is.
// parseSet reads the words of set: help first, before a field could take --help as its value, and then the forms of
// the fields that agents reach for.
func (c *call) parseSet() ([]string, error) {
	if err := c.helpOnLine(); err != nil {
		return nil, err
	}
	c.args = setArgs(c.args)
	return c.parse()
}

func setArgs(args []string) []string {
	at := firstSetPositional(args)
	if at < 0 {
		return assignsOf(args)
	}
	return slices.Concat(assignsOf(args[:at]), args[at:at+1], assignsOf(args[at+1:]))
}

func firstSetPositional(args []string) int {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			return nextIndex(i, len(args))
		}
		if !strings.HasPrefix(a, "-") {
			return i
		}
		if setFlagTakesNext(a) {
			i++
		}
	}
	return -1
}

func nextIndex(i, n int) int {
	if i+1 < n {
		return i + 1
	}
	return -1
}

func setFlagTakesNext(a string) bool {
	if slices.Contains(setValueFlags, a) {
		return true
	}
	name, _, hasValue := strings.Cut(strings.TrimLeft(a, "-"), "=")
	return !hasValue && slices.Contains(setFields, name)
}

// readFieldWords puts a status in the words of another tool, and a priority in another case, as pmo says them.
func (c *call) readFieldWords(fields []engine.Field) error {
	for i, f := range fields {
		switch {
		case f.Name == "status" && f.Value != "":
			s, err := c.statusOf(f.Value)
			if err != nil {
				return err
			}
			fields[i].Value = s
		case f.Name == "priority":
			fields[i].Value = c.priorityOf(f.Value)
		}
	}
	return nil
}

// parentMove reads set <id> parent=<id>, which agents reach for: alone it has one meaning, the move of the item under
// that parent (or to the top, when the value is empty), and it is made as move makes it. Beside other changes it is
// refused with the move that makes it, since one step of set changes fields only.
func parentMove(sp engine.Set) (*step, error) {
	at := slices.IndexFunc(sp.Fields, func(f engine.Field) bool { return f.Name == "parent" })
	if at < 0 {
		return nil, nil
	}
	parent := sp.Fields[at].Value
	if len(sp.Fields) > 1 || sp.Body != nil || sp.Append != nil {
		to := "--in " + parent
		if parent == "" {
			to = "--root"
		}
		return nil, usageErr("set: parent= is the place of the item, which move changes: run `pmo move %s %s`, and set for the other fields", sp.Ref, to)
	}
	mv := engine.Move{Ref: sp.Ref, Place: engine.Place{In: parent, Root: parent == ""}}
	return stepOf(mv, showMoved), nil
}
