package e2e

import (
	"slices"
	"strings"
	"testing"
)

const (
	subworkDirect = "export  1  idea  -  feature  Export  owner_via=-"
	subworkChild  = "quote-titles  1.1  building  -  task  Quote titles  owner_via=export"
)

// workOf is the read that replaces list --checkpoint: what a checkpoint delivers, in the order of its work.
func workOf(cp string, more ...string) []string {
	return append([]string{"list", "--from", cp, "--follow", "delivers", "--depth", "1"}, more...)
}

// ownedBy is the read that replaces list --checkpoint --subwork: what a checkpoint delivers, each item followed by
// the items under it that no checkpoint delivers itself, with the item each comes through.
func ownedBy(cp string, more ...string) []string {
	return append([]string{"list", "--from", cp, "--follow", "owns", "--depth", "1", "--select", "owner_via"}, more...)
}

// subworkProject has two checkpoints, of which Prepare delivers the feature Export, with the task Quote titles under it.
func subworkProject(t *testing.T) *project {
	t.Helper()
	p := newProject(t)
	p.pmoOK("add", "checkpoint", "Prepare", "--id", "prepare")
	p.pmoOK("add", "checkpoint", "Review", "--id", "review")
	p.pmoOK("add", "feature", "Export", "--id", "export")
	p.pmoOK("add", "task", "Quote titles", "--id", "quote-titles", "--in", "export", "--status", "building")
	p.pmoOK("plan", "export", "--in", "prepare")
	return p
}

// The subwork of a checkpoint is the work under what it delivers that no checkpoint delivers itself. delivers one
// step lists only what the checkpoint delivers, owns adds each piece of subwork after the item it comes through, and
// the unplanned leave it out, so each open item is in one answer once. An empty answer says why it is empty.
func TestTheSubworkOfACheckpointIsListedOnceWithWhereItComesFrom(t *testing.T) {
	t.Parallel()
	p := subworkProject(t)
	wantLines(t, p.pmoOK(workOf("prepare")...), "export  1  idea  -  feature  Export")
	wantLines(t, p.pmoOK(ownedBy("prepare")...), subworkDirect, subworkChild)
	wantLines(t, p.pmoOK(workOf("prepare", "--count")...), "1")
	wantLines(t, p.pmoOK(ownedBy("prepare", "--count")...), "2")
	wantLines(t, p.pmoOK(ownedBy("prepare", "--no-ids")...), "idea  -  feature  Export  owner_via=-", "building  -  task  Quote titles  owner_via=Export")
	if got := p.pmoOK("list", "--from", "prepare", "--follow", "owns", "--depth", "1", "--json", "--select", "id,owner_via"); got != `[{"id":"export","owner_via":""},{"id":"quote-titles","owner_via":"export"}]`+"\n" {
		t.Errorf("JSON: %s", got)
	}
	if got := p.pmoOK(append(unplannedList, "--json")...); got != "[]\n" {
		t.Errorf("unplanned: %s", got)
	}
	if r := p.pmo(workOf("review")...); r.code != 0 || r.out != "" || !strings.HasPrefix(r.err, "pmo: note: nothing follows review along delivers\n") {
		t.Errorf("an empty checkpoint: %+v", r)
	}
	if r := p.pmo(ownedBy("prepare", "--kind", "bug")...); r.code != 0 || r.out != "" || !strings.HasPrefix(r.err, "pmo: note: 2 items follow prepare along owns, and none matches the filters\n") {
		t.Errorf("no match: %+v", r)
	}
}

