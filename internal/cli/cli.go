// Package cli is the pmo command: the arguments, the output lines and the exit codes of CLI.md.
package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
)

// Version is the version of the last release of pmo. The release build sets it, and shownVersion adds the commit of any other build.
var Version = "0.1.17"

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

// exitError ends a command with a code. A quiet one has printed its own report on stderr, and one with a message
// still says it on stdout as a failure does.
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
	// refs counts the IDs and numbers of items that the output shows, and hides them under --no-ids.
	refs *engine.Refs
	// hints are the hints of the command, said on stderr when it ends, which sets flushed.
	hints   []string
	flushed bool
	// titles are the titles of the items by ID, read once when --no-ids puts a title in place of a reference.
	titles map[string]string
}

// group is the heading of the list of commands that a command stands under.
type group struct{ key, heading string }

// The groups of `pmo help`, in the order that it lists them. A command is made with its group and its risk, so none can be left out.
var (
	groupChange = group{"change", "change the store:"}
	groupRead   = group{"read", "read:"}
	groupPages  = group{"pages", "write pages and docs:"}
	groupStore  = group{"store", "look after the store:"}
	groups      = []group{groupChange, groupRead, groupPages, groupStore}
)

// risk says how far a command can reach, for a person or a harness that decides what to allow.
type risk string

// The risk levels. A command whose flags decide has the highest level that it can reach.
const (
	// riskRead writes nothing.
	riskRead risk = "read"
	// riskWrite changes the store or writes files, and git can undo it.
	riskWrite risk = "write"
	// riskDestructive removes items, or puts a whole store in place of another.
	riskDestructive risk = "destructive"
	// riskGit is a command that git calls.
	riskGit risk = "git"
)

// tier is where a command stands in the list of `pmo help`, and how far it reaches.
type tier struct {
	group group
	risk  risk
}

// The tiers that commands have. A command is made with one, so none is left without a group or a risk.
var (
	changeWrite   = tier{groupChange, riskWrite}
	changeDestroy = tier{groupChange, riskDestructive}
	readOnly      = tier{groupRead, riskRead}
	pagesWrite    = tier{groupPages, riskWrite}
	storeWrite    = tier{groupStore, riskWrite}
	storeRead     = tier{groupStore, riskRead}
	storeDestroy  = tier{groupStore, riskDestructive}
	storeGit      = tier{groupStore, riskGit}
)

type command struct {
	name   string
	args   string
	help   string
	detail string
	group  group
	risk   risk
	run    func(c *call) error
	// plan is set for a command that changes the store with one step, which batch may run.
	plan planner
	// keys are the top-level keys that the JSON result of the command can have, which --select accepts: the union of
	// those of each shape the result takes. A command whose result is no object, nor an array of objects, has none.
	keys []string
	// guide is what help says besides the flags: what the command prints, its examples, its own exit codes and what to
	// read next.
	guide guide
}

func (c command) withDetail(d string) command {
	c.detail = d
	return c
}

// withKeys says which top-level keys the JSON result of the command can have.
func (c command) withKeys(keys []string) command {
	c.keys = keys
	return c
}

var commands []command

func init() {
	commands = append(commands, mutationCommands()...)
	commands = append(commands, queryCommands()...)
	commands = append(commands, adminCommands()...)
	for i := range commands {
		commands[i].guide = guides[commands[i].name]
	}
}

