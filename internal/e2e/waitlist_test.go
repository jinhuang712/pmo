package e2e

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// shipsOnlyProject is a release that ships Review and Publish and waits for nothing, Publish waiting for Prepare.
func shipsOnlyProject(t *testing.T) *project {
	t.Helper()
	p := newProject(t)
	p.pmoInOK(`
add checkpoint Prepare --id prepare --status agreed
add checkpoint Review --id review --status agreed
add checkpoint Publish --id publish --status agreed
link publish waits-for prepare
add release v1 --id v1
link v1 ships review
link v1 ships publish
`, "batch")
	return p
}

// waitRows gives what an opened stop waits for, in order: the ID of each open stop, and after a colon what its row says of its start.
func waitRows(dom string) string {
	_, waits, _ := strings.Cut(dom, `class="ties-name">waits for`)
	waits, _, _ = strings.Cut(waits, "</dd>")
	var rows []string
	for _, m := range regexp.MustCompile(`(?s)<a class="tie"[^>]*data-peek="([^"]*)".*?class="tie-end">(.*?)</a>`).FindAllStringSubmatch(waits, -1) {
		rows = append(rows, strings.TrimRight(m[1]+":"+strings.TrimSpace(tags.ReplaceAllString(m[2], " ")), ":"))
	}
	return strings.Join(rows, " ")
}

// The pane of a stop lists every open stop on the way to it once, in the order of the road, what it waits for through
// others among them. A release that only ships its checkpoints waits for them. A stop that waits for nothing open has
// no such list, and a loop is said in words, since it has no order.
func TestPageListsWhatAStopWaitsFor(t *testing.T) {
	t.Parallel()
	browserMatrix(t)
	p := shipsOnlyProject(t)
	p.pmoOK("dashboard")
	page := filepath.Join(p.dir, "pmo.html")
	if got := waitRows(dumpDOM(t, page, "id=v1")); got != "prepare:Can start review:Can start publish" {
		t.Errorf("the release waits for %q", got)
	}
	if dom := dumpDOM(t, page, "id=prepare"); strings.Contains(dom, `class="ties-name">waits for`) {
		t.Errorf("a stop that waits for nothing open lists waits")
	}
	p.pmoOK("link", "prepare", "waits-for", "publish")
	p.pmoOK("dashboard")
	dom := dumpDOM(t, page, "id=v1")
	for _, id := range []string{"prepare", "review", "publish"} {
		if n := strings.Count(" "+waitRows(dom)+" ", " "+id); n != 1 {
			t.Errorf("a loop lists %s %d times: %q", id, n, waitRows(dom))
		}
	}
	if !strings.Contains(dom, `class="tie-say">Some of these wait for each other in a loop`) {
		t.Errorf("a loop is not said")
	}
}

// A milestone stands in the list after the stops before it on its road, and before those after it, none of which can
// start before it is reached.
func TestPageListsWaitsAcrossAMilestone(t *testing.T) {
	t.Parallel()
	browserMatrix(t)
	p := newProject(t)
	p.pmoInOK(`
add checkpoint Prepare --id prepare --status agreed
add milestone Gate --id gate --status agreed
add checkpoint Review --id review --status agreed
add checkpoint Publish --id publish --status agreed
add milestone Later --id later --status agreed
link publish waits-for review
link publish waits-for prepare
link later waits-for gate
`, "batch")
	p.pmoOK("dashboard")
	if got := waitRows(dumpDOM(t, filepath.Join(p.dir, "pmo.html"), "id=later")); got != "prepare:Can start gate review publish" {
		t.Errorf("the second milestone waits for %q", got)
	}
}

// A milestone that waits by its place alone reads its checkpoints on the page as check reads them: its phase from
// theirs, its direct prerequisites from them, and check notes each wait by place. A held stop says so, and never that it can start.
func TestThePageReadsAMilestoneByItsPlace(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add checkpoint CA --id ca --status agreed
add checkpoint CB --id cb --status agreed
add checkpoint CC --id cc --status agreed
add milestone MM --id mm --status agreed
add checkpoint CD --id cd --status agreed
link cc waits-for ca
`, "batch")
	if out := p.pmo("check", "mm").out; !strings.Contains(out, "mm  waits-for  ca  CA  (by place)") {
		t.Errorf("check does not note a wait by place:\n%s", out)
	}
	if out := p.pmo("--json", "check", "mm").out; !strings.Contains(out, `"id":"ca","title":"CA","why":"place"`) {
		t.Errorf("check --json gives no why of a wait by place:\n%s", out)
	}
	page := filepath.Join(p.dir, "pmo.html")
	p.pmoOK("dashboard")
	dom := dumpDOM(t, page, "id=mm")
	if !regexp.MustCompile(`>Wave phase<.{0,900}>planning<`).MatchString(dom) || !regexp.MustCompile(`>Direct prerequisites<.{0,900}0 of 3`).MatchString(dom) {
		t.Errorf("the milestone does not read its phase and prerequisites from the checkpoints before it")
	}
	p.pmoOK("set", "ca", "status=on-hold")
	p.pmoOK("dashboard")
	if got := waitRows(dumpDOM(t, page, "id=mm")); got != "ca:on hold cb:Can start cc" {
		t.Errorf("with its first stop on hold the milestone waits for %q", got)
	}
}
