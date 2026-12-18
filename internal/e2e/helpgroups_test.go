package e2e

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// The groups of `pmo help` and the commands in each, in order. The merge drivers stand in no list.
var wantGroups = []struct {
	heading  string
	key      string
	commands []string
}{
	{"change the store:", "change", strings.Fields("add set edit import rename move order plan link unlink merge tag untag attach detach rm batch")},
	{"read:", "read", strings.Fields("show list tree find history diff summary")},
	{"write pages and docs:", "pages", strings.Fields("dashboard render docs uiux")},
	{"look after the store:", "store", strings.Fields("init check conflicts upgrade text replace version skills")},
}

var gitCommands = []string{"merge-file", "merge-doc", "merge-attrs"}

var wantRisk = map[string]string{
	"rm": "destructive", "merge": "destructive", "replace": "destructive", "upgrade": "destructive", "batch": "destructive",
	"merge-file": "git", "merge-doc": "git", "merge-attrs": "git",
	"show": "read", "list": "read", "tree": "read", "find": "read", "history": "read", "diff": "read", "summary": "read",
	"check": "read", "conflicts": "read", "text": "read", "version": "read",
}

type helpFlag struct {
	Name  string `json:"name"`
	Value bool   `json:"value"`
	Usage string `json:"usage"`
}

type helpCommand struct {
	Name  string     `json:"name"`
	Args  string     `json:"args"`
	Help  string     `json:"help"`
	Group string     `json:"group"`
	Risk  string     `json:"risk"`
	Flags []helpFlag `json:"flags"`
}

type helpAll struct {
	Commands []helpCommand `json:"commands"`
	Preset   helpPreset    `json:"preset"`
}

// helpPreset is the part of the preset that the tests read.
type helpPreset struct {
	Kinds []struct {
		Name    string   `json:"name"`
		Status  bool     `json:"status"`
		Classes []string `json:"classes"`
	} `json:"kinds"`
	Links []struct {
		Name   string   `json:"name"`
		Values []string `json:"values"`
	} `json:"links"`
	Statuses   []json.RawMessage `json:"statuses"`
	Priorities []string          `json:"priorities"`
	Efforts    []string          `json:"efforts"`
	Classes    []string          `json:"classes"`
	Results    []string          `json:"results"`
	FileRoles  []string          `json:"file_roles"`
}

// listed reads the headings of `pmo help` and the command names under each.
func listed(t *testing.T, out string) (headings []string, names map[string][]string) {
	t.Helper()
	names = map[string][]string{}
	heading := ""
	for line := range strings.SplitSeq(out, "\n") {
		switch {
		case strings.HasPrefix(line, "  "):
			names[heading] = append(names[heading], strings.Fields(line)[0])
		case strings.HasSuffix(line, ":") && !strings.HasPrefix(line, "usage"):
			heading = line
			headings = append(headings, line)
		}
	}
	return headings, names
}

func helpJSON(t *testing.T, p *project, args ...string) helpAll {
	t.Helper()
	var all helpAll
	if err := json.Unmarshal([]byte(p.pmoOK(args...)), &all); err != nil {
		t.Fatalf("%v: %v", args, err)
	}
	return all
}

