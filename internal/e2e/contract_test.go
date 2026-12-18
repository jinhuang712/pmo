package e2e

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The contract that an agent reads is CLI.md and `pmo help`, and the program is what runs. These tests read the commands
// and flags that the program has, from `pmo help --json`, and compare them with both, so that a command or a flag that is
// added, renamed or removed in one place and not in the others fails here.

// globalFlags are the flags that every command takes, or every command that changes the store. CLI.md says them once, in
// its global rules, and not under each command.
var globalFlags = []string{"-C", "--json", "-q", "--quiet", "--select", "--dry-run", "--no-ids"}

// ownFlags lists the flags of the command that are not global.
func ownFlags(c helpCommand) []string {
	var out []string
	for _, f := range c.Flags {
		if !slices.Contains(globalFlags, f.Name) {
			out = append(out, f.Name)
		}
	}
	return out
}

func registeredCommands(t *testing.T) []helpCommand {
	t.Helper()
	cmds := helpJSON(t, newProject(t), "help", "--json").Commands
	if len(cmds) == 0 {
		t.Fatal("pmo help --json lists no command")
	}
	return cmds
}

// cliSection is what CLI.md says under the heading of one command, which may name two commands.
type cliSection struct {
	heading string
	// commands maps each name in the heading to the arguments the heading gives it.
	commands map[string]string
	text     string
}

var headingCommand = regexp.MustCompile("`pmo ([a-z][a-z-]*)([^`]*)`")

// cliCommandSections splits the part of CLI.md that holds the commands into one section for each `###` heading.
func cliCommandSections(t *testing.T) (global string, sections []cliSection) {
	t.Helper()
	skipIfPacked(t, "compares CLI.md with command help, independent of the store format")
	data, err := os.ReadFile(filepath.Join(moduleRootOrFail(t), "CLI.md"))
	if err != nil {
		t.Fatal(err)
	}
	doc := string(data)
	_, afterRules, ok := strings.Cut(doc, "## Global rules")
	global, _, ok2 := strings.Cut(afterRules, "## Exit codes")
	_, body, ok3 := strings.Cut(doc, "\n## Commands")
	body, _, ok4 := strings.Cut(body, "\n## The preset")
	if !ok || !ok2 || !ok3 || !ok4 {
		t.Fatal("CLI.md lost one of the sections Global rules, Exit codes, Commands or The preset")
	}
	for _, part := range strings.Split(body, "\n### ")[1:] {
		heading, text, _ := strings.Cut(part, "\n")
		// The heading may hold a flag, such as `pmo merge <from> --into <to>`.
		s := cliSection{heading: heading, commands: map[string]string{}, text: heading + "\n" + text}
		for _, m := range headingCommand.FindAllStringSubmatch(heading, -1) {
			s.commands[m[1]] = strings.TrimSpace(m[2])
		}
		sections = append(sections, s)
	}
	return global, sections
}

func moduleRootOrFail(t *testing.T) string {
	t.Helper()
	root, err := moduleRoot()
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// Every registered command has a heading in CLI.md with the arguments it takes, and every heading is a registered command.
func TestEveryCommandIsInCLIDocAndEveryHeadingIsACommand(t *testing.T) {
	t.Parallel()
	_, sections := cliCommandSections(t)
	documented := map[string]string{}
	for _, s := range sections {
		if len(s.commands) == 0 {
			t.Errorf("CLI.md heading %q names no command", s.heading)
		}
		maps.Copy(documented, s.commands)
	}
	registered := map[string]bool{}
	for _, c := range registeredCommands(t) {
		registered[c.Name] = true
		args, ok := documented[c.Name]
		switch {
		case !ok:
			t.Errorf("command %q is registered and CLI.md has no heading for it", c.Name)
		case args != c.Args:
			t.Errorf("command %q takes %q and the heading of CLI.md says %q", c.Name, c.Args, args)
		}
	}
	for name := range documented {
		// help answers before the commands are looked up, so it is in no list; it is a command all the same.
		if !registered[name] && name != "help" {
			t.Errorf("CLI.md has a heading for %q and no such command is registered", name)
		}
	}
}

// Every flag that a command registers is in its section of CLI.md, and the global flags are in the global rules. That
// `pmo help <command>` lists the flags is tested with the help itself, which reads the same flags.
func TestEveryFlagIsInCLIDoc(t *testing.T) {
	t.Parallel()
	global, sections := cliCommandSections(t)
	for _, f := range globalFlags {
		if !hasFlag(global, f) {
			t.Errorf("CLI.md does not say the global flag %s in its global rules", f)
		}
	}
	byName := map[string]string{}
	for _, s := range sections {
		for name := range s.commands {
			byName[name] = s.text
		}
	}
	for _, c := range registeredCommands(t) {
		for _, f := range ownFlags(c) {
			if !hasFlag(byName[c.Name], f) {
				t.Errorf("flag %s of %q is not in its section of CLI.md", f, c.Name)
			}
		}
	}
}

// hasFlag reports whether the text names the flag as a word, and not as the start of a longer flag.
func hasFlag(text, flag string) bool {
	return regexp.MustCompile(`(^|[^\w-])` + regexp.QuoteMeta(flag) + `($|[^\w-])`).MatchString(text)
}

var (
	flagWord = regexp.MustCompile(`(^|[^\w-])(--[a-z][a-z0-9-]*)`)
	flagRow  = regexp.MustCompile("(?m)^\\| `(--?[a-zA-Z][\\w-]*)")
)

// CLI.md names no flag that does not exist: a flag in the table of a command is a flag of that command, and any other
// flag that it names is a flag of some command.
func TestCLIDocNamesNoFlagThatDoesNotExist(t *testing.T) {
	t.Parallel()
	global, sections := cliCommandSections(t)
	known := map[string][]string{}
	var every []string
	for _, c := range registeredCommands(t) {
		known[c.Name] = ownFlags(c)
		every = append(every, known[c.Name]...)
	}
	every = append(every, globalFlags...)
	// help is no flag that a command registers: --help is how every command is asked what it takes. --version stands
	// for the command version, as other tools spell it.
	every = append(every, "--help", "--version")
	for _, s := range sections {
		var own []string
		for name := range s.commands {
			own = append(own, known[name]...)
		}
		for _, m := range flagRow.FindAllStringSubmatch(s.text, -1) {
			if !slices.Contains(own, m[1]) && !slices.Contains(globalFlags, m[1]) {
				t.Errorf("the table in CLI.md under %q lists %s, which is no flag of it", s.heading, m[1])
			}
		}
		checkFlagWords(t, s.heading, s.text, every)
	}
	checkFlagWords(t, "the global rules", global, every)
}

func checkFlagWords(t *testing.T, where, text string, every []string) {
	t.Helper()
	for _, m := range flagWord.FindAllStringSubmatch(text, -1) {
		if !slices.Contains(every, m[2]) {
			t.Errorf("CLI.md names %s under %q, and no command has that flag", m[2], where)
		}
	}
}
