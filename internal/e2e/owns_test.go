package e2e

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// ownsProject has two modules. Prepare, of Sync, delivers in this order Shared, of Editor, which Review delivers too,
// Crash, Export and the screen Export dialog, each placed by plan --first, --after or last. Under Export stand a task
// at work, a task placed in Review with a child of its own, a group of features, a task not planned and a verified
// one; under the dialog a screen. Review takes the task first, before Shared.
func ownsProject(t *testing.T) *project {
	t.Helper()
	p := newProject(t)
	p.pmoInOK(`
add module Sync --id sync --path sync
add module Editor --id editor --path editor
add checkpoint Prepare --id prepare --in sync --status agreed
add checkpoint Review --id review --in sync --status agreed
add feature Export --id export --in sync --status agreed
add task "Quote titles" --id quote --in export --status building
add task "Escape commas" --id escape --in export
add task "Escape tabs" --id tabs --in escape
add feature Formats --id formats --in export
add feature CSV --id csv --in formats
add task "Old idea" --id old --in export --status not-planned
add task "Done part" --id done --in export
set done status=verified proof="a run"
add screen "Export dialog" --id dialog --in sync
add screen "Dialog footer" --id footer --in dialog
add feature Shared --id shared --in editor
add task "Shared part" --id sharedpart --in shared
add bug Crash --id crash --in sync
plan export --in prepare
plan dialog --in prepare
plan shared --in prepare --first
plan crash --after shared
link review delivers shared
plan escape --in review --first
`, "batch")
	return p
}

// rootOwnsProject has a checkpoint of the project itself that delivers the work of two modules, one placed before
// the other, with subwork under each.
func rootOwnsProject(t *testing.T) *project {
	t.Helper()
	p := newProject(t)
	p.pmoInOK(`
add module Sync --id sync --path sync
add module Editor --id editor --path editor
add checkpoint Launch --id launch --status agreed
add feature Upload --id upload --in sync
add task "Retry upload" --id retry --in upload
add feature Toolbar --id toolbar --in editor
add task "Bold button" --id bold --in toolbar --status claimed
plan upload --in launch
plan toolbar --before upload
`, "batch")
	return p
}

// A walk along owns from a checkpoint reaches what it delivers, in the order of its work, each followed at once by
// what it owns through it, in tree order: screens, groups and put-away items too. An item of another module than
// the start has its module before its number, in a list and in a tree, by its title under --no-ids.
func TestAWalkAlongOwnsGivesWhatACheckpointOwnsInTheOrderOfItsWork(t *testing.T) {
	t.Parallel()
	p := ownsProject(t).inProcess()
	if got := p.pmoOK("list", "--from", "prepare", "--follow", "owns", "--select", "owner_via"); got != `shared  editor 1  idea  -  feature  Shared  owner_via=-
sharedpart  editor 1.1  idea  -  task  Shared part  owner_via=shared
crash  1  idea  -  bug  Crash  owner_via=-
export  1  agreed  -  feature  Export  owner_via=-
quote  1.1  building  -  task  Quote titles  owner_via=export
formats  1.1  idea  -  feature  Formats  owner_via=export
csv  1.1.1  idea  -  feature  CSV  owner_via=export
old  1.3  not-planned  -  task  Old idea  owner_via=export
done  1.4  verified  -  task  Done part  owner_via=export
dialog  1  idea  -  screen  Export dialog  owner_via=-
footer  1.1  idea  -  screen  Dialog footer  owner_via=dialog
` {
		t.Errorf("owns:\n%s", got)
	}
	if got := p.pmoOK("list", "--from", "review", "--follow", "owns", "--titles"); got != "escape  Escape commas\ntabs  Escape tabs\nshared  Shared\nsharedpart  Shared part\n" {
		t.Errorf("owns of Review:\n%s", got)
	}
	if got := p.pmoOK("--no-ids", "list", "--from", "prepare", "--follow", "delivers", "--kind", "feature"); got != "Editor  idea  -  feature  Shared\nagreed  -  feature  Export\n" {
		t.Errorf("--no-ids:\n%s", got)
	}
	if got := p.pmoOK("tree", "--from", "prepare", "--follow", "delivers", "--titles"); got != "⬜ 1 Prepare  0 of 4 verified  [prepare]\n  💭 editor 1 Shared  [shared]\n  💭 1 Crash  [crash]\n  ⬜ 1 Export  [export]\n  💭 1 Export dialog  [dialog]\n" {
		t.Errorf("a tree:\n%s", got)
	}
	if got := p.pmoOK("list", "--from", "editor", "--follow", "children", "--titles"); got != "shared  Shared\nsharedpart  Shared part\n" {
		t.Errorf("from a module:\n%s", got)
	}
	if got := p.pmoOK("list", "--from", "editor", "--follow", "children"); !strings.HasPrefix(got, "shared  1  idea") {
		t.Errorf("a walk from a module numbers its own items alone:\n%s", got)
	}
	r := rootOwnsProject(t)
	if got := r.pmoOK("list", "--from", "launch", "--follow", "owns"); got != "toolbar  editor 1  idea  -  feature  Toolbar\nbold  editor 1.1  claimed  -  task  Bold button\nupload  sync 1  idea  -  feature  Upload\nretry  sync 1.1  idea  -  task  Retry upload\n" {
		t.Errorf("from a checkpoint of the project:\n%s", got)
	}
}

