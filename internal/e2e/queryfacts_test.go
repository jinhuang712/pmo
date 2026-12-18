package e2e

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// fieldsProject has items that differ by result, note, proof, value and tags.
func fieldsProject(t *testing.T) *project {
	t.Helper()
	p := newProject(t)
	p.pmoInOK(`
add objective "Quality" --id obj
add eval "Latency" --id fast --in obj
add eval "Size" --id small --in obj
add feature "Noted" --id noted --tag ui
add feature "Plain" --id plain
set fast target="10 ms" value="9 ms" result=met proof="run 3"
set small result=missed
set noted note="ask about the scope"
`, "batch")
	return p.inProcess()
}

// A field with no flag of its own keeps items by its words, or by whether it has a value: --result by the results of
// the preset, --note, --proof and --value by :none and :any alone, since a search of text is find's, and --tag also
// by :none and :any. Each says in JSON what it says in text, and a value a field cannot take is a usage error.
func TestTheFiltersOfFieldsKeepByAWordOrByHavingAValue(t *testing.T) {
	t.Parallel()
	p := fieldsProject(t)
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--result", "met"}, "fast  Latency\n"},
		{[]string{"--result", "missed,met"}, "fast  Latency\nsmall  Size\n"},
		{[]string{"--kind", "feature", "--result", "met"}, ""},
		{[]string{"--note", ":any"}, "noted  Noted\n"},
		{[]string{"--kind", "feature", "--note", ":none"}, "plain  Plain\n"},
		{[]string{"--proof", ":any"}, "fast  Latency\n"},
		{[]string{"--kind", "eval", "--proof", ":none"}, "small  Size\n"},
		{[]string{"--value", ":any"}, "fast  Latency\n"},
		{[]string{"--kind", "eval", "--value", ":none"}, "small  Size\n"},
		{[]string{"--kind", "feature", "--tag", ":any"}, "noted  Noted\n"},
		{[]string{"--kind", "feature", "--tag", ":none"}, "plain  Plain\n"},
		{[]string{"--kind", "feature", "--tag", "ui,:none"}, "noted  Noted\nplain  Plain\n"},
		{[]string{"--kind", "feature", "--tag", "web"}, ""},
	} {
		if got := p.pmoOK(append([]string{"list", "--titles"}, c.args...)...); got != c.want {
			t.Errorf("%v:\n%s\nwant:\n%s", c.args, got, c.want)
		}
		ids := strings.Fields(strings.NewReplacer("Latency", "", "Size", "", "Noted", "", "Plain", "").Replace(c.want))
		want := "["
		for i, id := range ids {
			want += map[bool]string{true: ",", false: ""}[i > 0] + fmt.Sprintf(`{"id":%q}`, id)
		}
		if got := p.pmoOK(append([]string{"list", "--json", "--select", "id"}, c.args...)...); got != want+"]\n" {
			t.Errorf("%v in JSON: %s", c.args, got)
		}
	}
	if got := p.pmoOK("tree", "feature", "--tag", ":none", "--titles"); !strings.Contains(got, "Plain") || strings.Contains(got, "Noted") {
		t.Errorf("tree --tag :none:\n%s", got)
	}
	for _, args := range [][]string{{"--note", "scope"}, {"--proof", "run"}, {"--value", "9"}, {"--result", ":none"}, {"--result", "good"}} {
		if r := p.pmo(append([]string{"list"}, args...)...); r.code != 2 || !strings.Contains(r.err, args[0]+" takes") {
			t.Errorf("%v is not refused: %+v", args, r)
		}
	}
}

// A status list that names open beside another status is refused and says to give --open on its own, where it once
// kept nothing; open alone still keeps the open items.
func TestOpenBesideAnotherStatusIsAUsageError(t *testing.T) {
	t.Parallel()
	p := fieldsProject(t)
	p.pmoOK("set", "plain", "status=verified", "proof=a run")
	r := p.pmo("list", "--status", "open,verified")
	if r.code != 2 || !strings.Contains(r.err, "give --open on its own") {
		t.Errorf("open beside verified: %+v", r)
	}
	if got := p.pmoOK("list", "--kind", "feature", "--status", "open", "--titles"); got != "noted  Noted\n" {
		t.Errorf("open alone:\n%s", got)
	}
	if got := p.pmoOK("list", "--kind", "feature", "--open", "--status", "idea", "--titles"); got != "noted  Noted\n" {
		t.Errorf("--open beside --status:\n%s", got)
	}
}

