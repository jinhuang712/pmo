package cli

import (
	"bufio"
	"errors"
	"fmt"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/store"
)

// The sizes of the buffer that reads the lines of a batch: it starts small and may grow to hold a long line.
const (
	scanStart = 64 * 1024
	scanMax   = 64 * 1024 * 1024
)

// batchLine is one command of a batch.
type batchLine struct {
	no   int
	name string
	args []string
	plan planner
}

// batch runs the commands on stdin in one locked step: the store is read once and written once, and the
// docs are written once. When a command fails, nothing is written.
func (c *call) batch() error {
	c.flags()
	pos, err := c.parse()
	if err != nil {
		return err
	}
	if err := c.need(pos, 0, 0, "no arguments"); err != nil {
		return err
	}
	lines, err := c.readBatch()
	if err != nil {
		return err
	}
	var outputs []string
	after, err := c.mutateChange(change{fn: func(m *store.Model, x *index.Index) error {
		var err error
		outputs, err = c.runBatch(m, x, lines)
		return err
	}})
	if err != nil {
		return err
	}
	after.Close()
	if c.json {
		return c.printJSON(nonNil(trimLines(outputs)))
	}
	for _, o := range outputs {
		c.printf("%s", o)
	}
	return nil
}

func trimLines(in []string) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		out = append(out, strings.TrimSuffix(s, "\n"))
	}
	return out
}

// readBatch reads and checks every line before anything is changed: a line that cannot be read, or that names
// a command a batch does not run, is a usage error.
func (c *call) readBatch() ([]batchLine, error) {
	var lines []batchLine
	sc := bufio.NewScanner(c.env.Stdin)
	sc.Buffer(make([]byte, 0, scanStart), scanMax)
	for no := 1; sc.Scan(); no++ {
		text := strings.TrimSpace(sc.Text())
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		words, err := shellSplit(text)
		if err != nil {
			return nil, usageErr("line %d: %v", no, err)
		}
		plan, ok := batchPlan(words[0])
		if !ok {
			return nil, usageErr("line %d: %q is not a command a batch runs; it runs add, set, edit, move, plan, link, unlink, tag, untag, attach, detach, rename and rm", no, words[0])
		}
		lines = append(lines, batchLine{no: no, name: words[0], args: words[1:], plan: plan})
	}
	if err := sc.Err(); err != nil {
		return nil, fail("reading stdin: %v", err)
	}
	return lines, nil
}

// batchPlan finds the planner of a command that a batch runs.
func batchPlan(name string) (planner, bool) {
	for _, cmd := range commands {
		if cmd.name == name && cmd.plan != nil {
			return cmd.plan, true
		}
	}
	return nil, false
}

// runBatch makes each command on the model, one after the other, so that a command may use an item that an
// earlier one made. It checks the rules of the preset after each, to name the line that breaks one.
func (c *call) runBatch(m *store.Model, x0 *index.Index, lines []batchLine) ([]string, error) {
	var outputs []string
	x, owned := x0, false
	release := func() {
		if owned {
			x.Close()
		}
	}
	defer release()
	for _, ln := range lines {
		text, next, err := c.runLine(m, x, x0, ln)
		if err != nil {
			return nil, atLine(ln.no, err)
		}
		release()
		x, owned = next, true
		outputs = append(outputs, text)
	}
	return outputs, nil
}

// runLine makes one command of a batch, and returns what it prints and the index of the model after it.
func (c *call) runLine(m *store.Model, x, first *index.Index, ln batchLine) (string, *index.Index, error) {
	sub := &call{app: c.app, name: ln.name, args: ln.args, dir: c.dir, inBatch: true}
	st, err := ln.plan(sub)
	if err != nil {
		return "", nil, err
	}
	if err := st.apply(m, x); err != nil {
		return "", nil, err
	}
	next, err := index.Build(m, c.p)
	if err != nil {
		return "", nil, err
	}
	if st.guard == guarded {
		if err := c.refuseNewSince(next, first); err != nil {
			next.Close()
			return "", nil, err
		}
	}
	text, _, err := st.show(next)
	if err != nil {
		next.Close()
		return "", nil, err
	}
	return text, next, nil
}

// atLine says which line of the batch failed, and keeps the exit code of the failure.
func atLine(no int, err error) error {
	if ee, ok := errors.AsType[*exitError](err); ok {
		return &exitError{code: ee.code, msg: fmt.Sprintf("line %d: %s", no, ee.msg)}
	}
	return &exitError{code: ExitFail, msg: fmt.Sprintf("line %d: %v", no, err)}
}

// shellSplit splits a line into words as a shell does: a backslash outside quotes takes the next character,
// single quotes keep everything, and double quotes keep everything but \" and \\.
func shellSplit(line string) ([]string, error) {
	t := &tokenizer{rs: []rune(line)}
	for t.i < len(t.rs) {
		if err := t.next(); err != nil {
			return nil, err
		}
	}
	t.endWord()
	return t.words, nil
}

// tokenizer holds the state of shellSplit: the word being read and the words read.
type tokenizer struct {
	rs     []rune
	i      int
	words  []string
	cur    strings.Builder
	inWord bool
}

func (t *tokenizer) endWord() {
	if t.inWord {
		t.words = append(t.words, t.cur.String())
		t.cur.Reset()
		t.inWord = false
	}
}

// next reads one character, or one quoted part, and moves on.
func (t *tokenizer) next() error {
	r := t.rs[t.i]
	t.i++
	switch r {
	case ' ', '\t':
		t.endWord()
	case '\\':
		if t.i >= len(t.rs) {
			return errors.New("a backslash ends the line")
		}
		t.cur.WriteRune(t.rs[t.i])
		t.i++
		t.inWord = true
	case '\'':
		end := indexRune(t.rs, t.i, '\'')
		if end < 0 {
			return errors.New("a single quote is not closed")
		}
		t.cur.WriteString(string(t.rs[t.i:end]))
		t.i, t.inWord = end+1, true
	case '"':
		end, err := doubleQuoted(t.rs, t.i, &t.cur)
		if err != nil {
			return err
		}
		t.i, t.inWord = end+1, true
	default:
		t.cur.WriteRune(r)
		t.inWord = true
	}
	return nil
}

func indexRune(rs []rune, from int, r rune) int {
	for i := from; i < len(rs); i++ {
		if rs[i] == r {
			return i
		}
	}
	return -1
}

// doubleQuoted reads the inside of a double-quoted word that starts at from, and returns the index of the closing quote.
func doubleQuoted(rs []rune, from int, out *strings.Builder) (int, error) {
	for i := from; i < len(rs); i++ {
		switch {
		case rs[i] == '"':
			return i, nil
		case rs[i] == '\\' && i+1 < len(rs) && (rs[i+1] == '"' || rs[i+1] == '\\'):
			i++
			out.WriteRune(rs[i])
		default:
			out.WriteRune(rs[i])
		}
	}
	return 0, errors.New("a double quote is not closed")
}
