package cli

import (
	"fmt"
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
)

// conflicts lists the original conflicts in a store that git holds as unmerged. Listing is no failure, so it
// exits 0 whether or not there is a conflict.
func (c *call) conflicts() error {
	c.flags()
	pos, err := c.parse()
	if err != nil {
		return err
	}
	if err := c.need(pos, 0, 0, "no arguments"); err != nil {
		return err
	}
	found, err := c.engine().Conflicts()
	if err != nil {
		return err
	}
	if c.json {
		return c.printJSON(found)
	}
	c.printConflicts(found)
	return nil
}

func (c *call) printConflicts(found engine.Conflicts) {
	switch {
	case !found.Unmerged:
		c.printf("the store is not unmerged in git, so no conflict is waiting\n")
		return
	case len(found.Conflicts) == 0:
		c.printf("%s is unmerged in git, and no conflict is left in it; `git add %s` marks it as merged\n", found.Store, found.Store)
		return
	}
	c.printf("%s is unmerged in git, with %s in %s\n", found.Store, count(len(found.Conflicts), "conflict"), count(itemsOf(found.Conflicts), "item"))
	c.printf("These are the original conflicts. Edits in the working tree do not change this list until you stage the file.\n")
	c.printSides(found)
	for _, cf := range found.Conflicts {
		c.printf("\n%s  %s\n", c.ref(cf.ID), cf.Title)
		c.printConflict(cf)
	}
	c.printf("\nCheck your edits, settle any remaining differences with `pmo set`, then mark the store as merged with `git add %s` and let git go on.\n", found.Store)
}

// printSides says which side is which. In a rebase git's ours is the branch that is rebased onto.
func (c *call) printSides(found engine.Conflicts) {
	if found.Operation != "" {
		c.printf("a %s is stopped; its two sides are\n", found.Operation)
	} else {
		c.printf("its two sides are\n")
	}
	c.printf("  %-7s %s\n  %-7s %s\n", found.Ours.Word, found.Ours, found.Theirs.Word, found.Theirs)
	if found.Missing != "" {
		c.printf("%s has no store file, so what it removed shows as items that it removed\n", found.Missing)
	}
}

func (c *call) printConflict(cf engine.Conflict) {
	switch cf.Field {
	case "item":
		c.printf("  item: %s\n", cf.Note)
		c.printItemSides(cf)
	case "body":
		c.printBody(cf)
	default:
		if cf.Note != "" {
			c.printf("  %s: %s\n", cf.Field, cf.Note)
		} else {
			c.printf("  %s\n", cf.Field)
		}
		for _, v := range [][2]string{{"started from", cf.Base}, {"ours", cf.Ours}, {"theirs", cf.Theirs}} {
			c.printf("    %-12s %s\n", v[0], quoted(v[1]))
		}
	}
}

// printItemSides shows the whole item as each side has it, since a whole item is what conflicts.
func (c *call) printItemSides(cf engine.Conflict) {
	for _, v := range [][2]string{{"started from", cf.Base}, {"ours", cf.Ours}, {"theirs", cf.Theirs}} {
		c.printf("    %s\n", v[0])
		c.printLines(textLines(v[1]), "      ", "(no such item)")
	}
}

func (c *call) printBody(cf engine.Conflict) {
	c.printf("  body, %s that both sides changed\n", count(len(cf.Hunks), "place"))
	for i, h := range cf.Hunks {
		if len(cf.Hunks) > 1 {
			c.printf("    place %d\n", i+1)
		}
		for _, v := range []struct {
			label string
			lines []string
		}{{"started from", h.Base}, {"ours", h.Ours}, {"theirs", h.Theirs}} {
			c.printf("    %s\n", v.label)
			c.printLines(v.lines, "      ", "(no lines)")
		}
	}
}

// printLines prints lines behind a bar, so that a blank line and the end of the text can be seen.
func (c *call) printLines(lines []string, indent, none string) {
	if len(lines) == 0 {
		c.printf("%s%s\n", indent, none)
		return
	}
	for _, l := range lines {
		c.printf("%s| %s\n", indent, l)
	}
}

// textLines splits a text into lines. No text is no lines.
func textLines(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(text, "\n")
}

func quoted(v string) string {
	if v == "" {
		return "(none)"
	}
	return fmt.Sprintf("%q", v)
}

func count(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// oneOrMany picks the words for one thing or for several.
func oneOrMany(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// itemsOf is how many items the conflicts are in.
func itemsOf(cs []engine.Conflict) int {
	ids := map[string]bool{}
	for _, cf := range cs {
		ids[cf.ID] = true
	}
	return len(ids)
}