// schedulable is the rule of the plan: work of a work kind and no group of features. owner_via is the item that an
// owned item is owned through, none when a checkpoint delivers it itself, and it does not apply to what no checkpoint
// owns. Open schedulable work with no owner is exactly the unplanned.
func TestSchedulableAndOwnerViaReadThePlan(t *testing.T) {
	t.Parallel()
	p := subworkProject(t)
	p.pmoInOK(`
add feature "Group" --id group
add feature "Part" --id part --in group
add screen "Mockup" --id mockup
add bug "Loose bug" --id loose-bug
`, "batch")
	want := "export  Export  schedulable=true  owner_via=-\n" +
		"quote-titles  Quote titles  schedulable=true  owner_via=export\n" +
		"group  Group  schedulable=false  owner_via=-\n" +
		"part  Part  schedulable=true  owner_via=-\n" +
		"mockup  Mockup  schedulable=false  owner_via=-\n" +
		"loose-bug  Loose bug  schedulable=true  owner_via=-\n"
	if got := p.pmoOK("list", "--kind", "feature,task,screen,bug", "--titles", "--select", "schedulable,owner_via"); got != want {
		t.Errorf("text:\n%s\nwant:\n%s", got, want)
	}
	if got := p.pmoOK("list", "--kind", "feature,task", "--json", "--select", "id,owner_via", "--owner", "prepare"); got != `[{"id":"export","owner_via":""},{"id":"quote-titles","owner_via":"export"}]`+"\n" {
		t.Errorf("JSON: %s", got)
	}
	if got := p.pmoOK("list", "--owner-via", "export", "--titles"); got != "quote-titles  Quote titles\n" {
		t.Errorf("--owner-via export:\n%s", got)
	}
	if got := p.pmoOK("list", "--kind", "feature,task", "--owner-via", ":none", "--titles"); got != "export  Export\ngroup  Group\npart  Part\n" {
		t.Errorf("--owner-via :none keeps what is delivered itself and what no one owns:\n%s", got)
	}
	if got := p.pmoOK("list", "--kind", "feature,screen", "--schedulable", "false", "--owner", ":none", "--open", "--titles"); got != "group  Group\nmockup  Mockup\n" {
		t.Errorf("--schedulable false:\n%s", got)
	}
	if got := p.pmoOK("list", "--kind", "checkpoint", "--schedulable", "true"); got != "" {
		t.Errorf("a checkpoint is no work of its own:\n%s", got)
	}
	if r := p.pmo("list", "--schedulable", ":none"); r.code != 2 {
		t.Errorf("a bool takes no :none: %+v", r)
	}
}

// unplannedSample is a module with a group of features, planned and unplanned work, closed work, a screen and a rule.
func unplannedSample(t *testing.T) *project {
	t.Helper()
	p := newProject(t)
	p.pmoInOK(`
add module "Web" --path web --id web
add checkpoint "Alpha" --id alpha --in web
add feature "Container" --id container --in web
add feature "Scheduled child" --id scheduled-child --in container
add feature "Loose child" --id loose-child --in container
add feature "Closed loose" --id closed-loose --status not-planned
add issue "Floating gap" --id floating-gap --priority P1
add task "Follow-up task" --id follow-task --in loose-child
add screen "Mockup" --id mockup
add design "Keep it simple" --id keep-simple
plan scheduled-child --in alpha
`, "batch")
	return p
}

