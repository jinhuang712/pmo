package cli

import "github.com/jinhuang712/pmo/internal/engine"

func planMerge(c *call) (*step, error) {
	var into string
	c.flags()
	c.fs.StringVar(&into, "into", "", "item to merge into")
	pos, err := c.parse()
	if err != nil {
		return nil, err
	}
	if err := c.need(pos, 1, 1, "<from> --into <to>"); err != nil {
		return nil, err
	}
	if into == "" {
		return nil, usageErr("merge requires --into <to>")
	}
	ch := engine.MergeItem{From: pos[0], Into: into}
	return stepOf(ch, func(m engine.Merged) (string, any) {
		return "merged " + m.From + " into " + m.Into + "  " + m.Title + "\n",
			map[string]string{"from": m.From, "into": m.Into, "title": m.Title}
	}), nil
}