// The subwork of a checkpoint follows the placement of each item: a direct placement takes the child out of the
// checkpoint of its parent until it is taken away, an item that two checkpoints deliver is the subwork of both, and the
// subwork of an item that is verified, or of one in another module, is still found.
func TestTheSubworkOfACheckpointFollowsWhereEachItemIsPlaced(t *testing.T) {
	t.Parallel()
	p := subworkProject(t)

	// Moving the child alone, twice, makes it work of Review itself; taking the place away gives it back to Prepare.
	p.pmoOK("plan", "quote-titles", "--in", "review", "--dry-run")
	wantLines(t, p.pmoOK(ownedBy("prepare")...), subworkDirect, subworkChild)
	p.pmoOK("plan", "quote-titles", "--in", "review")
	p.pmoOK("plan", "quote-titles", "--in", "review")
	wantLines(t, p.pmoOK(ownedBy("prepare")...), subworkDirect)
	wantLines(t, p.pmoOK(ownedBy("review")...), "quote-titles  1.1  building  -  task  Quote titles  owner_via=-")
	p.pmoOK("unlink", "review", "delivers", "quote-titles")
	wantLines(t, p.pmoOK(ownedBy("prepare")...), subworkDirect, subworkChild)

	// Two checkpoints that deliver the parent both show the child.
	p.pmoOK("link", "review", "delivers", "export")
	wantLines(t, p.pmoOK(ownedBy("review")...), subworkDirect, subworkChild)
	p.pmoOK("unlink", "review", "delivers", "export")

	// A verified parent drops out of the open work; its open child stays, with where it comes from.
	p.pmoOK("set", "export", "status=verified", "proof=a run")
	wantLines(t, p.pmoOK(ownedBy("prepare", "--open")...), subworkChild)

	// A checkpoint of one module covers the subwork of an item of another.
	p.pmoOK("add", "module", "A", "--id", "ma", "--path", "a")
	p.pmoOK("add", "module", "B", "--id", "mb", "--path", "b")
	p.pmoOK("add", "checkpoint", "A one", "--id", "a-one", "--in", "ma")
	p.pmoOK("add", "feature", "B feature", "--id", "bf", "--in", "mb")
	p.pmoOK("add", "task", "B task", "--id", "bt", "--in", "bf")
	p.pmoOK("plan", "bf", "--in", "a-one")
	wantLines(t, p.pmoOK(ownedBy("a-one")...),
		"bf  mb 1  idea  -  feature  B feature  owner_via=-", "bt  mb 1.1  idea  -  task  B task  owner_via=bf")
	if got := p.pmoOK(append(unplannedList, "--json")...); got != "[]\n" {
		t.Errorf("unplanned after the modules: %s", got)
	}
}

// What is no work of its own, an open screen or an open group of features, is no longer left out with a note: under
// the work of a checkpoint owns lists it with the item it comes through, and what no checkpoint owns of it is the open
// items that are not schedulable and have no owner, which the filters narrow as they narrow any list.
func TestNoWorkOfItsOwnIsListedWithTheFacts(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add module Alpha --id ma --path alpha
add module Beta --id mb --path beta
add checkpoint "Alpha one" --id cpa --in ma --status agreed
add screen "Alpha screen" --id sa --in ma --status agreed
add feature "Alpha group" --id ga --in ma --status agreed
add feature "Alpha part" --id ga1 --in ga --status verified
add screen "Beta screen" --id sb --in mb --status agreed
add screen "Delivered" --id sd --in ma --status agreed
add screen "Under delivered" --id sd2 --in sd --status agreed
add feature "Beta work" --id fb --in mb --status agreed
plan sd fb --in cpa
`, "batch")
	noWork := []string{"list", "--open", "--schedulable", "false", "--owner", ":none", "--titles"}
	for _, c := range []struct {
		args []string
		want string
	}{
		{noWork, "cpa  Alpha one\nsa  Alpha screen\nga  Alpha group\nsb  Beta screen\n"},
		{append(slices.Clone(noWork), "--module", "mb"), "sb  Beta screen\n"},
		{append(slices.Clone(noWork), "--kind", "screen"), "sa  Alpha screen\nsb  Beta screen\n"},
		{ownedBy("cpa"), "sd  2  agreed  -  screen  Delivered  owner_via=-\nsd2  2.1  agreed  -  screen  Under delivered  owner_via=sd\nfb  mb 1  agreed  -  feature  Beta work  owner_via=-\n"},
		{ownedBy("cpa", "--schedulable", "false"), "sd  2  agreed  -  screen  Delivered  owner_via=-\nsd2  2.1  agreed  -  screen  Under delivered  owner_via=sd\n"},
	} {
		if got := p.pmoOK(c.args...); got != c.want {
			t.Errorf("pmo %v:\n%s\nwant:\n%s", c.args, got, c.want)
		}
	}
}

// TestListCheckpointAndSubworkAreGone pins the usage errors of --checkpoint and --subwork, which name the walks that
// replace them.
func TestListCheckpointAndSubworkAreGone(t *testing.T) {
	t.Parallel()
	p := subworkProject(t)
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"list", "--checkpoint", "prepare"}, "pmo: list: --checkpoint is no longer a flag; what a checkpoint delivers, in the order of its work, is pmo list --from <checkpoint> --follow delivers --depth 1, and with the work under it pmo list --from <checkpoint> --follow owns --depth 1 --select owner_via\n"},
		{[]string{"list", "--checkpoint", "prepare", "--subwork"}, "pmo: list: --checkpoint is no longer a flag; what a checkpoint delivers, in the order of its work, is pmo list --from <checkpoint> --follow delivers --depth 1, and with the work under it pmo list --from <checkpoint> --follow owns --depth 1 --select owner_via\n"},
		{[]string{"list", "--subwork"}, "pmo: list: --subwork is no longer a flag; the work of a checkpoint with the work under what it delivers is pmo list --from <checkpoint> --follow owns --depth 1 --select owner_via\n"},
	} {
		if r := p.pmo(c.args...); r.code != 2 || r.err != c.want {
			t.Errorf("%v: exit %d, stderr %q", c.args, r.code, r.err)
		}
	}
}
