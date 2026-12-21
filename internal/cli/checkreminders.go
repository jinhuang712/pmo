package cli

import (
	"fmt"
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
)

// listedReminder is a reminder of check --reminders --json: the items it names, whole, or the files when it names
// files and no items.
type listedReminder struct {
	Text   string              `json:"text"`
	IDs    []string            `json:"ids,omitempty"`
	Others map[string][]string `json:"others,omitempty"`
	Files  []string            `json:"files,omitempty"`
}

// printReminders prints every reminder whole on stdout, each item it names on a line of its own with its title,
// since the reminders on stderr name ten items and count the rest. A reminder breaks no rule, so it ends the command
// with no failure.
func (c *call) printReminders(found []engine.Reminder, o cutOptions) error {
	if c.json {
		return c.printJSON(remindersJSON(found))
	}
	titles, err := c.titlesByID()
	if err != nil {
		return err
	}
	return c.printCut(o, func(*cut) {
		for _, r := range found {
			c.printf("%s (%d)\n", r.Text, len(r.IDs))
			for _, id := range r.IDs {
				c.printReminded(r, id, titles)
			}
		}
	})
}

func remindersJSON(found []engine.Reminder) []listedReminder {
	out := make([]listedReminder, len(found))
	for i, r := range found {
		out[i] = listedReminder{Text: r.Text, IDs: nonNil(r.IDs), Others: r.Others}
		if r.Files {
			out[i].IDs, out[i].Files = nil, r.IDs
		}
	}
	return out
}

func (c *call) printReminded(r engine.Reminder, id string, titles map[string]string) {
	if r.Files {
		c.printf("  %s\n", id)
		return
	}
	c.refs.Mark()
	line := "  " + id + "  " + titles[id]
	if others := r.Others[id]; len(others) > 0 {
		line += fmt.Sprintf("  (%s)", strings.Join(others, ", "))
	}
	c.printf("%s\n", line)
}

// titles gives the title of every item by its ID.
func (c *call) titlesByID() (map[string]string, error) {
	rows, err := c.engine().List(engine.ListRequest{})
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(rows))
	for _, r := range rows {
		out[r.ID] = r.Title
	}
	return out, nil
}