// Open schedulable work with no owner is the unplanned, on every project, read the same way: the rows that list
// --unplanned --open gave on these projects before it went.
func TestTheUnplannedAreOpenSchedulableWorkWithNoOwner(t *testing.T) {
	t.Parallel()
	coverage := ""
	for i, title := range []string{"Bare", "Checked", "Passing", "Watching", "Standing", "Real proof", "Missing proof", "Prose proof", "File proof", "Missing file", "Nice"} {
		coverage += fmt.Sprintf("%s  %d  idea  -  feature  %s\n", strings.ReplaceAll(strings.ToLower(title), " ", "-"), i+1, title)
	}
	for i, c := range []struct {
		p    *project
		want string
	}{
		{unplannedSample(t), "loose-child  1.2  idea  -  feature  Loose child\nfollow-task  1.2.1  idea  -  task  Follow-up task\nfloating-gap  1  idea  P1  issue  Floating gap\n"},
		{subworkProject(t), ""},
		{waitsProject(t), "format  1  idea  -  issue  Which format?\n"},
		{coverageProject(t), coverage},
	} {
		if got := c.p.pmoOK(unplannedList...); got != c.want {
			t.Errorf("project %d, the unplanned:\n%s\nwant:\n%s", i, got, c.want)
		}
	}
}

// evidence names the sources of evidence of an item of the board, and the word proof when its proof covers it, as
// the reminder of uncovered must-have features reads them: so the must-have features with no evidence are the
// uncovered, on every project. A proof that names an absent file which a whole history never held covers its item.
// Evidence applies to every item, and the fact away tells the items put away from the others.
func TestEvidenceNamesItsSourcesAsTheUncoveredReadThem(t *testing.T) {
	t.Parallel()
	p := coverageProject(t)
	p.pmoOK("add", "feature", "Never held", "--id", "never-held", "--class", "must-have")
	p.pmoOK("set", "never-held", "proof=docs/never.md")
	want := "checked  Checked  evidence=ev\n" +
		"passing  Passing  evidence=ev\n" +
		"watching  Watching  evidence=suite\n" +
		"standing  Standing  evidence=suite\n" +
		"real-proof  Real proof  evidence=proof\n" +
		"file-proof  File proof  evidence=proof\n" +
		"never-held  Never held  evidence=proof\n"
	if got := p.pmoOK("list", "--kind", "feature", "--evidence", ":any", "--titles", "--select", "evidence"); got != want {
		t.Errorf("the sources:\n%s\nwant:\n%s", got, want)
	}
	if got := p.pmoOK("list", "--evidence", "suite", "--json", "--select", "id,evidence"); got != `[{"id":"watching","evidence":["suite"]},{"id":"standing","evidence":["suite"]}]`+"\n" {
		t.Errorf("JSON: %s", got)
	}
	if got := p.pmoOK("list", "--kind", "feature", "--select", "evidence,away", "--titles", "--away", "true"); got != "gone  Gone  evidence=-  away=true\n" {
		t.Errorf("put away:\n%s", got)
	}
	if got := p.pmoOK("list", "--kind", "objective,feature", "--away", "false", "--by", "away", "--count"); got != "away: false (13)\n" {
		t.Errorf("--by away:\n%s", got)
	}
	if got := p.pmoOK("list", "--kind", "design", "--json", "--select", "id,away", "--sort", "id"); got != `[{"id":"bare-rule","away":false},{"id":"checked-rule","away":false}]`+"\n" {
		t.Errorf("a statusless item is not away: %s", got)
	}
	if r := p.pmo("list", "--away", ":none"); r.code != 2 {
		t.Errorf("a bool takes no :none: %+v", r)
	}
	if got := p.pmoOK("--no-ids", "list", "--kind", "feature", "--by", "evidence", "--count"); got != "evidence: Latency (2)\nevidence: proof (3)\nevidence: Scoped suite (2)\nevidence: - (6)\n" {
		t.Errorf("--by evidence without IDs:\n%s", got)
	}
	if got := p.pmoOK("list", "--evidence", ":none", "--kind", "design,eval", "--titles"); got != "ev  Latency\nbare-rule  Bare rule\n" {
		t.Errorf("every kind has evidence or none:\n%s", got)
	}
	// the rows that list --uncovered gave on these projects before it went
	uncovered := "bare  1  idea  -  feature  Bare\n" +
		"missing-proof  7  idea  -  feature  Missing proof\n" +
		"prose-proof  8  idea  -  feature  Prose proof\n" +
		"missing-file  10  idea  -  feature  Missing file\n"
	for i, c := range []struct {
		p    *project
		want string
	}{{p, uncovered}, {coverageProject(t), uncovered}, {waitsProject(t), ""}, {unplannedSample(t), ""}} {
		if got := c.p.pmoOK(uncoveredList...); got != c.want {
			t.Errorf("project %d, the uncovered:\n%s\nwant:\n%s", i, got, c.want)
		}
	}
}

