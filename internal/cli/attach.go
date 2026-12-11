package cli

import (
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
)

func planAttach(c *call) (*step, error) {
	var role string
	c.flags()
	c.fs.StringVar(&role, "role", "", "role of each file: "+strings.Join(c.p.FileRoles, ", "))
	return c.planFiles(func(a engine.Attach) engine.Change {
		a.Role = role
		return a
	})
}

func planDetach(c *call) (*step, error) {
	c.flags()
	return c.planFiles(func(a engine.Attach) engine.Change { return engine.Detach(a) })
}

// planFiles changes the files of one item. The files are taken from the store that the command was pointed at,
// which a line of a batch may name for itself.
func (c *call) planFiles(build func(engine.Attach) engine.Change) (*step, error) {
	pos, err := c.parse()
	if err != nil {
		return nil, err
	}
	if err := c.need(pos, 2, -1, "<id> <file>..."); err != nil {
		return nil, err
	}
	return stepOf(build(engine.Attach{Ref: pos[0], Files: pos[1:], Dir: c.dir}), showFiles), nil
}

// showFiles prints the files of an item in order: <id>  <files>, or a dash when it has none.
func showFiles(a engine.Attached) (string, any) {
	list := "-"
	if len(a.Files) > 0 {
		list = filesWithRoles(a.Files, a.FileRoles)
	}
	out := map[string]any{"id": a.ID, "files": a.Files}
	if len(a.FileRoles) > 0 {
		out["file_roles"] = a.FileRoles
	}
	return a.ID + "  " + list + "\n", out
}

func filesWithRoles(files []string, roles map[string]string) string {
	if len(roles) == 0 {
		return strings.Join(files, ", ")
	}
	labels := make([]string, 0, len(files))
	for _, f := range files {
		if role := roles[f]; role != "" {
			f += " (" + role + ")"
		}
		labels = append(labels, f)
	}
	return strings.Join(labels, ", ")
}
