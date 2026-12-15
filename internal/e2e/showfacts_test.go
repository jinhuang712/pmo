package e2e

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// everyKindProject holds an item of every kind of the preset, linked so that each derived fact has something to say,
// and committed, so that the facts read from git have a history.
func everyKindProject(t *testing.T) *project {
	t.Helper()
	p := newProject(t)
	p.pmoInOK(`
add module App --id app --path app
add doc Guide --id guide --path GUIDE.md
add section Start --id start --in guide
add lead Lead --id lead --in guide
add objective Quality --id qual
add eval Speed --id speed
add taskset Review --id review-set
add feature Export --id export --status agreed
add task "Quote titles" --id quote --in export --status building
add checkpoint Prepare --id prepare --status agreed
add checkpoint Publish --id publish --status agreed
link publish waits-for prepare
plan export --in prepare
add milestone M1 --id m1
link m1 waits-for publish
add release v1 --id v1
link v1 ships publish
add issue "Which format?" --id format --class discussion
link format blocks export
add bug Crash --id crash --status not-planned
add decision "Write whole" --id whole
link whole shapes export
add design "Memory only" --id mem
add screen Look --id look
add story Flow --id flow
add page Home --id home --path HOME.md
link speed checks export
link export must-pass review-set
`, "batch")
	p.commitAt(int(time.Now().Unix()) - 100)
	p.pmoOK("set", "quote", "status=claimed")
	p.commitAt(int(time.Now().Unix()) - 50)
	return p
}

// factNames are the names of every derived fact, as help lists them.
const factNames = "open_waits,road_depth,wait_cycle,open_blockers,owner,owner_via,phase,schedulable,evidence,away,changed,stage_since"

// show and a list that selects the derived facts give each item the same facts, for an item of every kind, since
// both derive them once in the same way.
func TestShowAndListGiveTheSameFacts(t *testing.T) {
	t.Parallel()
	p := everyKindProject(t)
	var rows []map[string]json.RawMessage
	if err := json.Unmarshal([]byte(p.pmoOK("list", "--json", "--select", "id,kind,"+factNames)), &rows); err != nil {
		t.Fatal(err)
	}
	kinds := map[string]bool{}
	for _, row := range rows {
		var id, kind string
		_ = json.Unmarshal(row["id"], &id)
		_ = json.Unmarshal(row["kind"], &kind)
		kinds[kind] = true
		delete(row, "id")
		delete(row, "kind")
		want, _ := json.Marshal(row)
		var shown map[string]json.RawMessage
		if err := json.Unmarshal([]byte(p.pmoOK("show", id, "--json", "--select", factNames)), &shown); err != nil {
			t.Fatal(err)
		}
		if got, _ := json.Marshal(shown); string(got) != string(want) {
			t.Errorf("%s: show gives %s, list gives %s", id, got, want)
		}
	}
	if len(kinds) != 19 {
		t.Errorf("the project holds %d kinds, not every kind: %v", len(kinds), kinds)
	}
}

// show prints the derived facts that apply to an item on one line after its fields and before its parent, - for a
// fact that applies with no value; JSON gives them beside the fields with the context, --select names them, and
// --no-ids names an item in them by its title.
func TestShowGivesTheDerivedFactsOfAnItem(t *testing.T) {
	t.Parallel()
	p := everyKindProject(t)
	day := time.Now().Add(-50 * time.Second).Format("2006-01-02")
	want := "quote  1.1  task\n" +
		"title:    Quote titles\n" +
		"status:   ❔ claimed\n" +
		"facts:    open_blockers=0  owner=prepare  owner_via=export  schedulable=true  evidence=-  away=false  changed=" + day + "  stage_since=" + day + "\n" +
		"parent:   export  1  Export\n"
	if got := p.pmoOK("show", "quote"); !strings.HasPrefix(got, want) {
		t.Errorf("text:\n%s\nwant it to start:\n%s", got, want)
	}
	if got := p.pmoOK("show", "publish", "export", "--select", "phase,owner,road_depth,status"); got != "publish  2  checkpoint\nstatus:   ⬜ agreed\nfacts:    road_depth=2  phase=planning\n\n"+
		"export  1  feature\nstatus:   ⬜ agreed\nfacts:    owner=prepare\n" {
		t.Errorf("--select in text:\n%s", got)
	}
	if got := p.pmoOK("--no-ids", "show", "quote", "--select", "owner,owner_via"); got != "task\nfacts:    owner=Prepare  owner_via=Export\n" {
		t.Errorf("--no-ids:\n%s", got)
	}
	if got := p.pmoOK("show", "publish", "--json", "--select", "phase,open_waits"); got != `{"phase":"planning","open_waits":1}`+"\n" {
		t.Errorf("--select in JSON: %s", got)
	}
	var shown map[string]json.RawMessage
	if err := json.Unmarshal([]byte(p.pmoOK("show", "crash", "--json")), &shown); err != nil {
		t.Fatal(err)
	}
	if string(shown["away"]) != "true" || string(shown["evidence"]) != "[]" || shown["context"] == nil || shown["title"] == nil {
		t.Errorf("JSON: %v", shown)
	}
}

// The context is part of show, so --context is a usage error that names show alone, with no alias left.
func TestShowContextIsAUsageErrorThatNamesShow(t *testing.T) {
	t.Parallel()
	p := everyKindProject(t)
	r := p.pmo("show", "quote", "--context")
	if r.code != 2 || !strings.Contains(r.err, "show: --context is no longer a flag; the context is part of show now: pmo show <id>") || strings.Contains(r.out, "Quote titles") {
		t.Errorf("exit %d\nstdout: %s\nstderr: %s", r.code, r.out, r.err)
	}
}