// timesProject has an item as the first commit left it, one added twenty days ago, one changed five days ago, and one
// changed now and not committed.
func timesProject(t *testing.T) (*project, map[string]int) {
	t.Helper()
	p := newProject(t)
	now := int(time.Now().Unix())
	at := map[string]int{"first": now - 60*secondsPerDay, "added": now - 20*secondsPerDay, "moved": now - 5*secondsPerDay}
	p.add("feature", "As first committed", "--id", "first")
	p.add("feature", "Moved", "--id", "moved")
	p.commitAt(at["first"])
	p.add("feature", "Added", "--id", "added", "--status", "building")
	p.commitAt(at["added"])
	p.pmoOK("set", "moved", "status=building")
	p.commitAt(at["moved"])
	p.pmoOK("set", "added", "summary=now")
	return p, at
}

// changed and stage_since are times from git: a filter keeps what is within a duration before now, a time prints as
// its day and sorts by its time, and --by groups times into the five age buckets, newest first and none last. An item
// as the first commit left it has a time pmo cannot tell, since the first commit: absent in JSON, first commit in
// text, older than every recorded time in a sort, in a group of its own after >30d, kept by :none and in no window.
func TestChangedAndStageSinceAreTimesFromGit(t *testing.T) {
	t.Parallel()
	p, at := timesProject(t)
	day := func(id string) string { return time.Unix(int64(at[id]), 0).Local().Format(time.DateOnly) }
	today := time.Now().Local().Format(time.DateOnly)
	want := "added  Added  changed=" + today + "  stage_since=" + day("added") + "\n" +
		"moved  Moved  changed=" + day("moved") + "  stage_since=" + day("moved") + "\n" +
		"first  As first committed  changed=first commit  stage_since=first commit\n"
	if got := p.pmoOK("list", "--sort", "-changed", "--titles", "--select", "changed,stage_since"); got != want {
		t.Errorf("text:\n%s\nwant:\n%s", got, want)
	}
	if got := firstWords(p.pmoOK("list", "--sort", "changed", "--titles")); !slices.Equal(got, []string{"first", "moved", "added"}) {
		t.Errorf("ascending puts the first commit first: %v", got)
	}
	for _, c := range []struct{ args, want []string }{
		{[]string{"--changed", "7d"}, []string{"added", "moved"}},
		{[]string{"--changed", "48h"}, []string{"added"}},
		{[]string{"--changed", "365d"}, []string{"added", "moved"}},
		{[]string{"--changed", ":none"}, []string{"first"}},
		{[]string{"--stage-since", "7d"}, []string{"moved"}},
		{[]string{"--stage-since", "30d"}, []string{"added", "moved"}},
		{[]string{"--stage-since", ":any"}, []string{"added", "moved"}},
	} {
		if got := firstWords(p.pmoOK(append([]string{"list", "--titles", "--sort", "id"}, c.args...)...)); !slices.Equal(got, c.want) {
			t.Errorf("%v: %v, want %v", c.args, got, c.want)
		}
	}
	if got := p.pmoOK("list", "--by", "changed", "--titles"); got != "changed: ≤3d (1)\n  added  Added\nchanged: 4–7d (1)\n  moved  Moved\nchanged: since the first commit (1)\n  first  As first committed\n" {
		t.Errorf("--by changed:\n%s", got)
	}
	if got := p.pmoOK("list", "--by", "stage_since", "--count"); got != "stage_since: 4–7d (1)\nstage_since: 15–30d (1)\nstage_since: since the first commit (1)\n" {
		t.Errorf("--by stage_since:\n%s", got)
	}
	if got := p.pmoOK("list", "--sort", "id", "--json", "--select", "id,stage_since"); got != fmt.Sprintf(`[{"id":"added","stage_since":%d},{"id":"first"},{"id":"moved","stage_since":%d}]`+"\n", at["added"], at["moved"]) {
		t.Errorf("JSON: %s", got)
	}
	// outside git pmo has no times at all, and both facts are absent
	p = &project{t: t, dir: t.TempDir()}
	p.pmoOK("init")
	p.add("feature", "One")
	if got := p.pmoOK("list", "--titles", "--select", "changed,stage_since"); got != "one  One  changed=-  stage_since=-\n" {
		t.Errorf("outside git:\n%s", got)
	}
	for _, w := range []string{"0d", "-3h", "week", "soon"} {
		if r := p.pmo("list", "--changed", w); r.code != 2 || !strings.Contains(r.err, "positive duration") {
			t.Errorf("--changed %s: %+v", w, r)
		}
	}
}