// The commands stand in four groups, in a fixed order, and the git merge drivers are not in the list.
func TestHelpListsCommandsInGroups(t *testing.T) {
	skipIfPacked(t, "help output does not depend on packed store")
	t.Parallel()
	p := newProject(t).inProcess()
	out := p.pmoOK("help")
	headings, names := listed(t, out)
	var wantHeadings []string
	for _, g := range wantGroups {
		wantHeadings = append(wantHeadings, g.heading)
		if !slices.Equal(names[g.heading], g.commands) {
			t.Errorf("%s\n got %v\nwant %v", g.heading, names[g.heading], g.commands)
		}
	}
	if !slices.Equal(headings, wantHeadings) {
		t.Errorf("headings %v, want %v", headings, wantHeadings)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if !strings.HasPrefix(lines[0], "usage: pmo ") || !strings.HasPrefix(lines[len(lines)-1], "for people: use plain language and titles only") {
		t.Errorf("the first or the last line changed:\n%s", out)
	}
	if !strings.Contains(out, "`pmo help terms` lists the words of a project, and `pmo help terms <term>` says what one means\n") {
		t.Errorf("help lost the terms guide:\n%s", out)
	}
	if !strings.Contains(out, "git runs merge-file, merge-doc and merge-attrs; `pmo init` sets them up\n") {
		t.Errorf("help does not say who runs the merge drivers:\n%s", out)
	}
	for _, name := range gitCommands {
		for line := range strings.SplitSeq(out, "\n") {
			if strings.HasPrefix(line, "  "+name) {
				t.Errorf("%s stands in the list: %q", name, line)
			}
		}
		if got := p.pmoOK("help", name); !strings.HasPrefix(got, "usage: pmo "+name) {
			t.Errorf("help %s:\n%s", name, got)
		}
	}
}

// `pmo help <command>` says the risk on a line of its own, after the description.
func TestHelpSaysTheRiskOfACommand(t *testing.T) {
	skipIfPacked(t, "help output does not depend on packed store")
	t.Parallel()
	p := newProject(t).inProcess()
	all := helpJSON(t, p, "help", "--json")
	for _, c := range all.Commands {
		want := wantRisk[c.Name]
		if want == "" {
			want = "write"
		}
		if c.Risk != want {
			t.Errorf("%s: risk %q, want %q", c.Name, c.Risk, want)
		}
		text := p.pmoOK("help", c.Name)
		if !strings.Contains(text, "\n\n"+c.Help+"\nrisk: "+want+"\n\n") {
			t.Errorf("help %s lacks the risk line after %q:\n%s", c.Name, c.Help, text)
		}
	}
}

// Every command of the table has a group and a risk, so a new command cannot be left out.
func TestEveryCommandHasAGroupAndARisk(t *testing.T) {
	skipIfPacked(t, "help output does not depend on packed store")
	t.Parallel()
	p := newProject(t).inProcess()
	all := helpJSON(t, p, "help", "--json")
	group := map[string]string{}
	for _, g := range wantGroups {
		for _, name := range g.commands {
			group[name] = g.key
		}
	}
	for _, name := range gitCommands {
		group[name] = "store"
	}
	if len(all.Commands) != len(group) {
		t.Errorf("%d commands in the table, %d expected", len(all.Commands), len(group))
	}
	for _, c := range all.Commands {
		if group[c.Name] == "" {
			t.Errorf("%s is in no group of the list", c.Name)
		} else if c.Group != group[c.Name] {
			t.Errorf("%s: group %q, want %q", c.Name, c.Group, group[c.Name])
		}
		if !slices.Contains([]string{"read", "write", "destructive", "git"}, c.Risk) {
			t.Errorf("%s: risk %q", c.Name, c.Risk)
		}
	}
}

// help --json lists every command, with the flags that `pmo help <command>` prints.
func TestHelpJSONListsEveryCommandWithItsFlags(t *testing.T) {
	skipIfPacked(t, "help output does not depend on packed store")
	t.Parallel()
	p := newProject(t).inProcess()
	all := helpJSON(t, p, "help", "--json")
	_, names := listed(t, p.pmoOK("help"))
	var want []string
	for _, list := range names {
		want = append(want, list...)
	}
	want = append(want, gitCommands...)
	var got []string
	for _, c := range all.Commands {
		got = append(got, c.Name)
		checkFlags(t, c, p.pmoOK("help", c.Name))
		one := helpJSON1(t, p, "help", c.Name, "--json")
		if !jsonEqual(one, c) {
			t.Errorf("help %s --json:\n%+v\nwant %+v", c.Name, one, c)
		}
	}
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("commands in the JSON %v, in the list %v", got, want)
	}
}

func helpJSON1(t *testing.T, p *project, args ...string) helpCommand {
	t.Helper()
	var c helpCommand
	if err := json.Unmarshal([]byte(p.pmoOK(args...)), &c); err != nil {
		t.Fatalf("%v: %v", args, err)
	}
	return c
}

func jsonEqual(a, b helpCommand) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

