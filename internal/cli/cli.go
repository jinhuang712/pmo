// Package cli is the pmo command: the arguments, the output lines and the exit codes of CLI.md.
package cli

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
)

// Version is the version of pmo. The build may set it.
var Version = "0.1.6"

// Exit codes.
const (
	ExitOK     = 0
	ExitFail   = 1
	ExitUsage  = 2
	ExitReport = 4
)

// Env is what a run of the command talks to.
type Env struct {
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
	// Dir is where the search for project.pmo starts when -C is not given.
	Dir string
}

// exitError ends a command with a code. A quiet one has printed its own report.
type exitError struct {
	code  int
	msg   string
	quiet bool
}

func (e *exitError) Error() string { return e.msg }

func fail(format string, args ...any) error {
	return &exitError{code: ExitFail, msg: fmt.Sprintf(format, args...)}
}

func usageErr(format string, args ...any) error {
	return &exitError{code: ExitUsage, msg: fmt.Sprintf(format, args...)}
}

// reported is the end of a command that found something and said so on stdout.
func reported() error { return &exitError{code: ExitReport, quiet: true} }

// app is what every command shares.
type app struct {
	env Env
	p   *engine.Preset
	// json is set when --json is among the arguments, so that a failure is said as JSON too.
	json bool
}

type command struct {
	name   string
	args   string
	help   string
	detail string
	run    func(c *call) error
	// plan is set for a command that changes the store with one step, which batch may run.
	plan planner
}

func (c command) withDetail(d string) command {
	c.detail = d
	return c
}

var commands []command

func init() {
	commands = append(commands, mutationCommands()...)
	commands = append(commands, queryCommands()...)
	commands = append(commands, adminCommands()...)
}

func mutationCommands() []command {
	return []command{
		plain("init", "", "create project.pmo and wire git to merge it", (*call).init),
		changing("add", "<kind> <title>", "add an item", planAdd),
		changing("set", "<id> <field>=<value>...", "change fields or the body of an item", planSet).withDetail(
			"Fields: title, summary, status, proof, note, priority, class, effort, target, value, result, path, scope, on, kind.\n" +
				"List fields take comma-separated values (scope=a,b  on=feature,checkpoint).\n" +
				"An empty value clears an optional field (note=  scope=  on=).",
		),
		changing("edit", "<id> --old <text> --new <text>", "replace one piece of a body", planEdit),
		plain("import", "<file>", "make a doc item of a Markdown file", (*call).importDoc),
		changing("rename", "<id> <new-id>", "give an item a new ID", planRename),
		changing("move", "<id>", "change where an item sits", planMove),
		changing("order", "<id> <id>...", "put siblings in the given order", planOrder),
		changing("plan", "<id>...", "put work in a checkpoint, at its place in the order", planWork),
		changing("link", "<id> <type> <id>", "add a relation with an optional result, trigger or step", planLink).withDetail(
			"Forms: pmo link " + linkArgs + "\n" +
				"Use result= on must-pass, trigger= on leads-to, or step= on covers and delivers in format 2. An empty value clears it."),
		changing("unlink", "<id> <type> <id>", "remove a relation", planUnlink),
		changing("merge", "<from> --into <to>", "merge one item into another", planMerge),
		changing("tag", "<id> <tag>...", "add, rename, or merge tags", planTag).withDetail(
			"Forms: pmo tag <id> <tag>...  |  pmo tag --rename <old> <new>  |  pmo tag --into <new> <old>...\n" +
				"Flags may appear before or after positional arguments.",
		),
		changing("untag", "<id> <tag>...", "remove tags from an item", planUntag).withDetail(
			"Forms: pmo untag <id> <tag>...  |  pmo untag <id> --all  |  pmo untag --everywhere <tag>...\n" +
				"Flags may appear before or after positional arguments.",
		),
		changing("attach", "<id> <file>...", "hang pictures or other files on an item", planAttach),
		changing("detach", "<id> <file>...", "take files off an item", planDetach),
		changing("rm", "<id>", "remove an item", planRm),
		plain("batch", "", "run the commands on stdin in one step", (*call).batch),
	}
}

func queryCommands() []command {
	return []command{
		plain("show", "<id>...", "print items in full", (*call).show),
		plain("list", "", "print one line for each item", (*call).list),
		plain("tree", "[<kind>]", "print the items as an outline", (*call).tree),
		plain("find", "<text>", "search titles, summaries and bodies", (*call).find),
		plain("board", "[<kind>...]", "print the items by stage", (*call).board),
		plain("summary", "", "print where the project stands", (*call).summary),
		plain("inbox", "", "list items needing attention or carrying notes", (*call).inbox),
		plain("matrix", "", "print the open features by class and effort", (*call).matrix),
		plain("tags", "", "list tags with counts and drift/overlap audit", (*call).tags),
	}
}

