// Package cli is the pmo command: the arguments, the output lines and the exit codes of CLI.md.
package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/jinhuang712/pmo/internal/preset"
)

// Version is the version of pmo. The build may set it.
var Version = "0.1.0"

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
	p   *preset.Preset
}

type command struct {
	name string
	args string
	help string
	run  func(c *call) error
}

var commands []command

func init() {
	commands = []command{
		{"init", "", "create project.pmo and wire git to merge it", (*call).init},
		{"add", "<kind> <title>", "add an item", (*call).add},
		{"set", "<id> <field>=<value>...", "change fields or the body of an item", (*call).set},
		{"edit", "<id> --old <text> --new <text>", "replace one piece of a body", (*call).edit},
		{"import", "<file>", "make a doc item of a Markdown file", (*call).importDoc},
		{"rename", "<id> <new-id>", "give an item a new ID", (*call).rename},
		{"move", "<id>", "change where an item sits", (*call).move},
		{"link", "<id> <type> <id>", "add a relation", (*call).link},
		{"unlink", "<id> <type> <id>", "remove a relation", (*call).unlink},
		{"rm", "<id>", "remove an item", (*call).rm},
		{"show", "<id>", "print an item in full", (*call).show},
		{"list", "", "print one line for each item", (*call).list},
		{"tree", "[<kind>]", "print the items as an outline", (*call).tree},
		{"render", "", "write FEATURES.md and ROADMAP.md", (*call).render},
		{"check", "", "list the problems in the store", (*call).check},
		{"merge-file", "<base> <ours> <theirs>", "the git merge driver", (*call).mergeFile},
		{"merge-doc", "<base> <ours> <theirs> <path>", "the git merge driver for docs", (*call).mergeDoc},
		{"version", "", "print the versions", (*call).version},
	}
}

// Run runs pmo with the arguments after the program name and returns the exit code.
func Run(args []string, env Env) int {
	a := &app{env: env, p: preset.V1}
	err := a.dispatch(args)
	var ee *exitError
	switch {
	case err == nil:
		return ExitOK
	case errors.As(err, &ee):
		if !ee.quiet {
			fmt.Fprintf(env.Stderr, "pmo: %s\n", ee.msg)
		}
		return ee.code
	}
	fmt.Fprintf(env.Stderr, "pmo: %v\n", err)
	return ExitFail
}

func (a *app) dispatch(args []string) error {
	name, rest := splitCommand(args)
	switch name {
	case "":
		a.usage(a.env.Stderr)
		return &exitError{code: ExitUsage, quiet: true}
	case "help", "-h", "--help":
		a.usage(a.env.Stdout)
		return nil
	}
	for _, cmd := range commands {
		if cmd.name == name {
			return cmd.run(&call{app: a, name: name, args: rest})
		}
	}
	return usageErr("unknown command %q; run `pmo help`", name)
}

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
	fmt.Fprintln(w, "usage: pmo [-C <dir>] [--json] <command> [arguments]")
	fmt.Fprintln(w)
	for _, c := range commands {
		fmt.Fprintf(w, "  %-11s %-26s %s\n", c.name, c.args, c.help)
	}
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

func (a *app) workDir() string {
	if a.env.Dir != "" {
		return a.env.Dir
	}
	wd, err := os.Getwd()
	if err != nil {
		return "."
	}
	return wd
}
