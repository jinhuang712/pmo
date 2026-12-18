package e2e

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const oneRoadPlan = `
add module "Models" --id models --path docs/models
add module "Runtime" --id runtime --path docs/runtime
add module "Desktop" --id desktop --path docs/desktop
add checkpoint "Wires" --id m1 --in models --status verified --proof TestWires
add checkpoint "Live wires" --id m2 --in models --status building
add checkpoint "Pictures" --id m3 --in models
add checkpoint "Record" --id r1 --in runtime --status claimed
add checkpoint "Release" --id r2 --in runtime
add checkpoint "Composer" --id d1 --in desktop --status on-hold
add checkpoint "Settings" --id d2 --in desktop --status building
add checkpoint "Loop one" --id c1 --in desktop
add milestone "Runtime out" --id gate --in runtime
link d1 waits-for gate
link gate waits-for r2
link m3 waits-for r2
add decision "One road" --id one-road
add checkpoint "Loop two" --id c1-twin --in desktop
link c1 waits-for c1-twin
link c1-twin waits-for c1
`

// The checkpoints of all modules read as one road: the command line lists the open ones by road depth, and the page
// of the project draws its By sequence view. The summary says how many are building at once, and names the list.
func TestTheCheckpointsOfAllModulesReadAsOneRoad(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(oneRoadPlan, "batch")
	// in the order of their waits, by road depth: a cycle of waits has no depth, and the done are their own question
	want := "road_depth: 1 (4)\n" +
		"  m2  2  building  -  checkpoint  Live wires  module=models\n" +
		"  r1  1  claimed  -  checkpoint  Record  module=runtime\n" +
		"  r2  2  idea  -  checkpoint  Release  module=runtime\n" +
		"  d2  2  building  -  checkpoint  Settings  module=desktop\n" +
		"road_depth: 2 (1)\n" +
		"  m3  3  idea  -  checkpoint  Pictures  module=models\n" +
		"road_depth: 3 (1)\n" +
		"  d1  1  on-hold  -  checkpoint  Composer  module=desktop\n" +
		"road_depth: - (2)\n" +
		"  c1  3  idea  -  checkpoint  Loop one  module=desktop\n" +
		"  c1-twin  4  idea  -  checkpoint  Loop two  module=desktop\n"
	if got := runLine(t, p, roadList).out; got != want {
		t.Errorf("%s:\n%s\nwant:\n%s", roadList, got, want)
	}
	if got := p.pmoOK("summary"); !strings.Contains(got, "\n  road: 2 building at once: models 1, desktop 1; in the order of their waits: "+roadList+"\n") {
		t.Errorf("summary says no count of what is building at once:\n%s", got)
	}
	// The page keeps planned module order and says separately what can start.
	pageOrdersTheRoadAs(t, p, "m2 r1 r2 m3 d1 d2 c1 c1-twin m1")
}

// roadList is the read that replaces tree checkpoint --by sequence, as the summary names it.
const roadList = "pmo list checkpoint --open --by road_depth --select module"

// TestTheSequenceViewIsGone pins the usage error of tree --by, with sequence and with module, which names the list of
// the checkpoints by road depth.
func TestTheSequenceViewIsGone(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	for _, args := range [][]string{{"tree", "checkpoint", "--by", "sequence"}, {"tree", "checkpoint", "--by", "module"}, {"tree", "checkpoint", "--by", "sequence", "--open", "--titles"}} {
		r := p.pmo(args...)
		if want := "pmo: tree: --by is no longer a flag; the checkpoints in the order of their waits are pmo list checkpoint --open --by road_depth --select module, and the tree of a kind is drawn by module already: pmo tree checkpoint\n"; r.code != 2 || !strings.HasPrefix(r.err, want) {
			t.Errorf("%v: exit %d, stderr %q", args, r.code, r.err)
		}
	}
}

// pageOrdersTheRoadAs checks that the By sequence view of the page lists the checkpoints in this order, in six groups.
func pageOrdersTheRoadAs(t *testing.T, p *project, want string) {
	t.Helper()
	dom := pageSequence(t, p, want)
	steps := regexp.MustCompile(`class="step-label">([^<]+)<`).FindAllStringSubmatch(dom, -1)
	if len(steps) != 6 || steps[3][1] != "Planned step 4" || steps[4][1] != "Unresolved order" {
		t.Errorf("the page has the steps %v", steps)
	}
}

// pageSequence writes the page, checks that its By sequence view lists the checkpoints in this order, and returns it.
func pageSequence(t *testing.T, p *project, want string) string {
	t.Helper()
	p.pmoOK("dashboard")
	dom := dumpDOM(t, filepath.Join(p.dir, "pmo.html"), "view=sequence")
	var page []string
	for _, m := range regexp.MustCompile(`class="cp-line" href="[^"]*" data-id="([^"]+)"`).FindAllStringSubmatch(dom, -1) {
		page = append(page, m[1])
	}
	if got := strings.Join(page, " "); got != want {
		t.Errorf("the page orders the road as %s, want %s", got, want)
	}
	return dom
}

