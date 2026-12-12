package cli

import (
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
)

func planSet(c *call) (*step, error) {
	var bodyFlag string
	c.flags()
	c.fs.StringVar(&bodyFlag, "body", "", "replace the body: - for stdin or @<file>")
	c.args = setArgs(c.args)
	pos, err := c.parse()
	if err != nil {
		return nil, err
	}
	if err := c.need(pos, 1, -1, "<id> <field>=<value>... or --body"); err != nil {
		return nil, err
	}
	if len(pos) == 1 && bodyFlag == "" && c.inlineBody == nil {
		return nil, usageErr("set: nothing to change; give <field>=<value> or --body")
	}
	sp := engine.Set{Ref: pos[0]}
	if sp.Fields, err = parseAssigns(pos[1:]); err != nil {
		return nil, err
	}
	if err := c.readFieldWords(sp.Fields); err != nil {
		return nil, err
	}
	if bodyFlag != "" || c.inlineBody != nil {
		body, err := c.readItemBody(bodyFlag)
		if err != nil {
			return nil, err
		}
		sp.Body = &body
	}
	return stepOf(sp, itemLine), nil
}

func parseAssigns(words []string) ([]engine.Field, error) {
	var out []engine.Field
	for _, w := range words {
		field, value, ok := strings.Cut(w, "=")
		if !ok || field == "" {
			return nil, usageErr("set: expected <field>=<value>, found %q", w)
		}
		out = append(out, engine.Field{Name: field, Value: value})
	}
	return out, nil
}

// setArgs reads the changes of `pmo set` in every form that assignsOf takes, leaving its first word, the ID, as it is.
func setArgs(args []string) []string {
	at := slices.IndexFunc(args, func(a string) bool { return !strings.HasPrefix(a, "-") })
	if at < 0 {
		return assignsOf(args)
	}
	return slices.Concat(assignsOf(args[:at]), args[at:at+1], assignsOf(args[at+1:]))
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