// The equalities that tie owns to the reads it replaced hold on each project, for each checkpoint, against the rows
// that list --checkpoint and --subwork gave before they went: delivers one step is the work of the checkpoint, text
// and without IDs; owns one step narrowed to schedulable work not put away, with what the checkpoint delivers itself,
// is its subwork in the same order, with owner_via for subwork_of; owns one step is the set that the fact owner
// names; and owned-by one step is the fact owner of every item.
func TestOwnsAgreesWithTheWorkTheSubworkAndTheOwnerOfACheckpoint(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		p   *project
		cps []ownsCase
	}{
		"two modules": {ownsProject(t), []ownsCase{
			{
				"prepare", "shared  editor 1  idea  -  feature  Shared\ncrash  1  idea  -  bug  Crash\nexport  1  agreed  -  feature  Export\ndialog  1  idea  -  screen  Export dialog\n",
				"Editor  idea  -  feature  Shared\nidea  -  bug  Crash\nagreed  -  feature  Export\nidea  -  screen  Export dialog\n",
				[]string{"shared ", "sharedpart shared", "crash ", "export ", "quote export", "csv export", "done export", "dialog "},
			},
			{
				"review", "escape  1.2  idea  -  task  Escape commas\nshared  editor 1  idea  -  feature  Shared\n",
				"idea  -  task  Escape commas\nEditor  idea  -  feature  Shared\n",
				[]string{"escape ", "tabs escape", "shared ", "sharedpart shared"},
			},
		}},
		"the root": {rootOwnsProject(t), []ownsCase{
			{
				"launch", "toolbar  editor 1  idea  -  feature  Toolbar\nupload  sync 1  idea  -  feature  Upload\n",
				"Editor  idea  -  feature  Toolbar\nSync  idea  -  feature  Upload\n",
				[]string{"toolbar ", "bold toolbar", "upload ", "retry upload"},
			},
		}},
		"subwork": {subworkProject(t), []ownsCase{
			{"prepare", "export  1  idea  -  feature  Export\n", "idea  -  feature  Export\n", []string{"export ", "quote-titles export"}},
			{"review", "", "", nil},
		}},
		"waits": {waitsProject(t), []ownsCase{
			{"prepare", "export  1  agreed  -  feature  Export\n", "agreed  -  feature  Export\n", []string{"export ", "quote export"}},
			{"review", "", "", nil},
			{"publish", "", "", nil},
		}},
	} {
		for _, cp := range c.cps {
			checkOwnsEqualities(t, name+"/"+cp.id, c.p, cp)
		}
		checkOwnedByIsTheOwner(t, name, c.p)
	}
}

// ownsCase is a checkpoint with what list --checkpoint printed of it, in text and without IDs, and the IDs of its
// subwork, each with the item it came through.
type ownsCase struct {
	id, work, noIDs string
	subwork         []string
}

func checkOwnsEqualities(t *testing.T, name string, p *project, cp ownsCase) {
	t.Helper()
	walk := []string{"list", "--from", cp.id, "--follow", "delivers", "--depth", "1"}
	if got := p.pmoOK(walk...); got != cp.work {
		t.Errorf("%s: delivers one step\n%s\nis not the work of the checkpoint\n%s", name, got, cp.work)
	}
	if got := p.pmoOK(append([]string{"--no-ids"}, walk...)...); got != cp.noIDs {
		t.Errorf("%s: delivers one step without IDs\n%s\nis not the work of the checkpoint\n%s", name, got, cp.noIDs)
	}
	owns := []string{"list", "--from", cp.id, "--follow", "owns", "--depth", "1", "--json", "--select", "id,owner_via"}
	all := rowsOf(t, p.pmoOK(owns...))
	narrow := idsOf(rowsOf(t, p.pmoOK(append(owns, "--schedulable", "true", "--away", "false")...)))
	direct := idsOf(rowsOf(t, p.pmoOK(append(walk, "--json", "--select", "id")...)))
	var got []string
	for _, r := range all {
		if slices.Contains(narrow, r["id"]) || slices.Contains(direct, r["id"]) {
			got = append(got, r["id"]+" "+r["owner_via"])
		}
	}
	if !slices.Equal(got, cp.subwork) {
		t.Errorf("%s: owns narrowed %q is not the subwork %q", name, got, cp.subwork)
	}
	owner := idsOf(rowsOf(t, p.pmoOK("list", "--owner", cp.id, "--json", "--select", "id")))
	ids := idsOf(all)
	slices.Sort(owner)
	slices.Sort(ids)
	if !slices.Equal(owner, ids) {
		t.Errorf("%s: --owner gives %q, owns %q", name, owner, ids)
	}
}