func mutationCommands() []command {
	return []command{
		plain(storeWrite, "init", "", "create project.pmo and wire git to merge it", (*call).init),
		changing(changeWrite, "add", "<kind> <title>", "add an item", planAdd).withKeys(writeTypeKeys[engine.Row]()).withDetail(
			"Each kind and each field is a term: pmo help terms says what one is for and what it is not,\n" +
				"such as pmo help terms feature issue bug."),
		changing(changeWrite, "set", "<id> <field>=<value>...", "change fields or the body of an item", planSet).withKeys(writeTypeKeys[engine.Row]()).withDetail(
			"Fields: title, summary, status, proof, note, priority, class, effort, target, value, result, path, scope, on, kind.\n" +
				"List fields take comma-separated values (scope=a,b  on=feature,checkpoint).\n" +
				"An empty value clears an optional field (note=  scope=  on=).\n" +
				"Each field is a term: pmo help terms <field> says what it holds and what it is not.",
		),
		changing(changeWrite, "edit", "<id> --old <text> --new <text>", "replace one piece of a body", planEdit).withKeys(writeTypeKeys[editedJSON]()),
		plain(changeWrite, "import", "<file>", "make a doc item of a Markdown file", (*call).importDoc).withKeys(writeTypeKeys[importedJSON]()),
		changing(changeWrite, "rename", "<id> <new-id>", "give an item a new ID", planRename).withKeys(writeTypeKeys[renamedJSON]()),
		changing(changeWrite, "move", "<id>", "change where an item sits", planMove).withKeys(writeTypeKeys[engine.Row]()),
		changing(changeWrite, "order", "<id> <id>...", "put siblings in the given order", planOrder).withKeys(writeTypeKeys[orderedJSON]()),
		changing(changeWrite, "plan", "<id>...", "put work in a checkpoint, at its place in the order", planWork).withKeys(unionKeys(writeTypeKeys[[]engine.Row](), writeTypeKeys[[]engine.PlanMove]())),
		changing(changeWrite, "link", "<id> <type> <id>", "add a relation with an optional result, trigger or step", planLink).withKeys(writeTypeKeys[linkedJSON]()).withDetail(
			"Forms: pmo link " + linkArgs + "\n" +
				"Use result= on must-pass, trigger= on leads-to, or step= on covers and delivers in format 2. An empty value clears it.\n" +
				"pmo help terms link lists every type, the kinds it joins and how it reads back."),
		changing(changeWrite, "unlink", "<id> <type> <id>", "remove a relation", planUnlink).withKeys(writeTypeKeys[unlinkedJSON]()),
		changing(changeDestroy, "merge", "<from> --into <to>", "merge one item into another", planMerge).withKeys(writeTypeKeys[mergedJSON]()),
		changing(changeWrite, "tag", "<id> <tag>...", "add, rename, or merge tags", planTag).withKeys(unionKeys(writeTypeKeys[engine.Tagged](), writeTypeKeys[engine.RenamedTags]())).withDetail(
			"Forms: pmo tag <id> <tag>...  |  pmo tag --rename <old> <new>  |  pmo tag --into <new> <old>...\n" +
				"Flags may appear before or after positional arguments.",
		),
		changing(changeWrite, "untag", "<id> <tag>...", "remove tags from an item", planUntag).withKeys(unionKeys(writeTypeKeys[engine.Tagged](), writeTypeKeys[engine.DroppedTags]())).withDetail(
			"Forms: pmo untag <id> <tag>...  |  pmo untag <id> --all  |  pmo untag --everywhere <tag>...\n" +
				"Flags may appear before or after positional arguments.",
		),
		changing(changeWrite, "attach", "<id> <file>...", "hang pictures or other files on an item", planAttach).withKeys(writeTypeKeys[attachedJSON]()),
		changing(changeWrite, "detach", "<id> <file>...", "take files off an item", planDetach).withKeys(writeTypeKeys[attachedJSON]()),
		changing(changeDestroy, "rm", "<id>", "remove an item", planRm).withKeys(writeTypeKeys[removedJSON]()),
		plain(changeDestroy, "batch", "", "run the commands on stdin in one step", (*call).batch).withDetail(batchDetail),
	}
}

// batchDetail shows a batch of JSON lines in a quoted here-document, where the shell changes nothing: a long text
// with quotes, apostrophes and new lines goes in as it stands. A test runs the lines of the example.
const batchDetail = "A line is a command without the word pmo, quoted as for a shell. With --jsonl a line is one JSON object,\n" +
	"{\"cmd\", \"args\", \"body\"}, and in a quoted here-document it needs no shell quoting at all:\n" +
	"  pmo batch --jsonl <<'EOF'\n" +
	"  {\"cmd\":\"add\",\"args\":[\"issue\",\"The parser's \\\"edge\\\" case\",\"--id\",\"parser-edge\"],\"body\":\"Line one.\\n\\nIt's line two.\"}\n" +
	"  {\"cmd\":\"set\",\"args\":[\"parser-edge\",\"summary=it's \\\"quoted\\\" and long\"]}\n" +
	"  EOF"

