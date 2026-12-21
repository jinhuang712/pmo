package cli

import (
	"bytes"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
)

// textBudget is the most that `show` and `tree` print as text unless --whole is given. The hosts of agents cut a
// long output and keep only its ends: in the sessions of a real project, Antigravity cut every output over about
// 10 KB (the smallest it cut was 10,269 bytes), and an agent then reads neither the middle nor how much it missed.
// 8 KB stays under that with room for the hints on stderr and the line that says what was left out.
const textBudget = 8 * 1024

// The help of the flags that print past the budget.
const (
	wholeHelp = "print all of the text, past the 8 KB that the text output is cut at"
	pageHelp  = "print this page of the text, which is cut in pages of 8 KB; 1 is the first"
)

// itemsNamed is how many of the items left out the note names; the rest it counts.
const itemsNamed = 5

// cut holds what a command prints as text, so that it can be cut at textBudget and end with a line that says what
// was left out and how to print it all.
type cut struct {
	buf   bytes.Buffer
	out   io.Writer
	marks []cutMark
	page  int
}

// cutMark is where the text of an item starts, and what names the item: its ID, or its title under --no-ids.
type cutMark struct {
	at   int
	name string
}

// cutOptions are the flags that print past the budget.
type cutOptions struct {
	whole bool
	page  int
}

// cutFlags adds --whole and --page to a command whose text is cut.
func (c *call) cutFlags(whole *bool, page *int) {
	c.fs.BoolVar(whole, "whole", false, wholeHelp)
	c.fs.IntVar(page, "page", 1, pageHelp)
}

// printCut runs write with stdout sent to a cut, and then prints the page of it that o asks for.
func (c *call) printCut(o cutOptions, write func(k *cut)) error {
	k, err := c.startCut(o.whole, o.page)
	if err != nil {
		return err
	}
	write(k)
	return c.finish(k)
}

// startCut sends stdout to a cut of the given page, unless whole asks for all of it. It returns nil when nothing is cut.
func (c *call) startCut(whole bool, page int) (*cut, error) {
	switch {
	case page < 1:
		return nil, usageErr("%s: --page is 1 or more", c.name)
	case whole && page > 1:
		return nil, usageErr("%s: give only one of --whole and --page", c.name)
	case whole || c.json:
		return nil, nil
	}
	k := &cut{out: c.env.Stdout, page: page}
	c.env.Stdout = &k.buf
	return k, nil
}

// mark says that the text of the item id starts here. Under --no-ids the note names it by its title.
func (k *cut) mark(id, title string, refs *engine.Refs) {
	if k == nil {
		return
	}
	name := id
	if refs.Hides() {
		name = "«" + title + "»"
	}
	k.marks = append(k.marks, cutMark{k.buf.Len(), name})
}

// finish prints the page of the text that was asked for, cut at the budget at the end of a line, and then the line
// that says what was left out. A page past the end prints nothing and fails.
func (c *call) finish(k *cut) error {
	if k == nil {
		return nil
	}
	c.env.Stdout = k.out
	text := k.buf.Bytes()
	from, pages := 0, 1
	for at := cutAt(text, textBudget); at < len(text); at = from + cutAt(text[from:], textBudget) {
		if pages == k.page {
			break
		}
		from, pages = at, pages+1
	}
	if pages < k.page {
		return usageErr("%s: --page %d is past the end; the text has %s", c.name, k.page, plural(pages, "page", "pages"))
	}
	to := from + cutAt(text[from:], textBudget)
	_, _ = k.out.Write(text[from:to])
	if to < len(text) {
		_, _ = fmt.Fprintln(k.out, c.cutNote(k, text, to))
	}
	return nil
}

// cutAt is where text is cut: after the last whole line that fits in budget, or at the budget when the first line is longer.
func cutAt(text []byte, budget int) int {
	if len(text) <= budget {
		return len(text)
	}
	if nl := bytes.LastIndexByte(text[:budget], '\n'); nl >= 0 {
		return nl + 1
	}
	return budget
}

