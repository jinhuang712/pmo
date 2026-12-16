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

func count(dom, pattern string) int { return len(regexp.MustCompile(pattern).FindAllString(dom, -1)) }

// The pane of a release that only ships its checkpoints draws what it waits for through them: a node for each open
// stop, what waits for nothing open on a green ground, a line for each wait that no other path gives, and below, one
// block for the one segment, its stops as a tree tied off by the release. A stop that waits for nothing open draws no
// graph, and a loop is said in words in place of an order, over the walk back from the stop.
func TestPagePrereqGraph(t *testing.T) {
	t.Parallel()
	p := shipsOnlyProject(t)
	p.pmoOK("dashboard")
	page := filepath.Join(p.dir, "pmo.html")
	dom := dumpDOM(t, page, "id=v1")
	if n := count(dom, `class="wg-node[^"]*"`); n != 4 {
		t.Errorf("%d nodes in the graph of the release, want v1, Review, Publish and Prepare", n)
	}
	if n := count(dom, `class="wg-line"`); n != 3 {
		t.Errorf("%d lines, want the 3 waits", n)
	}
	if n := count(dom, `class="wg-row`); n != 4 || count(dom, `class="wg-seg"`) != 1 || !strings.Contains(dom, `class="wg-row wg-end is-target" href="#id=v1"`) {
		t.Errorf("%d rows in the list, want Prepare, Publish and Review in one segment tied off by v1", n)
	}
	if !strings.Contains(dom, `class="wg-node is-target" href="#id=v1"`) || count(dom, `class="wg-node is-ready"`) != 2 || count(dom, `class="wg-row is-ready"`) != 2 {
		t.Errorf("the target or the stops that can be acted on now are not marked")
	}
	if count(dom, `class="wg-pips"`) != 3 || count(dom, `class="wg-phase"`) != 3 {
		t.Errorf("the phase of each checkpoint is not under its node and at the end of its row")
	}
	if dom := dumpDOM(t, page, "id=prepare"); strings.Contains(dom, `class="wait-graph"`) {
		t.Errorf("a stop that waits for nothing open draws a graph")
	}
	p.pmoOK("link", "prepare", "waits-for", "publish")
	p.pmoOK("dashboard")
	dom = dumpDOM(t, page, "id=v1")
	if !strings.Contains(dom, `class="wg-loop"`) || strings.Contains(dom, `class="wg-graph"`) || !strings.Contains(dom, "↺") {
		t.Errorf("a loop is not said in place of an order")
	}
}

// A milestone cuts the road: the pane of the milestone after it draws a dashed rule after the first milestone, a
// wait that reaches across it as a small mark above the stop and after its name, and a block for each segment.
func TestPagePrereqSegments(t *testing.T) {
	t.Parallel()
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
	dom := dumpDOM(t, filepath.Join(p.dir, "pmo.html"), "id=later")
	if n := count(dom, `class="wg-cut"`); n != 1 {
		t.Errorf("%d dashed rules, want one after Gate", n)
	}
	if n := count(dom, `class="wg-chip"`); n != 1 || count(dom, `class="wg-seg[^"]*"`) != 2 {
		t.Errorf("%d marks across a segment, want Prepare above Publish; and two blocks", n)
	}
	if !strings.Contains(dom, `class="wg-row wg-end" href="#id=gate"`) || !strings.Contains(dom, `class="wg-after"`) {
		t.Errorf("Gate does not tie off the first block, or Publish does not say it waits for Prepare")
	}
}

// A milestone that waits by its place alone reads its checkpoints on the page as check reads them: its phase from
// theirs, its direct prerequisites from them, and check notes each wait by place. A held stop is never marked as one that can be
// acted on now, and the marks after a name in the list are no links inside the link of the row.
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
	for _, row := range regexp.MustCompile(`(?s)<a [^>]*class="wg-row[^"]*"[^>]*>(.*?)</a>`).FindAllStringSubmatch(dom, -1) {
		if strings.Contains(row[1], "<a ") {
			t.Errorf("a link inside the link of a row: %s", row[0])
		}
	}
	p.pmoOK("set", "ca", "status=on-hold")
	p.pmoOK("dashboard")
	dom = dumpDOM(t, page, "id=mm")
	if strings.Contains(dom, `class="wg-node is-ready" href="#id=ca"`) || !strings.Contains(dom, `class="wg-node is-ready" href="#id=cb"`) {
		t.Errorf("a held stop is marked as one that can be acted on now, or a free one is not")
	}
}