// checkFlags compares the flags of the JSON with the lines of the text of help.
func checkFlags(t *testing.T, c helpCommand, text string) {
	t.Helper()
	var fromText []helpFlag
	for line := range strings.SplitSeq(text, "\n") {
		if !strings.HasPrefix(line, "  -") {
			continue
		}
		f := strings.Fields(line)
		fromText = append(fromText, helpFlag{Name: f[0], Value: len(f) > 1 && f[1] == "<value>"})
	}
	if len(fromText) != len(c.Flags) {
		t.Errorf("%s: %d flags in the JSON, %d in the text", c.Name, len(c.Flags), len(fromText))
		return
	}
	for i, f := range c.Flags {
		if f.Name != fromText[i].Name || f.Value != fromText[i].Value || f.Usage == "" || !strings.Contains(text, f.Usage) {
			t.Errorf("%s: flag %+v, the text says %+v", c.Name, f, fromText[i])
		}
	}
}

// The preset has every kind that add takes, and what each kind takes.
func TestHelpJSONHoldsThePreset(t *testing.T) {
	skipIfPacked(t, "help output does not depend on packed store")
	t.Parallel()
	p := newProject(t).inProcess()
	all := helpJSON(t, p, "help", "--json")
	// add names the kinds that it accepts when it refuses another.
	r := p.pmo("add", "nosuchkind", "Title")
	_, list, ok := strings.Cut(r.err, "is not one of: ")
	if !ok {
		t.Fatalf("add names no kinds: %+v", r)
	}
	addable := strings.Split(strings.TrimSpace(list), ", ")
	var got []string
	status := map[string]bool{}
	classes := map[string]int{}
	for _, k := range all.Preset.Kinds {
		got = append(got, k.Name)
		status[k.Name] = k.Status
		classes[k.Name] = len(k.Classes)
	}
	if !slices.Equal(got, addable) {
		t.Errorf("kinds in the preset %v, add takes %v", got, addable)
	}
	if !status["feature"] || status["design"] {
		t.Errorf("status of feature or design: %v %v", status["feature"], status["design"])
	}
	if classes["eval"] != 6 || classes["feature"] != 4 || classes["issue"] != 2 {
		t.Errorf("classes of eval, feature and issue: %v", classes)
	}
	pr := all.Preset
	for key, n := range map[string]int{
		"statuses": len(pr.Statuses), "priorities": len(pr.Priorities), "efforts": len(pr.Efforts),
		"classes": len(pr.Classes), "results": len(pr.Results), "file_roles": len(pr.FileRoles), "links": len(pr.Links),
	} {
		if n == 0 {
			t.Errorf("preset has no %s", key)
		}
	}
	values := map[string][]string{}
	for _, l := range pr.Links {
		values[l.Name] = l.Values
	}
	for link, key := range map[string]string{"must-pass": "result", "leads-to": "trigger", "covers": "step", "delivers": "step"} {
		if !slices.Contains(values[link], key) {
			t.Errorf("link %s takes %v, want %s", link, values[link], key)
		}
	}
	if len(values["blocks"]) != 0 {
		t.Errorf("blocks takes values: %v", values["blocks"])
	}
}

// help needs no store, and --select cuts its JSON like any other.
func TestHelpNeedsNoStoreAndTakesSelect(t *testing.T) {
	skipIfPacked(t, "help output does not depend on packed store")
	t.Parallel()
	dir := t.TempDir()
	for _, args := range [][]string{{"help"}, {"help", "add"}, {"help", "--json"}, {"help", "add", "--json"}, {"help", "merge-file"}} {
		if r := run(dir, "", pmoBin, args...); r.code != 0 || r.out == "" || r.err != "" {
			t.Errorf("%v with no store: %+v", args, r)
		}
	}
	r := run(dir, "", pmoBin, "help", "--json", "--select", "preset")
	var top map[string]json.RawMessage
	if err := json.Unmarshal([]byte(r.out), &top); err != nil || len(top) != 1 || top["preset"] == nil {
		t.Errorf("--select preset: %v %q", err, r.out)
	}
	r = run(dir, "", pmoBin, "help", "--select", "preset")
	if r.code != 2 || !strings.Contains(r.err, "--select works only with --json") {
		t.Errorf("--select without --json: %+v", r)
	}
	// under --json the failure is a JSON error, with the code usage
	if r := run(dir, "", pmoBin, "help", "fly", "--json"); r.code != 2 || !strings.Contains(r.err, `"code":"usage"`) || !strings.Contains(r.err, `unknown command \"fly\"`) {
		t.Errorf("help fly --json: %+v", r)
	}
}