// checkOwnedByIsTheOwner reads owned-by one step from every item, which must be the fact owner, in its order.
func checkOwnedByIsTheOwner(t *testing.T, name string, p *project) {
	t.Helper()
	var items []struct {
		ID    string   `json:"id"`
		Owner []string `json:"owner"`
	}
	if err := json.Unmarshal([]byte(p.pmoOK("list", "--json", "--select", "id,owner")), &items); err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		got := idsOf(rowsOf(t, p.pmoOK("list", "--from", it.ID, "--follow", "owned-by", "--depth", "1", "--json", "--select", "id")))
		if !slices.Equal(got, it.Owner) {
			t.Errorf("%s: %s is owned by %q, and its owner is %q", name, it.ID, got, it.Owner)
		}
	}
}

// rowsOf reads the rows of a JSON list, each value as text.
func rowsOf(t *testing.T, out string) []map[string]string {
	t.Helper()
	var raw []map[string]any
	if err := json.Unmarshal([]byte(out), &raw); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	rows := make([]map[string]string, len(raw))
	for i, r := range raw {
		rows[i] = map[string]string{}
		for k, v := range r {
			rows[i][k] = fmt.Sprint(v)
		}
	}
	return rows
}

func idsOf(rows []map[string]string) []string {
	ids := []string{}
	for _, r := range rows {
		ids = append(ids, r["id"])
	}
	return ids
}

// A walk from one start that keeps nothing says why on stderr: nothing follows the start along the relations, or
// what follows matches none of the filters. The start is named by its ID, or by its title under --no-ids.
func TestAnEmptyWalkSaysWhyItIsEmpty(t *testing.T) {
	t.Parallel()
	p := ownsProject(t)
	for _, c := range []struct {
		args []string
		note string
	}{
		{[]string{"list", "--from", "crash", "--follow", "children"}, "pmo: note: nothing follows crash along children\n"},
		{[]string{"list", "--from", "prepare", "--follow", "owns", "--kind", "eval"}, "pmo: note: 11 items follow prepare along owns, and none matches the filters\n"},
		{[]string{"list", "--from", "dialog", "--follow", "children,owned-by", "--kind", "eval", "--count"}, "pmo: note: 2 items follow dialog along children,owned-by, and none matches the filters\n"},
		{[]string{"list", "--from", "escape", "--follow", "children", "--open", "--kind", "bug"}, "pmo: note: 1 item follows escape along children, and none matches the filters\n"},
		{[]string{"--no-ids", "list", "--from", "crash", "--follow", "owned-by", "--kind", "bug"}, "pmo: note: 1 item follows Crash along owned-by, and none matches the filters\n"},
		{[]string{"tree", "--from", "crash", "--follow", "children"}, "pmo: note: nothing follows crash along children\n"},
		{[]string{"--no-ids", "tree", "--from", "prepare", "--follow", "delivers", "--kind", "eval"}, "pmo: note: 4 items follow Prepare along delivers, and none matches the filters\n"},
	} {
		r := p.pmo(c.args...)
		if r.code != 0 || noHints(r.err) != c.note {
			t.Errorf("%v: %+v", c.args, r)
		}
	}
	for _, args := range [][]string{
		{"list", "--from", "prepare", "--follow", "owns"},
		{"list", "--from", "prepare,review", "--follow", "owns", "--kind", "eval"},
		{"tree", "--from", "prepare", "--follow", "owns"},
	} {
		if r := p.pmo(args...); r.code != 0 || noHints(r.err) != "" {
			t.Errorf("%v says a note: %+v", args, r)
		}
	}
}

// The hint of show for a checkpoint names the walk along owns, which gives the delivered work and, after each
// delivered item, the work under it with what it comes through, and not the delivered work alone, which a reader
// takes for all that is left.
func TestTheHintOfACheckpointNamesTheWalkThatGivesItsSubworkToo(t *testing.T) {
	t.Parallel()
	p := ownsProject(t).inProcess()
	const walk = "pmo list --from prepare --follow owns --depth 1 --select owner_via"
	r := p.pmo("show", "prepare")
	want := "pmo: hint: what it delivers and the work under each item, with its status, its module and what it comes through: " + walk + "; " + shortVoiceHint + "\n"
	if !strings.Contains(r.err, want) {
		t.Errorf("show of a checkpoint with subwork:\n%s\nwant the line:\n%s", r.err, want)
	}
	if strings.Contains(r.err, "--follow delivers") {
		t.Errorf("the hint still names the direct work alone: %s", r.err)
	}
	got := p.pmoOK("list", "--from", "prepare", "--follow", "owns", "--depth", "1", "--select", "owner_via")
	if !strings.Contains(got, "quote  1.1  building  -  task  Quote titles  owner_via=export\n") {
		t.Errorf("the walk the hint names leaves out the subwork:\n%s", got)
	}
}