func queryCommands() []command {
	return []command{
		plain(readOnly, "show", "<id>...", "print items in full", (*call).show).withKeys(typeKeys[engine.Item]()),
		plain(readOnly, "list", "", "print one line for each item", (*call).list).withKeys(unionKeys(typeKeys[engine.Row](), typeKeys[countJSON](), typeKeys[groupedJSON]())),
		plain(readOnly, "tree", "[<kind>]", "print the items as an outline", (*call).tree).withKeys(unionKeys(typeKeys[engine.TreeNode](), typeKeys[countJSON]())),
		plain(readOnly, "find", "<text>", "search titles, summaries and bodies", (*call).find).withKeys(typeKeys[engine.Hit]()),
		plain(readOnly, "history", "<id>", "print the changes of an item, from git", (*call).history).withKeys(typeKeys[engine.HistoryLine]()),
		plain(readOnly, "diff", "[<from>] [<to>]", "print what changed in the plan between two commits", (*call).diff).withKeys(typeKeys[engine.DiffLine]()),
		plain(readOnly, "summary", "", "print where the project stands", (*call).summary).withKeys(typeKeys[engine.Summary]()),
	}
}

func adminCommands() []command {
	return []command{
		plain(pagesWrite, "dashboard", "", "write one page that shows the project", (*call).dashboard).withKeys(writeTypeKeys[pathJSON]()),
		plain(pagesWrite, "render", "", "write every doc of the project", (*call).render).withKeys(typeKeys[engine.DocResult]()).withDetail(
			"With --check it writes nothing and exits 4 when a doc is out of date: a report, not an error."),
		plain(pagesWrite, "docs", "", "list the docs and the Markdown files outside pmo, and choose which are written", (*call).docs).withKeys(unionKeys(writeTypeKeys[[]engine.DocInfo](), typeKeys[unmanagedFile]())),
		plain(pagesWrite, "uiux", "", "show or change design bases and the prototype directory", (*call).uiux).withKeys(writeTypeKeys[engine.UIUXInfo]()),
		plain(storeRead, "check", "[<id>...]", "list the problems in the store, and remind; with IDs, list what stands between each item and done", (*call).check).withKeys(unionKeys(typeKeys[engine.Problem](), typeKeys[listedReminder](), typeKeys[engine.Readiness]())).withDetail(
			"It exits 4 when it finds a problem, or something between an item and done: a report, not an error."),
		plain(storeRead, "conflicts", "", "list what both sides changed in an unmerged store", (*call).conflicts).withKeys(typeKeys[engine.Conflicts]()),
		plain(storeDestroy, "upgrade", "", "change the store to the newest format, packed", (*call).upgrade).withKeys(writeTypeKeys[engine.Upgraded]()),
		plain(storeRead, "text", "[<file>]", "print the store, or a store file, in text form", (*call).text),
		plain(storeDestroy, "replace", "<file>", "put the content of a store file in place of the store's", (*call).replace).withKeys(writeTypeKeys[engine.Replaced]()),
		plain(storeGit, "merge-file", "<base> <ours> <theirs>", "the git merge driver", (*call).mergeFile),
		plain(storeGit, "merge-doc", "<base> <ours> <theirs> <path>", "the git merge driver for docs", (*call).mergeDoc),
		plain(storeGit, "merge-attrs", "<base> <ours> <theirs>", "the git merge driver for .gitattributes", (*call).mergeAttrs),
		plain(storeRead, "version", "", "print the versions", (*call).version).withKeys(typeKeys[versionJSON]()),
		plain(storeWrite, "skills", "[install [<agent>...]]", "list what each coding agent holds of the pmo skills, or install them", (*call).skills).withKeys(unionKeys(typeKeys[skillsJSON](), typeKeys[installedJSON]())).withDetail(
			"With no argument: one line for each agent with its skills folder and its state: current, stale (the version found), missing,\n" +
				"incomplete, blocked, agent not found, served by plugin, or served by another folder. Risk read.\n" +
				"With install: write the skills that this pmo carries for the named agents, or for every agent found when none is named.\n" +
				"The agents: claude-code, antigravity, codex, gemini, cursor. Risk write.",
		),
	}
}

