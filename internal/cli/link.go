package cli

import (
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
)

const linkArgs = "<id> <type> <id> [result=<met|missed|> | trigger=<action> | step=<rank>]"

func planLink(c *call) (*step, error) {
	c.flags()
	pos, err := c.parse()
	if err != nil {
		return nil, err
	}
	if err := c.need(pos, 3, 4, linkArgs); err != nil {
		return nil, err
	}
	ch := engine.Link{From: pos[0], Type: pos[1], To: pos[2]}
	if len(pos) == 4 {
		if err := parseLinkValue(&ch, pos[3]); err != nil {
			return nil, err
		}
	}
	return stepOf(ch, showLinked), nil
}

func parseLinkValue(l *engine.Link, arg string) error {
	key, val, ok := strings.Cut(arg, "=")
	switch {
	case ok && key == "result":
		l.Result, l.ClearResult = val, val == ""
	case ok && key == "trigger":
		l.Trigger, l.ClearTrigger = val, val == ""
	case ok && key == "step":
		l.Step, l.ClearStep = val, val == ""
	default:
		return usageErr("link: expected result=<met|missed|>, trigger=<action> or step=<rank>, found %q", arg)
	}
	return nil
}

func showLinked(l engine.Linked) (string, any) {
	var line strings.Builder
	line.WriteString(l.From + " " + l.Type + " " + l.To)
	out := map[string]string{"from": l.From, "type": l.Type, "to": l.To}
	for _, kv := range []struct{ key, value string }{{"result", l.Result}, {"trigger", l.Trigger}, {"step", l.Step}} {
		if kv.value != "" {
			line.WriteString("  " + kv.key + "=" + kv.value)
			out[kv.key] = kv.value
		}
	}
	line.WriteByte('\n')
	return line.String(), out
}

func planUnlink(c *call) (*step, error) {
	c.flags()
	pos, err := c.parse()
	if err != nil {
		return nil, err
	}
	if err := c.need(pos, 3, 3, "<id> <type> <id>"); err != nil {
		return nil, err
	}
	return stepOf(engine.Unlink{From: pos[0], Type: pos[1], To: pos[2]}, func(l engine.Linked) (string, any) {
		return l.From + " " + l.Type + " " + l.To + "\n", map[string]string{"from": l.From, "type": l.Type, "to": l.To}
	}), nil
}

func planRm(c *call) (*step, error) {
	var force, unlink bool
	c.flags()
	c.fs.BoolVar(&force, "force", false, "remove it even while it is referenced")
	c.fs.BoolVar(&unlink, "unlink", false, "remove links pointing to it while still refusing children or body references")
	pos, err := c.parse()
	if err != nil {
		return nil, err
	}
	if force && unlink {
		return nil, usageErr("rm: --force and --unlink contradict each other")
	}
	if err := c.need(pos, 1, 1, "<id>"); err != nil {
		return nil, err
	}
	return stepOf(engine.Remove{Ref: pos[0], Force: force, Unlink: unlink}, func(r engine.Removed) (string, any) {
		return "removed " + r.ID + "  " + r.Title + "\n", map[string]string{"removed": r.ID, "title": r.Title}
	}), nil
}
