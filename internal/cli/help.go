package cli

import (
	"flag"
	"fmt"
	"slices"
	"strings"
)

// helpAsked ends a command that was asked what it takes. Its text goes to stdout, and the run is no failure.
type helpAsked struct{ text string }

func (h *helpAsked) Error() string { return h.text }

// asksHelp reports whether an argument asks what the command takes. A line of a batch has nobody to tell.
func (c *call) asksHelp(arg string) bool {
	return !c.inBatch && (arg == "--help" || arg == "-h" || arg == "-help")
}

// helpText says what the command takes, from the flags that it reads, so that it is never behind the program.
func (c *call) helpText() string {
	at := slices.IndexFunc(commands, func(cmd command) bool { return cmd.name == c.name })
	if at < 0 {
		return ""
	}
	var out strings.Builder
	fmt.Fprintf(&out, "%s\n\n%s\n\n", strings.TrimSpace("usage: pmo "+c.name+" "+commands[at].args), commands[at].help)
	if commands[at].detail != "" {
		fmt.Fprintf(&out, "%s\n\n", commands[at].detail)
	}
	c.fs.VisitAll(func(f *flag.Flag) {
		dash := "--"
		if len(f.Name) == 1 {
			dash = "-"
		}
		fmt.Fprintf(&out, "  %-18s %s\n", dash+f.Name+valueOf(f), f.Usage)
	})
	return out.String()
}

// valueOf is what stands after a flag that takes a value.
func valueOf(f *flag.Flag) string {
	if b, ok := f.Value.(interface{ IsBoolFlag() bool }); ok && b.IsBoolFlag() {
		return ""
	}
	return " <value>"
}
