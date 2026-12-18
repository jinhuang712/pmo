package cli

import (
	"fmt"
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
)

// upgrade changes the store to the newest version of the format.
func (c *call) upgrade() error {
	c.flags()
	pos, err := c.parse()
	if err != nil {
		return err
	}
	if err := c.need(pos, 0, 0, "no arguments"); err != nil {
		return err
	}
	done, err := c.engine().Upgrade()
	if err != nil {
		return err
	}
	if done.From == done.To && done.FromForm == done.ToForm {
		return c.printWrite(fmt.Sprintf("project.pmo is already format %d, %s; nothing changed\n", done.To, done.ToForm), done)
	}
	if err := c.printWrite(upgradedText(done), done); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(c.env.Stderr, "pmo: reminder: every clone of this project needs a pmo that reads format %d, %s, from now on; `pmo version` names the formats a pmo reads\n", done.To, done.ToForm)
	return nil
}

// upgradedText says what an upgrade changed.
func upgradedText(done engine.Upgraded) string {
	var b strings.Builder
	fmt.Fprintf(&b, "upgraded project.pmo from format %d, %s, to format %d, %s\n", done.From, done.FromForm, done.To, done.ToForm)
	if done.From != done.To {
		fmt.Fprintf(&b, "moved the step of %s to the %s that %s\n", count(done.Steps, "item"), count(done.Links, "link"), oneOrMany(done.Links, "delivers it", "deliver them"))
	}
	if done.Dropped > 0 {
		fmt.Fprintf(&b, "dropped the step of %s that nothing delivers\n", count(done.Dropped, "item"))
	}
	fmt.Fprintf(&b, "%d bytes before, %d bytes after, %d%%\n", done.Before, done.After, percent(done.After, done.Before))
	for _, line := range done.Git {
		b.WriteString(line + "\n")
	}
	return b.String()
}

// percent is a of b in whole percent, rounded.
func percent(a, b int64) int64 {
	if b == 0 {
		return 0
	}
	return (200*a + b) / (2 * b)
}