func adminCommands() []command {
	return []command{
		plain("dashboard", "", "write one page that shows the project", (*call).dashboard),
		plain("render", "", "write every doc of the project", (*call).render),
		plain("docs", "", "list the docs, and choose which docs of the plan are written", (*call).docs),
		plain("uiux", "", "show or change design bases and the prototype directory", (*call).uiux),
		plain("check", "", "list the problems in the store, and remind", (*call).check),
		plain("conflicts", "", "list what both sides changed in an unmerged store", (*call).conflicts),
		plain("upgrade", "", "change the store to the newest format, packed", (*call).upgrade),
		plain("text", "[<file>]", "print the store, or a store file, in text form", (*call).text),
		plain("replace", "<file>", "put the content of a store file in place of the store's", (*call).replace),
		plain("merge-file", "<base> <ours> <theirs>", "the git merge driver", (*call).mergeFile),
		plain("merge-doc", "<base> <ours> <theirs> <path>", "the git merge driver for docs", (*call).mergeDoc),
		plain("merge-attrs", "<base> <ours> <theirs>", "the git merge driver for .gitattributes", (*call).mergeAttrs),
		plain("version", "", "print the versions", (*call).version),
	}
}

// plain is a command that is not a step of a batch.
func plain(name, args, help string, run func(c *call) error) command {
	return command{name: name, args: args, help: help, run: run}
}

// changing is a command that makes one step on the store, which batch may run.
func changing(name, args, help string, plan planner) command {
	return command{name: name, args: args, help: help, run: planned(plan), plan: plan}
}

// stdoutBuffer is the size of the buffer in front of stdout, so that a list of thousands of lines is not thousands of writes.
const stdoutBuffer = 64 * 1024

// Run runs pmo with the arguments after the program name and returns the exit code.
func Run(args []string, env Env) int {
	out := bufio.NewWriterSize(env.Stdout, stdoutBuffer)
	env.Stdout = out
	defer func() { _ = out.Flush() }()
	a := &app{env: env, p: engine.New(engine.Options{}).Preset(), json: wantsJSON(args)}
	err := a.dispatch(args)
	var ee *exitError
	var asked *helpAsked
	switch {
	case err == nil:
		return ExitOK
	case errors.As(err, &asked):
		a.printf("%s", asked.text)
		return ExitOK
	case errors.As(err, &ee) && ee.quiet:
		return ee.code
	}
	if a.json {
		return printJSONFailure(env.Stderr, err)
	}
	return printTextFailure(env.Stderr, err)
}

// exitOf is the exit code of an error and the message that says it. A change that the rules of the preset refuse
// says each broken rule on a line of its own.
func exitOf(err error) (int, string) {
	if le, ok := errors.AsType[*lineError](err); ok {
		code, msg := exitOf(le.err)
		return code, fmt.Sprintf("line %d: %s", le.no, msg)
	}
	if ee, ok := errors.AsType[*exitError](err); ok {
		return ee.code, ee.msg
	}
	code := ExitFail
	if ee, ok := errors.AsType[*engine.Error](err); ok && ee.Usage {
		code = ExitUsage
	}
	if r, ok := errors.AsType[*engine.Refusal](err); ok {
		lines := make([]string, len(r.Broken))
		for i, p := range r.Broken {
			lines[i] = "refused: " + p.ID + ": " + p.Message
		}
		return code, strings.Join(lines, "\npmo: ")
	}
	return code, err.Error()
}

// noCommand ends a run that names no command: the usage goes to stderr, or with --json it is an error as JSON.
func (a *app) noCommand() error {
	if a.json {
		return usageErr("no command given; run `pmo help`")
	}
	a.usage(a.env.Stderr)
	return &exitError{code: ExitUsage, quiet: true}
}

func (a *app) dispatch(args []string) error {
	name, rest := splitCommand(args)
	switch name {
	case "":
		return a.noCommand()
	case "help", "-h", "--help":
		if len(rest) == 0 {
			a.usage(a.env.Stdout)
			return nil
		}
		name, rest = rest[0], []string{"--help"}
	}
	for _, cmd := range commands {
		if cmd.name == name {
			c := &call{app: a, name: name, args: rest}
			err := cmd.run(c)
			if err == nil && keepsPage(name) {
				c.engine().KeepPage()
			}
			return err
		}
	}
	return usageErr("unknown command %q; run `pmo help`", name)
}

// keepsPage reports whether a command looks after the page. Git calls the merge drivers while the store is half merged.
func keepsPage(name string) bool { return !strings.HasPrefix(name, "merge-") }

// splitCommand finds the command name. The global flags may stand before it; they move behind it.
func splitCommand(args []string) (string, []string) {
	var lead []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "-") || a == "-h" || a == "--help" {
			return a, append(lead, args[i+1:]...)
		}
		lead = append(lead, a)
		if (a == "-C" || a == "--C") && i+1 < len(args) {
			i++
			lead = append(lead, args[i])
		}
	}
	return "", nil
}

func (a *app) usage(w io.Writer) {
	fmt.Fprintln(w, "usage: pmo [-C <dir>] [--json] [--quiet] <command> [arguments]")
	fmt.Fprintln(w)
	for _, c := range commands {
		fmt.Fprintf(w, "  %-11s %-26s %s\n", c.name, c.args, c.help)
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "`pmo help <command>` lists the flags of a command")
}

// printJSON writes one JSON value.
func (a *app) printJSON(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(a.env.Stdout, "%s\n", b)
	return err
}

func (a *app) printf(format string, args ...any) {
	fmt.Fprintf(a.env.Stdout, format, args...)
}