// plain is a command that is not a step of a batch.
func plain(t tier, name, args, help string, run func(c *call) error) command {
	return command{name: name, args: args, help: help, group: t.group, risk: t.risk, run: run}
}

// changing is a command that makes one step on the store, which batch may run.
func changing(t tier, name, args, help string, plan planner) command {
	return command{name: name, args: args, help: help, group: t.group, risk: t.risk, run: planned(plan), plan: plan}
}

// stdoutBuffer is the size of the buffer in front of stdout, so that a list of thousands of lines is not thousands of writes.
const stdoutBuffer = 64 * 1024

// Run runs pmo with the arguments after the program name and returns the exit code.
func Run(args []string, env Env) int {
	out := &stdoutTail{w: bufio.NewWriterSize(env.Stdout, stdoutBuffer), last: '\n'}
	env.Stdout = out
	a := &app{env: env, p: engine.New(engine.Options{}).Preset(), json: wantsJSON(args), refs: &engine.Refs{Hidden: hasFlag(args, noIDsFlag)}}
	code := a.end(a.dispatch(args), out)
	// Flush also reports the first failed buffered write. Preserve an earlier command error.
	if err := out.w.Flush(); err != nil && code == ExitOK {
		err = fmt.Errorf("could not write output (changes may already be saved): %w", err)
		if a.json {
			return printJSONFailure(env.Stderr, err)
		}
		return printTextFailure(env.Stderr, err)
	}
	return code
}