// The work of a checkpoint names the module of an item from another module, since each module numbers its items from
// 1, and the show of the checkpoint points at that list.
func TestTheWorkOfACheckpointNamesTheModuleOfAnItemFromAnother(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(crossDeliveryPlan, "batch")
	want := "cache  runtime 1  idea  -  feature  The cache\nnotices  1  idea  -  feature  Notices\n"
	if got := p.pmoOK("list", "--from", "events", "--follow", "delivers", "--depth", "1"); got != want {
		t.Errorf("delivers one step:\n%s\nwant:\n%s", got, want)
	}
	if got := p.pmoOK("--no-ids", "list", "--from", "events", "--follow", "delivers", "--depth", "1"); got != "Runtime  idea  -  feature  The cache\nidea  -  feature  Notices\n" {
		t.Errorf("delivers one step --no-ids:\n%s", got)
	}
	hint := "pmo: hint: what it delivers and the work under each item, with its status, its module and what it comes through: " +
		"pmo list --from events --follow owns --depth 1 --select owner_via; " + shortVoiceHint + "\n"
	if r := p.pmo("show", "events"); !strings.Contains(r.err, hint) {
		t.Errorf("show of a checkpoint does not point at its work: %s", r.err)
	}
	if r := p.pmo("show", "cache"); strings.Contains(r.err, "--follow delivers") {
		t.Errorf("show of a feature points at the work of a checkpoint: %s", r.err)
	}
}

const crossDeliveryPlan = `
add module "Runtime" --id runtime --path docs/runtime
add module "Harness" --id harness --path docs/harness
add feature "The cache" --id cache --in runtime
add feature "Notices" --id notices --in harness
add checkpoint "Events" --id events --in harness
link events delivers notices
link events delivers cache
`

// A module's road shows its work that a checkpoint of another module delivers, with that checkpoint: in the summary
// of the module, and under the open road of the module on the page.
func TestTheRoadOfAModuleShowsTheWorkThatOthersDeliver(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(crossDeliveryPlan+"add feature \"Old cache\" --id old-cache --in runtime --status verified --proof TestOld\nlink events delivers old-cache\n", "batch")
	want := "  incoming: 1 open · 1 done, delivered by checkpoints of other modules\n    cache  idea  The cache  by harness 1 Events [events]\n"
	if got := p.pmoOK("summary", "--in", "runtime"); !strings.Contains(got, want) {
		t.Errorf("summary of runtime:\n%s\nwant a part:\n%s", got, want)
	}
	if got := p.pmoOK("summary", "--in", "harness"); strings.Contains(got, "incoming") {
		t.Errorf("the module of the checkpoint has nothing incoming:\n%s", got)
	}
	p.pmoOK("dashboard")
	dom := dumpDOM(t, filepath.Join(p.dir, "pmo.html"), "module=runtime")
	block := regexp.MustCompile(`(?s)class="head head-block road-incoming">.*?</h2>(.*?)(<h2|<div class="road road-behind"|$)`).FindStringSubmatch(dom)
	if block == nil || !strings.Contains(block[0], "2 items from other modules") || !strings.Contains(block[1], `data-id="cache"`) || !strings.Contains(block[1], "← Harness ") {
		t.Errorf("the road of runtime has no block of what harness delivers to it:\n%v", block)
	}
}

// check reminds of an open checkpoint whose text names an item it delivers, and of no other.
func TestCheckRemindsOfACheckpointsTextThatRestatesItsWork(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(crossDeliveryPlan, "batch")
	const reminder = "pmo: reminder: an open checkpoint's text names items it delivers, which its delivers links already hold (1): events\n"
	if r := p.pmo("check"); strings.Contains(r.err, "names items it delivers") {
		t.Errorf("a checkpoint with no text: %s", r.err)
	}
	p.pmoInOK("Delivers (1): [[cache]].\n", "set", "events", "--body", "-")
	if r := p.pmo("check"); r.code != 0 || !strings.Contains(r.err, reminder) {
		t.Errorf("check: exit %d\n%s", r.code, r.err)
	}
}

// A checkpoint of the project itself, beside those of its modules, stands in the list of the road under no module, and
// the summary counts it among what is building at once, named by the project.
func TestTheOneRoadNamesTheProjectOfItsOwnCheckpoint(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(crossDeliveryPlan+"add checkpoint \"Recap\" --id recap --status building\n", "batch")
	name := filepath.Base(p.dir)
	if got, want := runLine(t, p, roadList).out, "road_depth: 1 (2)\n  events  1  idea  -  checkpoint  Events  module=harness\n  recap  1  building  -  checkpoint  Recap  module=-\n"; got != want {
		t.Errorf("%s:\n%s\nwant:\n%s", roadList, got, want)
	}
	if got := p.pmoOK("summary"); !strings.Contains(got, "  road: 1 building at once: "+name+" 1; ") {
		t.Errorf("summary:\n%s", got)
	}
}

// A project with checkpoints of its own and of its modules gets the one road on its page, in the order of the command
// line, its own checkpoints named by the project.
func TestThePageOfAProjectWithItsOwnCheckpointsReadsTheOneRoad(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(crossDeliveryPlan+"add checkpoint \"Recap\" --id recap --status building\nadd checkpoint \"Later\" --id later\nlink later waits-for events\n", "batch")
	order := []string{"events", "recap", "later"}
	if got, want := runLine(t, p, roadList).out, "road_depth: 1 (2)\n  events  1  idea  -  checkpoint  Events  module=harness\n  recap  1  building  -  checkpoint  Recap  module=-\nroad_depth: 2 (1)\n  later  2  idea  -  checkpoint  Later  module=-\n"; got != want {
		t.Errorf("%s:\n%s\nwant:\n%s", roadList, got, want)
	}
	dom := pageSequence(t, p, strings.Join(order, " "))
	named := regexp.MustCompile(`class="cp-mod-lead" href="[^"]*">` + regexp.QuoteMeta(filepath.Base(p.dir)) + `</a><a class="cp-line" href="[^"]*id=recap"`)
	if !named.MatchString(dom) {
		t.Error("the project's own checkpoint is not named by the project")
	}
}
