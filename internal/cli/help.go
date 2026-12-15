package cli

import (
	"errors"
	"flag"
	"fmt"
	"slices"
	"strings"
)

// helpAsked ends a command that was asked what it takes. Its text goes to stdout, and the run is no failure.
// It keeps the call, whose flag set holds the flags that the command reads.
type helpAsked struct {
	text string
	c    *call
}

func (h *helpAsked) Error() string { return h.text }

// askedHelp answers an argument that asks what the command takes: with the help of the command, or, in a line of a
// batch, which has nobody to tell, with a refusal that says where help is given. It gives nil for any other argument.
func (c *call) askedHelp(arg string) error {
	switch {
	case !isHelpArg(arg):
		return nil
	case c.inBatch:
		return c.helpInBatch(arg)
	}
	return &helpAsked{c.helpText(), c}
}

// helpOnLine answers a line that asks for help anywhere before --, before any word of it is read, so that no word
// takes it as its value, as a field of set would, and nothing is changed.
func (c *call) helpOnLine() error {
	for _, a := range c.args {
		if a == "--" {
			break
		}
		if err := c.askedHelp(a); err != nil {
			return err
		}
	}
	return nil
}

// isHelpArg reports whether an argument asks for help.
func isHelpArg(arg string) bool { return arg == "--help" || arg == "-h" || arg == "-help" }

// helpInBatch refuses a line of a batch that asks for help, and says where help is given.
func (c *call) helpInBatch(arg string) error {
	return usageErr("%s: %s: a line of a batch asks for no help; run `pmo %s --help`", c.name, arg, c.name)
}

// lookup finds a command by its name.
func lookup(name string) (command, bool) {
	at := slices.IndexFunc(commands, func(cmd command) bool { return cmd.name == name })
	if at < 0 {
		return command{}, false
	}
	return commands[at], true
}

// helpText says what the command takes, from the flags that it reads, so that it is never behind the program.
func (c *call) helpText() string {
	cmd, ok := lookup(c.name)
	if !ok {
		var out strings.Builder
		if c.name == "help" {
			out.WriteString(helpOfHelp)
			c.visitOffered(func(f *flag.Flag) { fmt.Fprintf(&out, "  %-18s %s\n", "--"+f.Name+valueOf(f), f.Usage) })
			return out.String()
		}
		c.usage(&out)
		return out.String()
	}
	var out strings.Builder
	fmt.Fprintf(&out, "%s\n\n%s\nrisk: %s\n\n", strings.TrimSpace("usage: pmo "+c.name+" "+cmd.args), cmd.help, cmd.risk)
	if cmd.guide.args != "" {
		fmt.Fprintf(&out, "arguments: %s\n\n", cmd.guide.args)
	}
	if cmd.detail != "" {
		fmt.Fprintf(&out, "%s\n\n", cmd.detail)
	}
	c.visitOffered(func(f *flag.Flag) {
		dash := "--"
		if len(f.Name) == 1 {
			dash = "-"
		}
		fmt.Fprintf(&out, "  %-18s %s\n", dash+f.Name+valueOf(f), f.Usage)
	})
	if len(cmd.keys) > 0 {
		fmt.Fprintf(&out, "result keys, of all its shapes: %s\n", strings.Join(cmd.keys, ", "))
	}
	cmd.guide.write(&out)
	return out.String()
}

// visitOffered visits the flags that help offers for the command: those it registers, less --no-ids where a run
// refuses it. The flag stays registered there, so that a run that is given it says why it is refused.
func (c *call) visitOffered(fn func(*flag.Flag)) {
	c.fs.VisitAll(func(f *flag.Flag) {
		if f.Name == noIDsFlag && !takesNoIDs(c.name) {
			return
		}
		fn(f)
	})
}

// takesValue reports whether a flag is followed by a value.
func takesValue(f *flag.Flag) bool {
	b, ok := f.Value.(interface{ IsBoolFlag() bool })
	return !ok || !b.IsBoolFlag()
}

// valueOf is what stands after a flag that takes a value.
func valueOf(f *flag.Flag) string {
	if takesValue(f) {
		return " <value>"
	}
	return ""
}

// flagInfo is a flag of a command as `pmo help --json` says it.
type flagInfo struct {
	Name  string `json:"name"`
	Value bool   `json:"value"`
	Usage string `json:"usage"`
}

// commandInfo is a command as `pmo help --json` says it.
type commandInfo struct {
	Name   string     `json:"name"`
	Args   string     `json:"args"`
	Help   string     `json:"help"`
	Detail string     `json:"detail,omitempty"`
	Group  string     `json:"group"`
	Risk   string     `json:"risk"`
	Flags  []flagInfo `json:"flags"`
	// Keys are the top-level keys that the JSON result can have, which --select accepts. A command whose result is no
	// object, nor an array of objects, has none.
	Keys []string `json:"keys"`
	// Arguments says what the words after the command are, Prints what it prints as text, and Exits its exit codes
	// beyond 0, 1 and 2.
	Arguments string `json:"arguments,omitempty"`
	Prints    string `json:"prints,omitempty"`
	Exits     string `json:"exits,omitempty"`
	// Examples run as written on a project once their placeholders are filled, and See names what to read next.
	Examples []exampleInfo `json:"examples"`
	See      []string      `json:"see"`
}

