package cli

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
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
	body *string
	plan planner
}

// batch runs the commands on stdin in one locked step: the store is read once and written once, and the
// docs are written once. When a command fails, nothing is written.
func (c *call) batch() error {
	var jsonl bool
	c.flags()
	c.fs.BoolVar(&jsonl, "jsonl", false, "read one JSON object per line instead of shell-quoted command lines")
	pos, err := c.parse()
	if err != nil {
		return err
	}
	if err := c.need(pos, 0, 0, "no arguments"); err != nil {
		return err
	}
	reader := c.readBatch
	if jsonl {
		reader = c.readBatchJSONL
	}
	lines, err := reader()
	if err != nil {
		return err
	}
	steps, err := c.planLines(lines)
	if err != nil {
		return c.failAt(lines, steps, err)
	}
	applied, err := c.engine().Batch(changesOf(steps))
	c.sayApplied(applied)
	if err != nil {
		return atStep(lines, err)
	}
	if err := c.printBatchOutputs(steps, applied.Results, applied.BrokenLinks); err != nil {
		return err
	}
	c.emitBatchHints(steps, applied)
	c.sayDryRun()
	return nil
}

func (c *call) printBatchOutputs(steps []*step, results []any, broken []engine.BrokenLink) error {
	outputs := make([]string, len(steps))
	var err error
	for i, r := range results {
		if outputs[i], _, err = steps[i].show(r); err != nil {
			return err
		}
	}
	for _, line := range brokenLines(broken) { // after the lines of the steps, since the run broke them as a whole
		outputs = append(outputs, line+"\n")
	}
	if c.json {
		return c.printJSON(nonNil(trimLines(outputs)))
	}
	for _, o := range outputs {
		c.markText(o)
		c.printf("%s", o)
	}
	return nil
}

// planLines reads the arguments of every line. It stops at the first line that it cannot read, and gives the
// steps of the lines before it.
func (c *call) planLines(lines []batchLine) ([]*step, error) {
	steps := make([]*step, 0, len(lines))
	for _, ln := range lines {
		if ln.body != nil && ln.name != "add" && ln.name != "set" {
			return steps, usageErr("%s does not take a JSON body field; only add and set take body", ln.name)
		}
		sub := &call{app: c.app, name: ln.name, args: ln.args, dir: c.dir, inBatch: true, inlineBody: ln.body}
		st, err := ln.plan(sub)
		if err != nil {
			return steps, err
		}
		steps = append(steps, st)
	}
	return steps, nil
}

// failAt ends a batch with a line whose arguments could not be read. The lines before it come first: when one
// of them fails, that failure is the one to name.
func (c *call) failAt(lines []batchLine, steps []*step, err error) error {
	applied, tryErr := c.engine().Try(changesOf(steps))
	c.sayApplied(applied)
	if tryErr != nil {
		return atStep(lines, tryErr)
	}
	return atLine(lines[len(steps)].no, err)
}

func changesOf(steps []*step) []engine.Change {
	out := make([]engine.Change, len(steps))
	for i, st := range steps {
		out[i] = st.change
	}
	return out
}

// atStep names the line of a change that failed.
func atStep(lines []batchLine, err error) error {
	if se, ok := errors.AsType[*engine.StepError](err); ok {
		return atLine(lines[se.Index].no, se.Err)
	}
	return err
}

func trimLines(in []string) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		out = append(out, strings.TrimSuffix(s, "\n"))
	}
	return out
}

type jsonBatchCmd struct {
	Cmd  string   `json:"cmd"`
	Args []string `json:"args"`
	Body *string  `json:"body"`
}

func (c *call) readBatchJSONL() ([]batchLine, error) {
	var lines []batchLine
	sc := bufio.NewScanner(engine.BatchLimit.Capped(c.env.Stdin, "the commands on stdin"))
	sc.Buffer(make([]byte, 0, scanStart), scanMax)
	for no := 1; sc.Scan(); no++ {
		ln, skip, err := parseBatchJSONLine(no, sc.Text())
		if err != nil {
			return nil, err
		}
		if !skip {
			lines = append(lines, ln)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, engine.BatchLimit.Settle(err, "the commands on stdin", bufio.ErrTooLong)
	}
	return lines, nil
}

const batchCommands = "add, set, edit, move, order, plan, link, unlink, merge, tag, untag, attach, detach, rename and rm"

func parseBatchJSONLine(no int, raw string) (batchLine, bool, error) {
	text := strings.TrimSpace(raw)
	if text == "" {
		return batchLine{}, true, nil
	}
	var entry jsonBatchCmd
	dec := json.NewDecoder(strings.NewReader(text))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&entry); err != nil {
		return batchLine{}, false, atLine(no, usageErr("%v", err))
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return batchLine{}, false, atLine(no, usageErr("trailing data after JSON object"))
	}
	plan, ok := batchPlan(entry.Cmd)
	if !ok {
		return batchLine{}, false, atLine(no, usageErr("%q is not a command a batch runs; it runs %s", entry.Cmd, batchCommands))
	}
	return batchLine{no: no, name: entry.Cmd, args: entry.Args, body: entry.Body, plan: plan}, false, nil
}

// a command a batch does not run, is a usage error.
func (c *call) readBatch() ([]batchLine, error) {
	var lines []batchLine
	sc := bufio.NewScanner(engine.BatchLimit.Capped(c.env.Stdin, "the commands on stdin"))
	sc.Buffer(make([]byte, 0, scanStart), scanMax)
	for no := 1; sc.Scan(); no++ {
		text := strings.TrimSpace(sc.Text())
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		words, err := shellSplit(text)
		if err != nil {
			return nil, atLine(no, usageErr("%v", err))
		}
		plan, ok := batchPlan(words[0])
		if !ok {
			return nil, atLine(no, usageErr("%q is not a command a batch runs; it runs %s", words[0], batchCommands))
		}
		lines = append(lines, batchLine{no: no, name: words[0], args: words[1:], plan: plan})
	}
	if err := sc.Err(); err != nil {
		return nil, engine.BatchLimit.Settle(err, "the commands on stdin", bufio.ErrTooLong)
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

// atLine says which line of the batch failed, and keeps the exit code and the kind of the failure.
func atLine(no int, err error) error {
	return &lineError{no: no, err: err}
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
