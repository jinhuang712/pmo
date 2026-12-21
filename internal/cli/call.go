package cli

import (
	"flag"
	"io"
	"path/filepath"
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
)

// call is one run of one command.
type call struct {
	*app
	name string
	args []string
	fs   *flag.FlagSet
	json bool
	// literalArgs counts the trailing positional words after an explicit --.
	literalArgs int
	// labelVia says that a tree follows several relations, so each line names the one it was reached by.
	labelVia bool
	// numOf gives the number of an item in a tree: in a walk from one start, with the module before it for an item
	// of another module.
	numOf func(engine.Row) string
	// selected holds the keys that --select keeps; selectSet says the flag was given.
	selected  stringList
	selectSet bool
	dir       string
	// inBatch is set for a command that a batch runs: stdin is the batch's, so a body cannot come from it.
	inBatch    bool
	inlineBody *string
	// dry is set by --dry-run: the command makes every check of a real run and writes nothing. preview then
	// collects the files that a real run would write or remove.
	dry     bool
	preview *engine.Preview
	// groupOrder is count or -count when --sort orders the groups of --by by their number of items.
	groupOrder string
	// links is what the last write did to the links of the bodies, for a command whose engine result has no room for it.
	links engine.Links
}

// stringList is a flag that may repeat and may hold several values with commas.
type stringList []string

func (s *stringList) String() string { return strings.Join(*s, ",") }

func (s *stringList) Set(v string) error {
	for part := range strings.SplitSeq(v, ",") {
		if part = strings.TrimSpace(part); part != "" {
			*s = append(*s, part)
		}
	}
	return nil
}

// flags makes the flag set of the command, with the flags every command takes.
func (c *call) flags() {
	c.fs = flag.NewFlagSet(c.name, flag.ContinueOnError)
	c.fs.SetOutput(io.Discard)
	c.fs.BoolVar(&c.json, "json", false, "print the result as JSON")
	c.fs.Bool("quiet", false, "accepted and ignored: nothing turns hints or reminders off")
	c.fs.Bool("q", false, "short for --quiet")
	c.fs.Bool(noIDsFlag, false, "print titles and words, and no ID or number of an item; no plain-language hint comes with it")
	c.fs.Var(&c.selected, "select", "keep only these keys of the JSON result (with --json), and the id of each row of list and tree, at every depth of the children of a tree, these fields and facts of show, or add these keys of a row to each line of list and tree")
	c.fs.StringVar(&c.dir, "C", c.dir, "start the search for project.pmo in this directory")
	if c.takesDryRun() {
		c.fs.BoolVar(&c.dry, "dry-run", false, dryRunScope[c.name]+"make every check of a real run, print what it would print, and write nothing")
	}
}

// dryRunScope names the part of a command that takes --dry-run, for a command that takes it there alone, so that
// help offers the flag where a run takes it.
var dryRunScope = map[string]string{"skills": "with install, "}

// parse reads the arguments with flags and positional words in any order.
func (c *call) parse() ([]string, error) {
	if err := c.helpOnLine(); err != nil {
		return nil, err
	}
	var pos []string
	args := c.args
	for len(args) > 0 {
		a := args[0]
		args = args[1:]
		if a == "--" {
			c.literalArgs = len(args)
			pos = append(pos, args...)
			break
		}
		if !strings.HasPrefix(a, "-") || a == "-" {
			pos = append(pos, a)
			continue
		}
		if err := c.askedHelp(a); err != nil {
			return nil, err
		}
		rest, err := c.setFlag(a, args, pos)
		if err != nil {
			return nil, err
		}
		args = rest
	}
	return pos, c.checkSelect()
}

// flagGone says, of a flag that a command took and no longer takes, what asks it now. No alias stays, so that there
// is one way to ask.
var flagGone = map[[2]string]string{
	{"show", "context"}:    "the context is part of show now: pmo show <id>",
	{"tree", "by"}:         "the checkpoints in the order of their waits are pmo list checkpoint --open --by road_depth --select module, and the tree of a kind is drawn by module already: pmo tree checkpoint",
	{"list", "checkpoint"}: "what a checkpoint delivers, in the order of its work, is pmo list --from <checkpoint> --follow delivers --depth 1, and with the work under it pmo list --from <checkpoint> --follow owns --depth 1 --select owner_via",
	{"list", "subwork"}:    "the work of a checkpoint with the work under what it delivers is pmo list --from <checkpoint> --follow owns --depth 1 --select owner_via",
	{"list", "unplanned"}:  "the open work that no checkpoint owns is pmo list --open --schedulable true --owner :none",
	{"list", "uncovered"}:  "the must-have features with no evidence are pmo list feature --class must-have --away false --evidence :none",
}

// commandGone says, of a command that pmo had and no longer has, the command of general flags that asks it now. No
// alias stays, so that there is one way to ask.
var commandGone = map[string]string{
	"board":  "the items by stage are pmo list --open --by status --sort priority, each stage split by a field is --by status,<field>, and with the closed stages too it is the list without --open",
	"inbox":  "pmo summary counts what needs attention, and its attention line names the commands that list it; the recent changes are pmo list --changed 7d --sort -changed --select changed",
	"matrix": "the open features by class and effort are pmo list feature --open --schedulable true --by class,effort",
	"tags":   "the tags with their counts, the most used first, are pmo list --by tag,kind --count --sort -count, the count of open work with no tag is pmo list --missing tags --count, and pmo check reminds of a tag close to another",
}