// describe asks the command what it takes, as a person does with --help, and so reads the flags that it really has.
func (a *app) describe(cmd command) (commandInfo, string, error) {
	err := cmd.run(&call{app: a, name: cmd.name, args: []string{"--help"}})
	asked, ok := errors.AsType[*helpAsked](err)
	if !ok {
		return commandInfo{}, "", fmt.Errorf("help %s: the command did not say what it takes: %w", cmd.name, err)
	}
	info := commandInfo{
		Name: cmd.name, Args: cmd.args, Help: cmd.help, Detail: cmd.detail,
		Group: cmd.group.key, Risk: string(cmd.risk), Flags: []flagInfo{}, Keys: nonNil(cmd.keys),
		Arguments: cmd.guide.args, Prints: cmd.guide.prints, Exits: cmd.guide.exits,
	}
	info.Examples, info.See = cmd.guide.info()
	asked.c.visitOffered(func(f *flag.Flag) {
		dash := "--"
		if len(f.Name) == 1 {
			dash = "-"
		}
		info.Flags = append(info.Flags, flagInfo{Name: dash + f.Name, Value: takesValue(f), Usage: f.Usage})
	})
	return info, asked.text, nil
}

// helpOfHelp is what `pmo help --help` says.
const helpOfHelp = `usage: pmo help [<command> | <term>]
       pmo help terms [<term>...]

say what pmo takes: the commands, one command, or the words of a project
risk: read

  pmo help                  the commands by group; with --json every command, the preset and the terms
  pmo help <command>        what a command takes, as pmo <command> --help says it
  pmo help <term>           what a word of the project means, as pmo <term> --help says it
  pmo help terms            the words of a project, by group
  pmo help terms <term>...  each term in full: what it means, what it is not, how pmo knows it, where it is stored

`

// help answers `pmo help [<command>] [--json]`. It needs no store.
func (a *app) help(args []string) error {
	if a.json && a.refs.Hides() {
		return noIDsWithJSON()
	}
	c := &call{app: a, name: "help", args: args}
	c.flags()
	pos, err := c.parse()
	if err != nil {
		return err
	}
	if len(pos) > 0 && pos[0] == "terms" {
		return c.helpTerms(pos[1:])
	}
	if err := c.need(pos, 0, 1, "[<command>], or terms [<term>...]"); err != nil {
		return err
	}
	if len(pos) == 0 {
		return c.helpOverview()
	}
	cmd, ok := lookup(pos[0])
	if !ok {
		return c.helpWord(pos[0])
	}
	info, text, err := a.describe(cmd)
	if err != nil {
		return err
	}
	if c.json {
		return c.printJSON(info)
	}
	a.printf("%s", text)
	return nil
}

// helpOverview answers `pmo help`: the commands by group, or with --json every command, the preset and the terms.
func (c *call) helpOverview() error {
	if !c.json {
		c.usage(c.env.Stdout)
		return nil
	}
	all, err := c.helpAll()
	if err != nil {
		return err
	}
	return c.printJSON(all)
}

// helpWord answers `pmo help <word>` for a word that names no command: the term of that name, or a usage error.
func (c *call) helpWord(word string) error {
	_, _, ok := c.p.TermOf(word)
	gone, wasCommand := commandGone[word]
	switch {
	case !ok && wasCommand:
		return usageErr("%s is no longer a command; %s", word, gone)
	case !ok:
		return usageErr("unknown command %q; run `pmo help`, or `pmo help terms` for the words of a project", word)
	case c.json:
		found, err := c.findTerms([]string{word})
		if err != nil {
			return err
		}
		return c.printJSON(found[0])
	}
	return c.helpTerms([]string{word})
}

// helpAll is every command and the preset, for an agent that reads them instead of CLI.md.
func (a *app) helpAll() (any, error) {
	list := make([]commandInfo, 0, len(commands))
	for _, cmd := range commands {
		info, _, err := a.describe(cmd)
		if err != nil {
			return nil, err
		}
		list = append(list, info)
	}
	return struct {
		Commands []commandInfo `json:"commands"`
		Preset   presetInfo    `json:"preset"`
		Terms    []termInfo    `json:"terms"`
	}{list, describePreset(a.p), a.termInfos()}, nil
}

// printAsked prints the help that a command was asked for: its text, or with --json what `pmo help <command> --json`
// prints, so that the two forms agree.
func (a *app) printAsked(asked *helpAsked) int {
	cmd, ok := lookup(asked.c.name)
	if !a.json || !ok {
		a.printf("%s", asked.text)
		return ExitOK
	}
	info, _, err := a.describe(cmd)
	if err == nil {
		err = asked.c.printJSON(info)
	}
	if err != nil {
		return printJSONFailure(a.env.Stderr, err)
	}
	return ExitOK
}
