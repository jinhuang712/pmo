package cli

import (
	"io"
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
)

// textFlag is a flag that knows whether it was given, since an empty text is a value.
type textFlag struct {
	set bool
	val string
}

func (t *textFlag) String() string { return t.val }

func (t *textFlag) Set(v string) error {
	t.set, t.val = true, v
	return nil
}

func planEdit(c *call) (*step, error) {
	var oldText, newText textFlag
	c.flags()
	c.fs.Var(&oldText, "old", "the text to replace; - reads it from stdin")
	c.fs.Var(&newText, "new", "the text to put in its place; - reads it from stdin")
	pos, err := c.parse()
	if err != nil {
		return nil, err
	}
	if err := c.need(pos, 1, 1, "<id> --old <text> --new <text>"); err != nil {
		return nil, err
	}
	if err := c.settleTexts(&oldText, &newText); err != nil {
		return nil, err
	}
	ch := engine.Edit{Ref: pos[0], Old: oldText.val, New: newText.val}
	return stepOf(ch, func(ed engine.Edited) (string, any) {
		return ed.ID + "  " + ed.Title + "\n", map[string]string{"id": ed.ID, "title": ed.Title}
	}), nil
}

// settleTexts checks the two flags of edit and reads from stdin the one that says "-".
func (c *call) settleTexts(oldText, newText *textFlag) error {
	if !oldText.set || !newText.set || oldText.val == "" {
		return usageErr("edit: give --old with the text to replace and --new with the text to put in its place")
	}
	if oldText.val == "-" && newText.val == "-" {
		return usageErr("edit: only one of --old and --new may read stdin")
	}
	for _, t := range []*textFlag{oldText, newText} {
		if t.val != "-" {
			continue
		}
		if c.inBatch {
			return usageErr("edit: - reads stdin, which a batch uses; give the text itself")
		}
		text, err := c.readText()
		if err != nil {
			return err
		}
		t.val = text
	}
	return nil
}

// readText reads stdin as a piece of text. One line end at its end is dropped,
// since a shell adds it and a body does not end with one.
func (c *call) readText() (string, error) {
	data, err := io.ReadAll(c.env.Stdin)
	if err != nil {
		return "", fail("reading stdin: %v", err)
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	return strings.TrimSuffix(text, "\n"), nil
}