// end says how a command ended and gives its exit code. A failure is said on stderr and, without --json, on one
// last line of stdout too, so that an agent that throws stderr away still sees that the command failed and why.
func (a *app) end(err error, out *stdoutTail) int {
	var ee *exitError
	var asked *helpAsked
	switch {
	case err == nil:
		return ExitOK
	case errors.As(err, &asked):
		return a.printAsked(asked)
	case errors.As(err, &ee) && ee.quiet:
		if ee.msg != "" && !a.json {
			sayFailed(out, err)
		}
		return ee.code
	}
	if a.json {
		return printJSONFailure(a.env.Stderr, err)
	}
	sayFailed(out, err)
	return printTextFailure(a.env.Stderr, err)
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
	if engine.IsUsage(err) {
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
	return &exitError{code: ExitUsage, msg: "no command given; run `pmo help`", quiet: true}
}

func (a *app) dispatch(args []string) error {
	name, rest := splitCommand(args)
	switch name {
	case "":
		return a.noCommand()
	case "help", "-h", "--help":
		return a.help(rest)
	case "--select":
		return usageErr("--select goes after the command")
	}
	for _, cmd := range commands {
		if cmd.name == name {
			if err := a.checkNoIDs(name); err != nil {
				return err
			}
			c := &call{app: a, name: name, args: rest, readOnly: cmd.risk == riskRead}
			err := cmd.run(c)
			c.flushHints()
			if err == nil && keepsPage(name) {
				c.engine().KeepPage()
			}
			return err
		}
	}
	return a.unknownCommand(name, rest)
}

// unknownCommand answers a first word that names no command. A command that pmo no longer has is refused with the
// command that asks it now. A term of the project asked for help prints the term,
// as `pmo help <term>` does, so that the usual form works for a word of a project too; a term alone is refused with
// the way to ask for it, and any other word with the way to the commands.
func (a *app) unknownCommand(name string, rest []string) error {
	if gone, ok := commandGone[name]; ok {
		return usageErr("%s is no longer a command; %s", name, gone)
	}
	if _, _, ok := a.p.TermOf(name); ok {
		if slices.ContainsFunc(rest, isHelpArg) {
			return a.help(append([]string{name}, helpFlags(rest)...))
		}
		return usageErr("unknown command %q; %s is a term of the project, and `pmo %s --help` says what it means", name, name, name)
	}
	return usageErr("unknown command %q; run `pmo help`", name)
}

// keepsPage reports whether a command looks after the page. Git calls the merge drivers while the store is half merged.
func keepsPage(name string) bool { return !strings.HasPrefix(name, "merge-") }

// leadValueFlags can be followed by --help before a command, even when the flag normally follows the command.
var leadValueFlags = []string{"-C", "--C", "--select", "-select"}

// helpWords keeps, of the words after a request for help, what help reads: the first word that is no flag, which names
// the command or the word asked about, and the flags of the output. A request for help is never an error, so the rest
// of the line, such as the arguments of the command, is left out.
func helpWords(words []string) []string {
	out := helpFlags(words)
	if at := slices.IndexFunc(words, func(w string) bool { return !strings.HasPrefix(w, "-") }); at >= 0 {
		out = append([]string{words[at]}, out...)
	}
	return out
}

// helpFlags keeps the flags of the output among the words of a line that asks for help.
func helpFlags(words []string) []string {
	return slices.DeleteFunc(slices.Clone(words), func(w string) bool { return !slices.Contains(outputFlags, w) })
}

// outputFlags are the flags that say how help prints.
var outputFlags = []string{"--json", "-json", "--no-ids", "-no-ids"}

// leadCommand reports whether the word at i, before a command, names the command on its own: a request for help, or
// the version flag of other tools, which has one meaning. It gives the command and the words it reads then. A flag
// that waits for a value and is followed by --help has none, so it is left out.
func leadCommand(args []string, i int, lead []string) (string, []string, bool) {
	switch a := args[i]; {
	case isHelpArg(a):
		return "help", append(lead, helpWords(args[i+1:])...), true
	case slices.Contains(leadValueFlags, a) && i+1 < len(args) && isHelpArg(args[i+1]):
		return "help", append(lead, helpWords(args[i+2:])...), true
	case a == "-v" || a == "--version":
		return "version", append(lead, args[i+1:]...), true
	}
	return "", nil, false
}

// splitCommand finds the command name, moving any leading global flags behind it.
func splitCommand(args []string) (string, []string) {
	var lead []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if name, rest, ok := leadCommand(args, i, lead); ok {
			return name, rest
		}
		switch name, _, _ := strings.Cut(a, "="); name {
		case "--select", "-select":
			return "--select", nil
		}
		if !strings.HasPrefix(a, "-") {
			return a, append(lead, args[i+1:]...)
		}
		lead = append(lead, a)
		if i+1 < len(args) && slices.Contains([]string{"-C", "--C"}, a) {
			i++
			lead = append(lead, args[i])
		}
	}
	return "", nil
}

func (a *app) usage(w io.Writer) {
	_, _ = fmt.Fprintln(w, "usage: pmo [-C <dir>] [--json] [--no-ids] <command> [arguments]")
	for _, g := range groups {
		_, _ = fmt.Fprintf(w, "\n%s\n", g.heading)
		for _, c := range commands {
			if c.group == g && c.risk != riskGit {
				_, _ = fmt.Fprintf(w, "  %-11s %-26s %s\n", c.name, c.args, c.help)
			}
		}
	}
	_, _ = fmt.Fprintln(w)
	_, _ = fmt.Fprintln(w, "git runs merge-file, merge-doc and merge-attrs; `pmo init` sets them up")
	_, _ = fmt.Fprintln(w, "exit codes: 0 done, 1 failed, 2 called wrongly, 4 a report found something (check, render --check)")
	_, _ = fmt.Fprintln(w, "`pmo help --json` lists every command with its flags and risk, and the preset")
	_, _ = fmt.Fprintln(w, "`pmo help <command>` lists the flags of a command")
	_, _ = fmt.Fprintln(w, "`pmo help terms` lists the words of a project, and `pmo help terms <term>` says what one means")
	_, _ = fmt.Fprintln(w, humanVoiceHelp)
}

func (a *app) printf(format string, args ...any) {
	_, _ = fmt.Fprintf(a.env.Stdout, format, args...)
}
