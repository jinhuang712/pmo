package cli

import (
	"fmt"
	"strings"
)

// guide is what the help of a command says besides its usage, its flags and its result keys, so that an agent that
// is unsure at a command confirms it with --help alone.
type guide struct {
	// args says what the words after the command are, and which forms each takes.
	args string
	// prints says what the command prints as text.
	prints string
	// exits says the exit codes of its own, beyond 0, 1 and 2.
	exits string
	// examples run as written on a project, once their placeholders are filled.
	examples []example
	// see names the terms and the commands to read next.
	see []string
}

// example is a command line that help offers, and what it does. stdin is what it reads, for a command that reads it.
type example struct {
	line, does, stdin string
}

// exampleInfo is an example as `pmo help --json` says it.
type exampleInfo struct {
	Command string `json:"command"`
	Does    string `json:"does"`
	Stdin   string `json:"stdin,omitempty"`
}

// write writes the guide after the flags and the result keys: what it prints, its exit codes, the examples and
// what to read next.
func (g guide) write(out *strings.Builder) {
	if g.prints != "" {
		fmt.Fprintf(out, "\nprints: %s\n", g.prints)
	}
	if g.exits != "" {
		fmt.Fprintf(out, "exit codes: %s\n", g.exits)
	}
	if len(g.examples) > 0 {
		out.WriteString("\nexamples:\n")
		for _, ex := range g.examples {
			fmt.Fprintf(out, "  %s\n      %s\n", ex.line, ex.does)
			if ex.stdin != "" {
				fmt.Fprintf(out, "      with stdin: %s\n", strings.ReplaceAll(strings.TrimSuffix(ex.stdin, "\n"), "\n", " / "))
			}
		}
	}
	if len(g.see) > 0 {
		fmt.Fprintf(out, "\nsee: %s\n", strings.Join(g.see, ", "))
	}
}

// info is the guide as `pmo help --json` says it.
func (g guide) info() ([]exampleInfo, []string) {
	examples := make([]exampleInfo, len(g.examples))
	for i, ex := range g.examples {
		examples[i] = exampleInfo{Command: ex.line, Does: ex.does, Stdin: ex.stdin}
	}
	return examples, nonNil(g.see)
}