// --select in text adds any key of a row after each line, as key=value: a list joined by commas, - for no value, a
// line break written as \n, and under --no-ids every ID as the title of its item, so no ID leaks through a fact.
func TestSelectAddsAnyKeyAfterEachLineInText(t *testing.T) {
	t.Parallel()
	p := subworkProject(t)
	p.write("body.md", "first line\nsecond line\n")
	p.pmoOK("set", "quote-titles", "--body", "@body.md")
	p.pmoOK("tag", "export", "cli", "ui")
	p.pmoOK("add", "bug", "Loose", "--id", "loose")
	want := "export  Export  tags=cli,ui  body=-  owner=prepare  parent=-\n" +
		"quote-titles  Quote titles  tags=-  body=first line\\nsecond line  owner=prepare  parent=export\n" +
		"loose  Loose  tags=-  body=-  owner=-  parent=-\n"
	args := []string{"list", "--kind", "feature,task,bug", "--titles", "--select", "tags,body,owner,parent"}
	if got := p.pmoOK(args...); got != want {
		t.Errorf("text:\n%s\nwant:\n%s", got, want)
	}
	wantNoIDs := "Export  tags=cli,ui  body=-  owner=Prepare  parent=-\n" +
		"Quote titles  tags=-  body=first line\\nsecond line  owner=Prepare  parent=Export\n" +
		"Loose  tags=-  body=-  owner=-  parent=-\n"
	r := p.pmo(append([]string{"--no-ids"}, args...)...)
	if r.out != wantNoIDs || strings.Contains(r.err, "hint") {
		t.Errorf("--no-ids:\n%s\nwant:\n%s\nerr: %s", r.out, wantNoIDs, r.err)
	}
	if got := p.pmoOK("--no-ids", "list", "--kind", "task", "--select", "id,number,owner_via"); got != "building  -  task  Quote titles  id=Quote titles  number=Quote titles  owner_via=Export\n" {
		t.Errorf("--no-ids, the references of a row:\n%s", got)
	}
	if got := p.pmoOK("tree", "feature", "--titles", "--select", "status,owner"); !strings.Contains(got, "Export  [export]  status=idea  owner=prepare") {
		t.Errorf("tree:\n%s", got)
	}
	if r := p.pmo("list", "--select", "stauts"); r.code != 2 || !strings.Contains(r.err, `no row has the key "stauts"`) {
		t.Errorf("a key that no row has: %+v", r)
	}
}

// firstWords gives the first word of each line, such as the IDs of a list.
func firstWords(out string) []string {
	var ids []string
	for line := range strings.Lines(out) {
		if f := strings.Fields(line); len(f) > 0 {
			ids = append(ids, f[0])
		}
	}
	return ids
}