// cutNote says how much was left out, of which items, and the command that prints all of it.
func (c *call) cutNote(k *cut, text []byte, at int) string {
	rest := text[at:]
	lines := bytes.Count(rest, []byte("\n"))
	note := fmt.Sprintf("pmo: cut at 8 KB; left out: %s (%s)", plural(lines, "line", "lines"), size(len(rest)))
	if items := leftOut(k.marks, at); items != "" {
		c.refs.Mark() // the note names the items by ID, unless --no-ids
		note += ", " + items
	}
	if c.refs.Hides() {
		// The original arguments can contain IDs, and a title may match several items.
		return fmt.Sprintf("%s; repeat the same read with `--page %d` for the next 8 KB or `--whole` for all of it", note, k.page+1)
	}
	base := c.argsWithout("page", "whole")
	return fmt.Sprintf("%s; `%s --page %d` prints the next 8 KB, and `%s --whole` all of it", note, base, k.page+1, base)
}

// leftOut names the item that the cut fell in and the items after it.
func leftOut(marks []cutMark, at int) string {
	var parts []string
	var after []string
	for i, m := range marks {
		switch {
		case m.at >= at:
			after = append(after, m.name)
		case i+1 == len(marks) || marks[i+1].at > at:
			parts = append(parts, "the rest of "+m.name)
		}
	}
	if len(after) > 0 {
		parts = append(parts, plural(len(after), "item", "items")+": "+named(after))
	}
	return strings.Join(parts, " and ")
}

func named(ids []string) string {
	if len(ids) <= itemsNamed {
		return strings.Join(ids, ", ")
	}
	return strings.Join(ids[:itemsNamed], ", ") + fmt.Sprintf(" and %d others", len(ids)-itemsNamed)
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// kilobyte is the unit that the note gives a size in.
const kilobyte = 1024

func size(n int) string {
	if n < kilobyte {
		return fmt.Sprintf("%d bytes", n)
	}
	return fmt.Sprintf("%d KB", (n+kilobyte/2)/kilobyte)
}

// argsWithout is the command as it was run, without the named flags, so that an agent can run it again with others.
func (c *call) argsWithout(flags ...string) string {
	words := []string{"pmo", c.name}
	args := c.args
	for len(args) > 0 {
		a := args[0]
		args = args[1:]
		name, _, hasValue := strings.Cut(strings.TrimLeft(a, "-"), "=")
		if strings.HasPrefix(a, "-") && slices.Contains(flags, name) {
			if (name == "page" || name == "select") && !hasValue && len(args) > 0 {
				args = args[1:]
			}
			continue
		}
		words = append(words, quoteWord(a))
	}
	return strings.Join(words, " ")
}

// quoteWord puts a word that a shell would split or read in single quotes.
func quoteWord(w string) string {
	if w != "" && !strings.ContainsAny(w, " \t\n'\"$`\\*?[]{}()<>|&;#~!") {
		return w
	}
	return "'" + strings.ReplaceAll(w, "'", `'\''`) + "'"
}

// summaryFew is how many items of each list of a module the text of summary shows unless --whole is given: the first,
// which come in the order of what is nearest. A large project then prints a few dozen lines that an agent reads in one
// go, where it printed over a hundred.
const summaryFew = 5

// fewFlags adds --whole and --page to a command whose text shows a few items of each group and is cut.
func (c *call) fewFlags(o *cutOptions) {
	c.fs.BoolVar(&o.whole, "whole", false, "print every item of every group, and all of the text past 8 KB")
	c.fs.IntVar(&o.page, "page", 1, pageHelp)
}

// printFew prints a text with a few items of each group, unless --whole asks for all, then a line that says what was
// left out and the command that prints it all. The text is cut at 8 KB as show and tree are.
func (c *call) printFew(o cutOptions, n int, text func(*engine.Few) string) error {
	f := &engine.Few{N: n}
	if o.whole {
		f.N = 0
	}
	return c.printCut(o, func(*cut) {
		c.printf("%s", text(f))
		if left := f.String(); left != "" {
			if c.refs.Hides() {
				c.printf("pmo: left out: %s; repeat the same read with `--whole` to print them all\n", left)
			} else {
				c.printf("pmo: left out: %s; `%s --whole` prints them all\n", left, c.argsWithout("page", "whole"))
			}
		}
	})
}