type parsedFlag struct {
	arg, name, value string
	hasValue         bool
}

// setFlag sets the flag that arg names and returns the arguments left.
func (c *call) setFlag(arg string, args, pos []string) ([]string, error) {
	name, value, hasValue := strings.Cut(strings.TrimLeft(arg, "-"), "=")
	f := c.fs.Lookup(name)
	if f == nil {
		if gone, ok := flagGone[[2]string{c.name, name}]; ok {
			return nil, usageErr("%s: %s is no longer a flag; %s", c.name, arg, gone)
		}
		return nil, usageErr("%s: unknown flag %s%s", c.name, arg, c.flagAdvice(name, pos))
	}
	var err error
	if value, args, err = c.flagValue(f, parsedFlag{arg, name, value, hasValue}, args); err != nil {
		return nil, err
	}
	if err := c.fs.Set(name, value); err != nil {
		return nil, usageErr("%s: bad value for %s: %v", c.name, arg, err)
	}
	return args, nil
}

func (c *call) flagValue(f *flag.Flag, pf parsedFlag, args []string) (string, []string, error) {
	if bf, ok := f.Value.(interface{ IsBoolFlag() bool }); ok && bf.IsBoolFlag() {
		if !pf.hasValue {
			return "true", args, nil
		}
		return pf.value, args, nil
	}
	if pf.hasValue {
		return pf.value, args, nil
	}
	value, rest, err := c.valueOf(pf.arg, args)
	if err != nil {
		return "", nil, err
	}
	if (pf.name == "body" || pf.name == "append") && c.isOptionArg(value) {
		return "", nil, usageErr("%s: flag %s needs a value (got option %s; use %s=%s for literal text)", c.name, pf.arg, value, pf.arg, value)
	}
	return value, rest, nil
}

// isOptionArg reports whether v looks like an option accepted by this command (excluding "-" for stdin).
func (c *call) isOptionArg(v string) bool {
	if !strings.HasPrefix(v, "-") || v == "-" {
		return false
	}
	if v == "--" {
		return true
	}
	name, _, _ := strings.Cut(strings.TrimLeft(v, "-"), "=")
	return name != "" && c.fs.Lookup(name) != nil
}

// valueOf takes the value of a flag from the arguments that follow it, unless the next one asks for help.
func (c *call) valueOf(arg string, args []string) (string, []string, error) {
	if len(args) == 0 {
		return "", nil, usageErr("%s: flag %s needs a value", c.name, arg)
	}
	if err := c.askedHelp(args[0]); err != nil {
		return "", nil, err
	}
	return args[0], args[1:], nil
}

// need checks the number of positional arguments.
func (c *call) need(pos []string, lo, hi int, what string) error {
	if len(pos) < lo || (hi >= 0 && len(pos) > hi) {
		return usageErr("%s: expected %s", c.name, what)
	}
	return nil
}

// parseNoArgs parses registered flags and enforces that no positional arguments remain.
func (c *call) parseNoArgs() error {
	pos, err := c.parse()
	if err != nil {
		return err
	}
	return c.need(pos, 0, 0, "no arguments")
}

// engine is the engine that works where the command was pointed.
func (c *call) engine() *engine.Engine {
	if c.dry && c.preview == nil {
		c.preview = &engine.Preview{}
	}
	return engine.New(engine.Options{Dir: c.dir, WorkDir: c.env.Dir, Preview: c.preview, Version: Version, Links: &c.links})
}

// readBody reads the text that --body or --append gives: "-" is stdin, "@<file>" is a file, and any other string is
// literal body text.
func (c *call) readBody(flagName, spec string) (string, error) {
	switch {
	case spec == "-" && c.inlineBody != nil:
		if err := engine.TextLimit.CheckSize(int64(len(*c.inlineBody)), "the body"); err != nil {
			return "", err
		}
		return *c.inlineBody, nil
	case spec == "-" && c.inBatch:
		return "", usageErr("--%s - reads stdin, which a batch uses; give inline text, --%s @<file>, or batch --jsonl", flagName, flagName)
	case spec == "-":
		data, err := engine.TextLimit.ReadAll(c.env.Stdin, "the body")
		return string(data), err
	case strings.HasPrefix(spec, "@") && len(spec) > 1:
		p := filepath.Clean(spec[1:])
		if !filepath.IsAbs(p) && c.env.Dir != "" {
			p = filepath.Join(c.env.Dir, p)
		}
		data, err := engine.TextLimit.ReadFile(p, "the body")
		return string(data), err
	default:
		if err := engine.TextLimit.CheckSize(int64(len(spec)), "the body"); err != nil {
			return "", err
		}
		return spec, nil
	}
}

// readBodyFlag reads an inline JSONL body when present, or delegates to readBody.
func (c *call) readBodyFlag(flagName string, tf textFlag) (string, error) {
	if c.inlineBody != nil {
		if tf.set && tf.val != "-" {
			return "", usageErr("--%s and JSON body cannot go together", flagName)
		}
		if err := engine.TextLimit.CheckSize(int64(len(*c.inlineBody)), "the body"); err != nil {
			return "", err
		}
		return *c.inlineBody, nil
	}
	return c.readBody(flagName, tf.val)
}
